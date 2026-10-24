# xiaomi17_charge_thermal — 守护进程库：默认配置与配置读取、节点发现、变量版读取、体感温度、曲线查表、动作。
# 不单独执行：由 run.sh 在取得单实例锁之后用 `. "$SELFDIR/run_core.sh"` 原地载入，
# 共用 run.sh 的全局变量；段落顺序即原 run.sh 中的顺序，测试按段标题截取（见 module/v2/CLAUDE.md）。

# ============ 默认配置 ============
ENABLE=1
RUNTIME_ENABLE=1
RUNTIME_TRIGGER=51000                       # cpu_nolimit_temp 放宽值(0.001°C)
RUNTIME_CURVE="420:3187200/4262400 460:2745600/3859200 500:2227200/3129600 540:1900800/2880000"
RUNTIME_WITHDRAW=570
BOOST_ENABLE=1                              # 1=保持系统默认（并校核）；0=关闭 boost（削掉 Prime 最高两档）
GPU_ENABLE=0                                # 1=启用 GPU 上限曲线；0=不碰 GPU（保持原厂行为）
GPU_CURVE=""                                # GPU 曲线：温度(0.1°C):频率(Hz)，0 = 该温度以上不限制
GPU_WITHDRAW=0                              # 体感达到该温度后交还原厂（0 = 不交还）
CHARGE_ENABLE=1
CHARGE_CLAMP=1                              # 1=钳到 adapter 投票值
CHARGE_CURVE="400:8000 450:5000 480:0"      # 末档 0 表示"回退原厂"
FUSE_TEMP=480
TDIE_FUSE=850
TDIE_REARM=750
REARM_ENABLE=1
REARM_TEMP=430
REARM_HOLD=120
REASSERT=1
CHARGE_HYST=10                              # 充电曲线回差(0.1°C)：升温立即进下一档，降温需低于该档阈值减回差
TJ_LAYER=1                                  # 1=配置层（删 DYNAMIC-TTJ）+ 持有芯片温度阈值；0=交还原厂
GPU_STOCK_OFF=1                             # 1=配置层同时移除原厂 GPU 限频段（GPU 只受模块曲线与芯片阈值约束）
CHG_STOCK_OFF=1                             # 1=配置层同时移除原厂按机身温度压充电的段（MONITOR-BAT 15 档表 + SIC-BAT PID）
FUSE_CPU_KEEP=1                             # 1=电池保险丝只交还充电，CPU/GPU 曲线保留；0=整机退让
TJ_CURVE=""                                 # 按 CPU 芯片温度(m°C)的 CPU 上限曲线，格式同 RUNTIME_CURVE；与机身曲线取较严者。实验项
TJ_CURVE_HYST=3000                          # 芯片曲线回差(m°C)：降温需低于该档阈值减回差才放宽
TJ_TARGET=105000                            # 芯片温度阈值(m°C)，80000..105000（CPU 固件上限 105000）
TJ_GUARD=107000                             # 独立 Tj 保险(m°C)
TJ_GUARD_HOLD=4                             # 持续秒数
TJ_GUARD_REARM=95000                        # 恢复门槛(m°C)
TJ_GUARD_COOL=60                            # 恢复前持续秒数

if [ ! -f "$CONF" ]; then
  cat > "$CONF" <<'EOF'
# xiaomi17_charge_thermal v2.0 配置（温度 0.1°C；改完自动重载，无需重启）
ENABLE=1
RUNTIME_ENABLE=1
RUNTIME_TRIGGER=51000
RUNTIME_CURVE=420:3187200/4262400 460:2745600/3859200 500:2227200/3129600 540:1900800/2880000
RUNTIME_WITHDRAW=570
BOOST_ENABLE=1
CHARGE_ENABLE=1
CHARGE_CLAMP=1
CHARGE_CURVE=400:8000 450:5000 480:0
FUSE_TEMP=480
TDIE_FUSE=850
TDIE_REARM=750
REARM_ENABLE=1
REARM_TEMP=430
REARM_HOLD=120
REASSERT=1
EOF
fi

# 日志只由本守护追加：LOG_DIRTY=1 表示写过日志，主循环才检查大小，平时不为此启动 wc/tr
LOG_DIRTY=1
log() { echo "$(date '+%Y-%m-%d %H:%M:%S') [run] $*" >> "$LOG" 2>/dev/null; LOG_DIRTY=1; }

load_conf() {
  ENABLE=1; RUNTIME_ENABLE=1; RUNTIME_TRIGGER=51000
  RUNTIME_CURVE="420:3187200/4262400 460:2745600/3859200 500:2227200/3129600 540:1900800/2880000"
  RUNTIME_WITHDRAW=570
  BOOST_ENABLE=1
  GPU_ENABLE=0; GPU_CURVE=""; GPU_WITHDRAW=0
  CHARGE_ENABLE=1; CHARGE_CLAMP=1; CHARGE_CURVE="400:8000 450:5000 480:0"
  FUSE_TEMP=480; TDIE_FUSE=850; TDIE_REARM=750
  REARM_ENABLE=1; REARM_TEMP=430; REARM_HOLD=120; REASSERT=1; CHARGE_HYST=10
  GPU_STOCK_OFF=1; TJ_LAYER=1; TJ_TARGET=105000; TJ_GUARD=107000; TJ_GUARD_HOLD=4; TJ_GUARD_REARM=95000; TJ_GUARD_COOL=60
  CHG_STOCK_OFF=1; FUSE_CPU_KEEP=1; TJ_CURVE=""; TJ_CURVE_HYST=3000
  [ -f "$CONF" ] || { tj_conf_check; return 0; }
  _ws=$(printf ' \t\r')
  while IFS= read -r line || [ -n "$line" ]; do   # 最后一行没有换行也要读
    case "$line" in ''|'#'*) continue;; esac
    case "$line" in *=*) ;; *) continue;; esac
    k=${line%%=*}; v=${line#*=}; v=${v%%#*}
    # 去掉首尾空格、制表符与 CR（CRLF 文件）；值内部的空格保留（曲线靠空格分隔）
    k=${k#"${k%%[!$_ws]*}"}; k=${k%"${k##*[!$_ws]}"}
    v=${v#"${v%%[!$_ws]*}"}; v=${v%"${v##*[!$_ws]}"}
    # 空值（含只有空白）与缺键同义：保留上面的内置默认（安装默认文件里留空的键也走这里）
    [ -n "$v" ] || continue
    case "$k" in
      ENABLE) ENABLE=$v ;;
      RUNTIME_ENABLE) RUNTIME_ENABLE=$v ;;
      RUNTIME_TRIGGER) RUNTIME_TRIGGER=$v ;;
      RUNTIME_CURVE) RUNTIME_CURVE=$v ;;
      RUNTIME_WITHDRAW) RUNTIME_WITHDRAW=$v ;;
      BOOST_ENABLE) BOOST_ENABLE=$v ;;
      GPU_ENABLE) GPU_ENABLE=$v ;;
      GPU_CURVE) GPU_CURVE=$v ;;
      GPU_WITHDRAW) GPU_WITHDRAW=$v ;;
      CHARGE_ENABLE) CHARGE_ENABLE=$v ;;
      CHARGE_CLAMP) CHARGE_CLAMP=$v ;;
      CHARGE_CURVE) CHARGE_CURVE=$v ;;
      CHARGE_HYST) CHARGE_HYST=$v ;;
      FUSE_TEMP) FUSE_TEMP=$v ;;
      TDIE_FUSE) TDIE_FUSE=$v ;;
      TDIE_REARM) TDIE_REARM=$v ;;
      REARM_ENABLE) REARM_ENABLE=$v ;;
      REARM_TEMP) REARM_TEMP=$v ;;
      REARM_HOLD) REARM_HOLD=$v ;;
      REASSERT) REASSERT=$v ;;
      TJ_LAYER) TJ_LAYER=$v ;;
      GPU_STOCK_OFF) GPU_STOCK_OFF=$v ;;
      CHG_STOCK_OFF) CHG_STOCK_OFF=$v ;;
      FUSE_CPU_KEEP) FUSE_CPU_KEEP=$v ;;
      TJ_CURVE) TJ_CURVE=$v ;;
      TJ_CURVE_HYST) TJ_CURVE_HYST=$v ;;
      TJ_TARGET) TJ_TARGET=$v ;;
      TJ_GUARD) TJ_GUARD=$v ;;
      TJ_GUARD_HOLD) TJ_GUARD_HOLD=$v ;;
      TJ_GUARD_REARM) TJ_GUARD_REARM=$v ;;
      TJ_GUARD_COOL) TJ_GUARD_COOL=$v ;;
    esac
  done < "$CONF"
  case "$ENABLE" in 0|1) ;; *) ENABLE=1 ;; esac
  case "$RUNTIME_ENABLE" in 0|1) ;; *) RUNTIME_ENABLE=1 ;; esac
  case "$CHARGE_ENABLE" in 0|1) ;; *) CHARGE_ENABLE=1 ;; esac
  case "$CHARGE_CLAMP" in 0|1) ;; *) CHARGE_CLAMP=1 ;; esac
  case "$REARM_ENABLE" in 0|1) ;; *) REARM_ENABLE=1 ;; esac
  case "$REASSERT" in 0|1) ;; *) REASSERT=1 ;; esac
  case "$BOOST_ENABLE" in 0|1) ;; *) BOOST_ENABLE=1 ;; esac
  case "$GPU_ENABLE" in 0|1) ;; *) GPU_ENABLE=0 ;; esac
  case "$CHARGE_HYST" in ''|*[!0-9]*) CHARGE_HYST=10 ;; esac
  dec_norm CHARGE_HYST
  [ "$CHARGE_HYST" -le 50 ] || CHARGE_HYST=50
  for x in RUNTIME_TRIGGER RUNTIME_WITHDRAW FUSE_TEMP TDIE_FUSE TDIE_REARM REARM_TEMP REARM_HOLD GPU_WITHDRAW; do
    eval "n=\$$x"; case "$n" in ''|*[!0-9]*) eval "$x=0";; esac
    dec_norm "$x"
  done
  [ "$FUSE_TEMP" = 0 ] && FUSE_TEMP=480
  [ "$TDIE_FUSE" = 0 ] && TDIE_FUSE=850
  [ "$TDIE_REARM" = 0 ] && TDIE_REARM=750
  [ "$REARM_TEMP" = 0 ] && REARM_TEMP=430
  [ "$REARM_HOLD" = 0 ] && REARM_HOLD=120
  [ "$RUNTIME_TRIGGER" = 0 ] && RUNTIME_TRIGGER=51000
  tj_conf_check
}
dec_norm() { # $1=变量名：去掉纯数字值的前导零（dash/busybox 把 08、09 当八进制会让算术报错退出）
  eval "_dn=\$$1"
  while :; do case "$_dn" in 0[0-9]*) _dn=${_dn#0} ;; *) break ;; esac; done
  eval "$1=\$_dn"
}
tj_conf_check() { # 非法值回落默认；保险须高于目标、恢复门槛须低于保险
  case "$TJ_LAYER" in 0|1) ;; *) TJ_LAYER=1 ;; esac
  case "$GPU_STOCK_OFF" in 0|1) ;; *) GPU_STOCK_OFF=1 ;; esac
  case "$CHG_STOCK_OFF" in 0|1) ;; *) CHG_STOCK_OFF=1 ;; esac
  case "$FUSE_CPU_KEEP" in 0|1) ;; *) FUSE_CPU_KEEP=1 ;; esac
  case "$TJ_CURVE" in *[!0-9:/\ ]*) TJ_CURVE="" ;; esac
  case "$TJ_CURVE_HYST" in ''|*[!0-9]*) TJ_CURVE_HYST=3000 ;; esac
  dec_norm TJ_CURVE_HYST
  [ "$TJ_CURVE_HYST" -le 10000 ] || TJ_CURVE_HYST=10000
  for x in TJ_TARGET TJ_GUARD TJ_GUARD_HOLD TJ_GUARD_REARM TJ_GUARD_COOL; do
    eval "n=\$$x"; case "$n" in ''|*[!0-9]*) eval "$x=0";; esac
    dec_norm "$x"
  done
  { [ "$TJ_TARGET" -ge 80000 ] && [ "$TJ_TARGET" -le 105000 ]; } || TJ_TARGET=105000
  { [ "$TJ_GUARD" -gt "$TJ_TARGET" ] && [ "$TJ_GUARD" -le 115000 ]; } || TJ_GUARD=$((TJ_TARGET+2000))
  { [ "$TJ_GUARD_REARM" -ge 60000 ] && [ "$TJ_GUARD_REARM" -lt "$TJ_GUARD" ]; } || TJ_GUARD_REARM=95000
  [ "$TJ_GUARD_REARM" -lt "$TJ_GUARD" ] || TJ_GUARD_REARM=$((TJ_GUARD-2000))
  [ "$TJ_GUARD_HOLD" -ge 2 ] || TJ_GUARD_HOLD=4
  [ "$TJ_GUARD_COOL" -ge 2 ] || TJ_GUARD_COOL=60
}

# ============ 节点发现（按 type 解析，编号跨重启不稳定） ============
find_zone() {
  for z in /sys/class/thermal/thermal_zone*; do
    [ "$(cat "$z/type" 2>/dev/null)" = "$1" ] && { echo "$z/temp"; return 0; }
  done
  return 1
}
find_cdev() {
  for d in /sys/class/thermal/cooling_device*; do
    [ "$(cat "$d/type" 2>/dev/null)" = "$1" ] && { echo "$d"; return 0; }
  done
  return 1
}

# 定位充电投票台账：<随机>/<随机>/business-votable/curr_max
# 用 shell glob 而非 find —— 目录名含随机串，glob 更省事也足够。
# 注意 /dev 下可能同时存在多个 business-votable（不同内核模块各有一套），
# 用 curr_max 子目录且可读 status 者判定为有效。
# 结果直接放进 VOTE（找不到为空并返回 1），主循环重试时不经命令替换。
find_vote_v() {
  VOTE=""
  for _fv_d in /dev/*/*/business-votable/curr_max; do
    [ -d "$_fv_d" ] || continue
    [ -r "$_fv_d/status" ] || continue
    VOTE=$_fv_d; return 0
  done
  return 1
}
discover() {
  Z_PA1=$(find_zone pa_therm1); Z_CT=$(find_zone charger_therm); Z_PA2=$(find_zone pa_therm2)
  Z_QT=$(find_zone quiet_therm); Z_WT=$(find_zone wifi_therm); Z_BT=$(find_zone battery)
  Z_CU=$(find_zone cpu_therm)
  CD_L0=$(find_cdev cpu-cluster0); CD_L1=$(find_cdev cpu-cluster1)
  # GPU：优先 type=gpu（内核 qti_devfreq_cdev），退化到 type=kgsl（专有，语义等价）
  CD_GPU=$(find_cdev gpu); [ -n "$CD_GPU" ] || CD_GPU=$(find_cdev kgsl)
  find_vote_v
  RV=0
  for x in "$Z_PA1" "$Z_CT" "$Z_PA2" "$Z_QT" "$Z_WT" "$Z_BT" "$Z_CU"; do
    [ -n "$x" ] || RV=1
  done
  [ -n "$CD_L0" ] || RV=1
  # votable 缺失时充电侧交还原厂；主循环重试发现。
  log "discover: pa1=$Z_PA1 ct=$Z_CT pa2=$Z_PA2 qt=$Z_QT wt=$Z_WT bt=$Z_BT cu=$Z_CU l0=$CD_L0 l1=$CD_L1 gpu=${CD_GPU:-MISSING} vote=${VOTE:-MISSING} missing=$RV"
  return $RV
}

read_temp() { # 输出版：测试和非周期路径使用；主循环用 rtemp 直接取变量，不经命令替换
  rtemp "$1" || return 1
  echo "$RTEMP"
}

read_value() { # rval 的输出版，只在命令替换里用（末尾换行由命令替换去掉）；热路径用 rval 直接取变量
  rval "$1" || return 1
  printf '%s\n' "$RVAL"   # 不用 echo：文本值可能是 -n 或含反斜杠
}

# ============ 变量版读取（主循环热路径） ============
# 结果写进全局变量，不经命令替换：正常数字读数不产生任何子进程。
# 异常输入仍走原来的外部命令，保持与输出版相同的结果和返回码（由 test_daemon_overhead 逐例对照）。
# rtemp：read_temp 的变量版。合法读数放进 RTEMP；无效或读不到时 RTEMP 为空并返回 1
rtemp() {
  RTEMP=""
  [ -n "$1" ] || return 1
  _rt_v=""
  {
    while IFS= read -r _rt_line || [ -n "$_rt_line" ]; do
      _rt_v="$_rt_v$_rt_line"
    done < "$1"
  } 2>/dev/null || return 1
  # 空白、CR、多行等异常输入沿用原清理语义（只在这种情况下启动 tr）
  case "$_rt_v" in *[!0-9-]*) _rt_v=$(printf '%s' "$_rt_v" | tr -d ' \r\n') ;; esac
  case "$_rt_v" in ''|-|*[!0-9-]*|?*-*) return 1 ;; esac
  [ "$_rt_v" -lt -40000 ] && return 1
  [ "$_rt_v" -gt 200000 ] && return 1
  RTEMP=$_rt_v
}
# rval：单值节点读进 RVAL，结果与返回码等于 $(cat 文件)（read_value 是它的输出版）；
# 数字走内建快路径，文本、多行、空值仍由 cat 取原始字节（命令替换去掉末尾换行）
rval() {
  RVAL=""
  [ -n "$1" ] || return 1
  _rv_value=""; _rv_sep=""
  {
    while IFS= read -r _rv_line || [ -n "$_rv_line" ]; do
      _rv_value="$_rv_value$_rv_sep$_rv_line"
      _rv_sep='
'
    done < "$1"
  } 2>/dev/null || return 1
  case "$_rv_value" in
    ''|*[!0-9-]*) RVAL=$(cat "$1" 2>/dev/null) ;;
    *) RVAL=$_rv_value ;;
  esac
}
# rclean：等同 $(cat 文件 | tr -d ' \r\n')，结果放进 RVAL；只有含空白或非数字内容时才启动 tr
rclean() {
  rval "$1"
  case "$RVAL" in *[!0-9-]*) RVAL=$(printf '%s' "$RVAL" | tr -d ' \r\n') ;; esac
  return 0
}

# ============ 体感温度合成 ============
# 权重来自 normal 场景的 [VIRTUAL-SENSOR-FORMULA-*]，全设备唯一、与场景无关（已实测 scene 6/11/7 均无定义块）。
# 无效传感器用 35000(35.0°C) 中性值兜底，避免单项异常把结果拉飞。
# 原始读数另存 S_*（无效为空），状态文件的 sensors 行直接复用本轮读数
calc_body() {
  rtemp "$Z_PA1"; S_PA1=$RTEMP; p1=${RTEMP:-35000}
  rtemp "$Z_CT";  S_CT=$RTEMP;  ct=${RTEMP:-35000}
  rtemp "$Z_PA2"; S_PA2=$RTEMP; p2=${RTEMP:-35000}
  rtemp "$Z_QT";  S_QT=$RTEMP;  qt=${RTEMP:-35000}
  rtemp "$Z_WT";  S_WT=$RTEMP;  wt=${RTEMP:-35000}
  rtemp "$Z_BT";  S_BT=$RTEMP;  bt=${RTEMP:-35000}
  rtemp "$Z_CU";  S_CU=$RTEMP;  cu=${RTEMP:-35000}
  f=$(( (-182*p1 -80*ct +80*p2 +1082*qt -360*wt +35*bt +340*cu)/1000 + 1704 ))
  b=$(( (-115*p1 -138*ct +124*p2 +775*qt -265*wt +209*bt +373*cu)/1000 + 212 ))
  l=$(( (-215*p1 -3*ct +516*p2 +866*qt -369*wt -30*bt +82*cu)/1000 + 3779 ))
  r=$(( (-130*p1 -99*ct +48*p2 +1140*qt -318*wt +30*bt +251*cu)/1000 + 1191 ))
  t=$(( (-195*p1 -13*ct +350*p2 +1065*qt -356*wt -74*bt +84*cu)/1000 + 3290 ))
  m=$f
  [ "$b" -gt "$m" ] && m=$b
  [ "$l" -gt "$m" ] && m=$l
  [ "$r" -gt "$m" ] && m=$r
  [ "$t" -gt "$m" ] && m=$t
  # 公式在毫摄氏度(m°C)域计算；对外统一换算为 0.1°C（与 config 曲线阈值同单位）
  BODY=$(( m / 100 ))
  DIR_F=$(( f / 100 )); DIR_B=$(( b / 100 )); DIR_L=$(( l / 100 ))
  DIR_R=$(( r / 100 )); DIR_T=$(( t / 100 ))
}

# ============ 曲线查表 ============
# 条目 "阈值:值" 升序；温度 >= 阈值即应用该值。取最后一个命中的档。
# CURVE_HIT=1 命中；CURVE_VAL=该档值。未命中（低于首档）时 CURVE_HIT=0。
curve_lookup() { # $1=温度 $2=曲线
  _t=$1; CURVE_HIT=0; CURVE_VAL=""
  for e in $2; do
    th=${e%%:*}; vl=${e#*:}
    case "$th" in ''|*[!0-9]*) continue;; esac
    case "$vl" in ''|*[!0-9]*) continue;; esac
    if [ "$_t" -ge "$th" ]; then CURVE_HIT=1; CURVE_VAL=$vl; fi
  done
  [ "$CURVE_HIT" = 1 ]
}

# 目标频率 -> 冷却设备 state（表降序；取第一个 <= target 的索引；target 高于表首则 0）
# 运行曲线查表：条目 "温度:性能核[/Prime核]"
#   CURVE_V0 = 性能核上限(Hz)，0 = 该簇不限制
#   CURVE_V6 = Prime 核上限(Hz)，0 = 该簇不限制，空 = 按与性能核相同的 state 索引跟随
# 单值条目为 0 时跳过：不当作不限制，也不触发交还；过热交还只由 RUNTIME_WITHDRAW 控制
curve_lookup_rt() { # $1=体感温度 $2=曲线
  _t=$1; CURVE_HIT=0; CURVE_V0=""; CURVE_V6=""
  for e in $2; do
    th=${e%%:*}; rest=${e#*:}
    case "$th" in ''|*[!0-9]*) continue;; esac
    case "$rest" in */*) v0=${rest%%/*}; v6=${rest#*/} ;; *) v0=$rest; v6="" ;; esac
    case "$v0" in ''|*[!0-9]*) continue;; esac
    if [ -n "$v6" ]; then case "$v6" in *[!0-9]*) v6="" ;; esac; fi
    if [ -z "$v6" ] && [ "$v0" = 0 ]; then continue; fi
    if [ "$_t" -ge "$th" ]; then CURVE_HIT=1; CURVE_V0=$v0; CURVE_V6=$v6; fi
  done
  [ "$CURVE_HIT" = 1 ]
}

# 档位序号：命中的最后一档序号（1 起），低于首档为 0；CURVE_VAL 同 curve_lookup
curve_band() { # $1=温度 $2=曲线
  _t=$1; BAND=0; CURVE_VAL=""; _i=0
  for e in $2; do
    th=${e%%:*}; vl=${e#*:}
    case "$th" in ''|*[!0-9]*) continue;; esac
    case "$vl" in ''|*[!0-9]*) continue;; esac
    _i=$((_i+1))
    if [ "$_t" -ge "$th" ]; then BAND=$_i; CURVE_VAL=$vl; fi
  done
}
band_value() { # $1=序号 $2=曲线 -> CURVE_VAL
  _i=0; CURVE_VAL=""
  for e in $2; do
    th=${e%%:*}; vl=${e#*:}
    case "$th" in ''|*[!0-9]*) continue;; esac
    case "$vl" in ''|*[!0-9]*) continue;; esac
    _i=$((_i+1)); [ "$_i" = "$1" ] && { CURVE_VAL=$vl; return 0; }
  done
}

sof_v() { # $1=target $2=降序表 -> SOF（state 序号）；直接写变量，循环变量用私有名，不碰 calc_body 的 f
  _sf_first=${2%% *}
  [ "$1" -ge "$_sf_first" ] && { SOF=0; return 0; }
  _sf_i=0
  for _sf_f in $2; do
    [ "$_sf_f" -le "$1" ] && { SOF=$_sf_i; return 0; }
    _sf_i=$((_sf_i+1))
  done
  SOF=$((_sf_i-1))
}

# ============ 动作 ============
set_cpu_state() { # $1=p0 的 state $2=p6 的 state；两簇都写入且读回一致才返回 0
  _cs_rc=0
  if [ -n "$CD_L0" ]; then
    echo "$1" 2>/dev/null > "$CD_L0/cur_state" || _cs_rc=1
    rval "$CD_L0/cur_state"; [ "$RVAL" = "$1" ] || _cs_rc=1
  else _cs_rc=1; fi
  if [ -n "$CD_L1" ]; then
    echo "$2" 2>/dev/null > "$CD_L1/cur_state" || _cs_rc=1
    rval "$CD_L1/cur_state"; [ "$RVAL" = "$2" ] || _cs_rc=1
  else _cs_rc=1; fi
  return $_cs_rc
}
# boost 开关：独立于温控曲线。关闭它只是削掉 Prime 核最高的两档
# （4608000/4512000，硬件原生档位，驱动归类在 boost 频率表里），
# 用来降低单核峰值功耗；代价是 Prime 峰值性能下降约 4.4%。
boost_apply()    { [ -e "$BOOSTF" ] && echo 0 > "$BOOSTF" 2>/dev/null; }
boost_restore()  { [ -e "$BOOSTF" ] && echo 1 > "$BOOSTF" 2>/dev/null; }

nolimit_on()  { echo "$RUNTIME_TRIGGER" > "$NLIMIT" 2>/dev/null; }
nolimit_off() { # 读回为 0 才算撤销；节点不存在视为无需撤销
  [ -e "$NLIMIT" ] || return 0
  echo 0 2>/dev/null > "$NLIMIT"
  rval "$NLIMIT"; [ "$RVAL" = 0 ]
}

runtime_release() { # 撤销运行曲线，交还原厂；以 cpu_nolimit_temp 读回 0 为准
  nolimit_off; _rr=$?
  # 冷却设备尽力归零一次即可：交还后由原厂接管，不能为了读回一致反复重写
  set_cpu_state 0 0 || :
  return $_rr
}
RT_REL=0   # 1 = 上次交还原厂未确认，下一轮继续撤
rt_release() { # $1 = 交还成功后的 RT_DESC
  # 首次交还：撤豁免并把两簇冷却设备归零一次。之后的重试只撤豁免——冷却设备此时归原厂所有，
  # 原厂在两轮之间重新写入的限频不能被清掉
  if [ "$RT_REL" = 1 ]; then nolimit_off; else runtime_release; fi
  if [ $? = 0 ]; then
    RT_ACTIVE=0; RT_DESC=$1; RT_REL=0; return 0
  fi
  RT_ACTIVE=0; RT_REL=1
  [ "$RT_DESC" != release_error ] && log "runtime: release not confirmed (nolimit=$(read_value "$NLIMIT")); will retry"
  RT_DESC=release_error
  return 1
}

charge_bypass() {   # 放行：撤销全部热控投票 + 清 force
  if [ -e "$VOTE/force_active" ]; then
    echo 0 > "$VOTE/force_active" 2>/dev/null || return 1
  fi
  echo 1 > "$WTR" 2>/dev/null
}
charge_limit() {    # $1=目标 mA；任何写失败都交还原厂，由调用方记录失败模式
  if [ -z "$VOTE" ] || [ ! -e "$VOTE/force_val" ] || [ ! -e "$VOTE/force_active" ]; then
    [ "$VOTE_WARNED" != 1 ] && { log "charge: votable 不可用，恢复原厂"; VOTE_WARNED=1; }
    return 1
  fi
  echo 0 > "$WTR" 2>/dev/null || return 1
  echo "$1" > "$VOTE/force_val" 2>/dev/null || return 1
  echo 1 > "$VOTE/force_active" 2>/dev/null || return 1
  rval "$VOTE/force_active"; [ "$RVAL" = 1 ] || return 1
  rval "$VOTE/force_val"; [ "$RVAL" = "$1" ] || return 1
  VOTE_WARNED=0
  return 0
}
charge_original() { # 回原厂；两项均尝试，不能因前一项失败漏掉另一项
  _restore_rc=0
  if [ -e "$VOTE/force_active" ]; then
    echo 0 > "$VOTE/force_active" 2>/dev/null || _restore_rc=1
  fi
  echo 0 > "$WTR" 2>/dev/null || _restore_rc=1
  return "$_restore_rc"
}
# 充电器（adapter）投票：启用（en=1）时把其上限 mA 放进 ADPV，可能为 0（充电器明确要求不给电流）；
# 未启用、找不到或格式不对时 ADPV 为空，此时不钳位。旧实现不看 en，并把 v=0 当成"读不到"而不钳位。
# 取 status 中第一行以 "curr_max: adapter:" 开头者；en=、v= 各取该行最后一次出现后紧跟的数字
# （与原 grep -m1 加贪婪 sed 的结果一致），内建解析，不启动 grep/sed
adapter_vote_v() {
  ADPV=""; _al=""
  {
    while IFS= read -r _al_line || [ -n "$_al_line" ]; do
      case "$_al_line" in 'curr_max: adapter:'*) _al=$_al_line; break ;; esac
    done < "$VOTE/status"
  } 2>/dev/null
  case "$_al" in *en=*) _ae=${_al##*en=}; _ae=${_ae%%[!0-9]*} ;; *) _ae="" ;; esac
  case "$_al" in *v=*) _av=${_al##*v=}; _av=${_av%%[!0-9]*} ;; *) _av="" ;; esac
  [ "$_ae" = 1 ] || return 0
  case "$_av" in ''|*[!0-9]*) return 0 ;; esac
  ADPV=$_av
}
# 台账 status 里第一条含 effective= 的行，取最后一个 effective= 之后的内容放进 S_EFF（同原 sed+head）
vote_effective() {
  S_EFF=""
  {
    while IFS= read -r _se_line || [ -n "$_se_line" ]; do
      case "$_se_line" in *effective=*) S_EFF=${_se_line##*effective=}; break ;; esac
    done < "$VOTE/status"
  } 2>/dev/null
  return 0
}

