#!/system/bin/sh
# xiaomi17_charge_thermal — 守护进程
#   运行侧：自合成体感温度(5 方位取最大) -> 分级频率上限。
#           用 cpu_nolimit_temp 豁免原厂 SS 表，再通过 cpu-cluster0/1 冷却设备施加曲线（替代式）。
#   充电侧：电池温度 -> 分级电流上限。用 votable curr_max 的 force_val 覆盖选举值；
#           最热档回退原厂（force_active=0 + wired_thermal_remove=0），不用 force_val=0。
#   保护：电池 FUSE_TEMP / CP die TDIE_FUSE 双保险丝优先级最高，触发即恢复充电原厂；电池来源另把芯片阈值回 95°C，
#         FUSE_CPU_KEEP=0 时还撤 CPU/GPU 曲线（默认 1 保留）。
#   所有阈值支持运行时改 config.conf（守护每循环检测 mtime 自动重载）。
export PATH="/data/adb/ksu/bin:/data/adb/magisk:/system/bin:$PATH"

SELFDIR=$(dirname "$0")
DATA=${XTC_DATA:-/data/adb/xiaomi_charge_thermal}
CONF="$DATA/config.conf"
LOG="$DATA/engine.log"
PIDF="$DATA/engine.pid"
STATEF="$DATA/state.txt"

TM=/sys/class/thermal/thermal_message
NLIMIT=$TM/cpu_nolimit_temp
SCONF=$TM/sconfig
WTR=/sys/class/xm_power/charger/charger_thermal/wired_thermal_remove
BATTT=/sys/class/power_supply/battery/temp
TDIEF=/sys/class/xm_power/cp_master/tdie
CP_VBUS=/sys/class/xm_power/cp_master/vbus      # 电荷泵输入电压(mV)，0 = 电荷泵未工作
CP_IBUS=/sys/class/xm_power/cp_master/ibus      # 电荷泵输入电流(mA)
WCTRL=/sys/class/xm_power/charger/charger_thermal/wired_ctrl_limit   # 系统充电温控档位（0 = 不介入）
BOOSTF=/sys/devices/system/cpu/cpufreq/boost
# votable 根目录：debugfs 挂载在 /dev 下，**两段目录名每次开机随机化**
# （实测 ksm_wnuw/ngn_fsjb → kziymrmw/nujxhwkc），因此必须动态发现，不能写死。
# 由 find_vote() 在启动时填充，指向 .../business-votable/curr_max
VOTE=""

# —— 冷却设备标定表从 freq_table.conf 读取（单一来源，WebUI 也用它生成下拉选项）——
CDEV_F0=""
CDEV_F6=""
if [ -f "$SELFDIR/freq_table.conf" ]; then
  CDEV_F0=$(sed -n 's/^F0=//p' "$SELFDIR/freq_table.conf" | head -1)
  CDEV_F6=$(sed -n 's/^F6=//p' "$SELFDIR/freq_table.conf" | head -1)
fi
# 兜底：标定表缺失时用 policy0 的可用频率降序（方向正确，但 p6 会退化为按频率查表）
if [ -z "$CDEV_F0" ]; then
  CDEV_F0=$(cat /sys/devices/system/cpu/cpufreq/policy0/scaling_available_frequencies 2>/dev/null | tr ' ' '\n' | sort -rn | tr '\n' ' ')
fi
if [ -z "$CDEV_F6" ]; then
  CDEV_F6=$(cat /sys/devices/system/cpu/cpufreq/policy6/scaling_available_frequencies 2>/dev/null | tr ' ' '\n' | sort -rn | tr '\n' ' ')
fi

# —— GPU 冷却设备标定表（同样单一来源）——
CDEV_G0=""
if [ -f "$SELFDIR/gpu_freq_table.conf" ]; then
  CDEV_G0=$(sed -n 's/^G0=//p' "$SELFDIR/gpu_freq_table.conf" | head -1)
fi
# 兜底：直接用 kgsl 的可用频率（本就是降序，等于 state 顺序）
if [ -z "$CDEV_G0" ]; then
  CDEV_G0=$(cat /sys/class/kgsl/kgsl-3d0/gpu_available_frequencies 2>/dev/null)
fi

mkdir -p "$DATA" 2>/dev/null

# 单实例保护：mkdir 原子锁。
# 不用扫描 /proc —— 两个实例几乎同时启动时，先启动者的 /proc 条目 cmdline 可能尚未填充，
# 会让双方都通过检查。mkdir 是原子的，不存在这个窗口。
LOCK="$DATA/daemon.lock"
_acquire=0
if mkdir "$LOCK" 2>/dev/null; then
  _acquire=1
else
  lpid=$(cat "$LOCK/pid" 2>/dev/null)
  if [ -z "$lpid" ]; then
    # mkdir 成功与写入 pid 之间存在窗口，稍等再判定，避免把正在获取锁的实例误判为陈旧锁
    _w=0
    while [ $_w -lt 10 ] && [ -z "$lpid" ]; do
      sleep 1; _w=$((_w+1))
      lpid=$(cat "$LOCK/pid" 2>/dev/null)
    done
  fi
  # 判定锁持有者是否真的还活着：**必须校验 cmdline，不能只看 /proc/$pid 是否存在**。
  # 重启后 PID 会重新分配，陈旧锁里的 PID 极易被新进程复用；
  # 只检查存在性会导致守护误判"已有实例"并永久拒绝启动（实测复现）。
  # 陈旧锁里的 PID 也可能恰好分给了本进程自己：那一定不是另一个实例，按陈旧锁接管。
  if [ -n "$lpid" ] && [ "$lpid" != "$$" ] && [ -d "/proc/$lpid" ]; then
    case "$(cat "/proc/$lpid/cmdline" 2>/dev/null | tr '\0' ' ')" in
      *"$SELFDIR/run.sh"*)
        echo "$(date '+%Y-%m-%d %H:%M:%S') [run] another instance alive (pid=$lpid); exit" >> "$DATA/engine.log" 2>/dev/null
        exit 0
        ;;
      *)
        echo "$(date '+%Y-%m-%d %H:%M:%S') [run] stale lock (pid=$lpid is not run.sh); taking over" >> "$DATA/engine.log" 2>/dev/null
        ;;
    esac
  fi
  # 陈旧锁（持有者已死）：接管
  rm -rf "$LOCK" 2>/dev/null
  mkdir "$LOCK" 2>/dev/null && _acquire=1
fi
if [ "$_acquire" != 1 ]; then
  echo "$(date '+%Y-%m-%d %H:%M:%S') [run] lock contention; exit" >> "$DATA/engine.log" 2>/dev/null
  exit 0
fi
echo $$ > "$LOCK/pid" 2>/dev/null

echo $$ > "$PIDF" 2>/dev/null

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
find_vote() {
  for d in /dev/*/*/business-votable/curr_max; do
    [ -d "$d" ] || continue
    [ -r "$d/status" ] || continue
    echo "$d"; return 0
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
  VOTE=$(find_vote)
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

# 单值节点的数字快路径；异常/多行/文本仍由cat保持原始字节语义。
# 结果仍经命令替换去掉末尾换行，不改变调用方的失败判定或读回次数。
read_value() {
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
    ''|*[!0-9-]*) cat "$1" 2>/dev/null ;;
    *) echo "$_rv_value" ;;
  esac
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
# rval：read_value 的变量版。RVAL 等于 $(read_value 文件) 的结果，返回码相同；
# 文本、多行、空值仍由 cat 取原始字节（命令替换去掉末尾换行）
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

# ============ 配置层（mi_thermald 覆盖目录） ============
# 两套载荷，均由原厂 /odm/etc 解码后裁剪、其余字节不变，各带 manifest.txt（文件名 原厂SHA-256 载荷SHA-256）：
#   thermal/              只删 device=dynamic_ttj 段
#   thermal-nogpu/        另删专用 GPU monitor 段（device=gpu）；BCL 等混合保护段保留
#   thermal-nochg/        另删原厂按机身温度压充电的段（monitor/device=battery 与 sic/device=thermal_fcc_override）；无线充电段保留
#   thermal-nogpu-nochg/  同时删 GPU 段与充电段
# 载荷集名：base | nogpu | nochg | nogpu-nochg
# 只在原厂文件逐一匹配、目标目录为空或只含本模块文件时写入；从不覆盖或删除他人文件。
# 应用时把两套清单合并存到数据目录，模块目录消失或卸载时仍能按哈希撤下自己的文件。
# 数据目录清单同时保留目标目录中仍存在的旧载荷条目：载荷升级（输出哈希变化）后旧文件仍认作本模块所有，
# 被新载荷覆盖或撤下后才从清单中去掉。
LAYER_DST=${XTC_LAYER_DST:-/data/vendor/thermal/config}
LAYER_ODM=${XTC_LAYER_ODM:-/odm/etc}
LAYER_PEER=${XTC_LAYER_PEER:-/data/adb/modules/Eclipse}
LAYER_MAN="$DATA/layer.manifest"
LAYER=off; LAYER_SET=""
sha_of() { sha256sum "$1" 2>/dev/null | cut -d' ' -f1; }
thermald_restart() {
  _old=$(pidof mi_thermald 2>/dev/null)
  setprop ctl.restart mi_thermald 2>/dev/null
  _w=0
  while [ $_w -lt 20 ]; do
    sleep 0.5; _w=$((_w+1))
    _new=$(pidof mi_thermald 2>/dev/null)
    [ -n "$_new" ] && [ "$_new" != "$_old" ] && return 0
  done
  return 1
}
LAYER_SETS="base nogpu nochg nogpu-nochg"
layer_set_dir() { case "$1" in base|'') echo "$SELFDIR/thermal" ;; *) echo "$SELFDIR/thermal-$1" ;; esac; }
layer_mod_manifests() { # 模块目录中现有的载荷清单
  _u=""
  for _m in "$SELFDIR/thermal/manifest.txt" "$SELFDIR/thermal-nogpu/manifest.txt" "$SELFDIR/thermal-nochg/manifest.txt" "$SELFDIR/thermal-nogpu-nochg/manifest.txt"; do
    [ -f "$_m" ] && _u="$_u $_m"
  done
  echo $_u
}
layer_manifests() { # 所有权依据：模块清单 + 数据目录记录（含尚未撤下的旧载荷）
  _u=$(layer_mod_manifests)
  [ -f "$LAYER_MAN" ] && _u="$_u $LAYER_MAN"
  echo $_u
}
layer_owned() { # 目标目录中哈希与任一清单的载荷哈希一致的文件名（每个文件只列一次）
  _ms=$(layer_manifests); [ -n "$_ms" ] || return 0
  {
    cat $_ms 2>/dev/null | sed 's/^/M /'
    for _f in "$LAYER_DST"/*; do
      [ -f "$_f" ] || continue
      echo "D ${_f##*/} $(sha_of "$_f")"
    done
  } | awk '$1=="M" {own[$2" "$4]=1; next} $1=="D" && (($2" "$3) in own) {print $2}'
}
layer_record() { # 写数据目录清单：当前模块清单 + 目标目录中仍存在的旧条目
  _ms=$(layer_mod_manifests)
  _lr_old=""
  if [ -f "$LAYER_MAN" ]; then
    # 模块清单中的行无条件进入新记录，无需再按旧记录重复核对同一行。
    # 只对模块清单不含的历史行核对现有目标；每次调用重新读取，不跨轮缓存。
    _lr_old=$(awk 'FILENAME != ARGV[ARGC-1] {known[$0]=1; next} !($0 in known) {print}' $_ms "$LAYER_MAN" 2>/dev/null) || return 1
  fi
  {
    [ -n "$_ms" ] && cat $_ms
    if [ -n "$_lr_old" ]; then
      while read -r _name _src _out; do
        [ -n "$_name" ] || continue
        [ -f "$LAYER_DST/$_name" ] && [ "$(sha_of "$LAYER_DST/$_name")" = "$_out" ] && echo "$_name $_src $_out"
      done <<EOF
$_lr_old
EOF
    fi
  } | sort -u 2>/dev/null > "$LAYER_MAN.tmp" || { rm -f "$LAYER_MAN.tmp" 2>/dev/null; return 1; }
  # 目标被目录或其他非普通文件占住时 mv 会把临时文件移进去而“成功”：先拒绝，再核对落盘内容
  if [ -e "$LAYER_MAN" ] && { [ ! -f "$LAYER_MAN" ] || [ -L "$LAYER_MAN" ]; }; then
    rm -f "$LAYER_MAN.tmp" 2>/dev/null; return 1
  fi
  [ -s "$LAYER_MAN.tmp" ] || { rm -f "$LAYER_MAN.tmp" 2>/dev/null; return 1; }
  _rh=$(sha_of "$LAYER_MAN.tmp")
  mv -f "$LAYER_MAN.tmp" "$LAYER_MAN" 2>/dev/null || { rm -f "$LAYER_MAN.tmp" 2>/dev/null; return 1; }
  [ -f "$LAYER_MAN" ] && [ ! -L "$LAYER_MAN" ] && [ "$(sha_of "$LAYER_MAN")" = "$_rh" ]
}
layer_match() { # $1=清单：目标目录中哈希与该清单一致的文件数
  _n=0
  [ -f "$1" ] || { echo 0; return; }
  while read -r _name _src _out; do
    [ -n "$_name" ] || continue
    [ -f "$LAYER_DST/$_name" ] && [ "$(sha_of "$LAYER_DST/$_name")" = "$_out" ] && _n=$((_n+1))
  done < "$1"
  echo $_n
}
layer_owned_count() { layer_owned | wc -l | tr -d ' '; }
layer_is_ours() { # $1=文件名 $2=哈希
  for _m in $(layer_manifests); do
    awk -v n="$1" -v h="$2" '$1==n && $3==h {f=1} END{exit !f}' "$_m" && return 0
  done
  return 1
}
# 撤下后的恢复确认：dynamic_tj 读回 95000、mi_thermald 重启确认。任一未确认就保留待恢复，
# 调用方报 error:restore 并 30 秒重试，不能报 off/skip（文件已删、所有权已清，之后不会再有人补做）。
# 阈值回写每次重试都做；服务重启每次最多阻塞主循环约 10 秒，连续失败按重试机会退避：
# 第 n 次失败后跳过 0/1/3/7/9 次机会（间隔约 30/60/120/240/300 秒封顶），避免反复阻塞或反复重启服务。
# 接管后服务重启未确认同样记为待重启（LAYER_RS_TD=1），按同一退避补做；此时文件已放好、服务尚未重载。
# 待恢复标记落盘到 $LAYER_PEND：守护被重启（ctl restart、原地部署、崩溃）后新实例读回补做。
# 服务重启最长阻塞约 10 秒，期间收到 TERM 会在当前命令后退出：删除或放入服务要加载的文件之前，
# 先把"需要重启"记为待办并落盘（layer_td_hold），退出清理再落盘一次，新实例才能补重启。
LAYER_RS_DTJ=0; LAYER_RS_TD=0; LAYER_RS_N=0; LAYER_RS_WAIT=0
LAYER_PEND="$DATA/layer.pending"
LAYER_FRESH=""   # 本轮新放（目标原本不存在）、服务还没加载过的文件：撤下它们不需要重启服务
layer_rs_td_new() { # 删掉了服务已加载的文件：需要重启。已在待重启时沿用现有退避，不清零计数
  [ "$LAYER_RS_TD" = 1 ] && return 0
  LAYER_RS_TD=1; LAYER_RS_N=0; LAYER_RS_WAIT=0
}
layer_td_try() { # 有待重启时按退避尝试一次；没有待办或重启确认返回 0
  [ "$LAYER_RS_TD" = 1 ] || return 0
  if [ "$LAYER_RS_WAIT" -gt 0 ]; then LAYER_RS_WAIT=$((LAYER_RS_WAIT-1)); return 1; fi
  if thermald_restart; then LAYER_RS_TD=0; LAYER_RS_N=0; return 0; fi
  LAYER_RS_N=$((LAYER_RS_N+1))
  case "$LAYER_RS_N" in 1) LAYER_RS_WAIT=0 ;; 2) LAYER_RS_WAIT=1 ;; 3) LAYER_RS_WAIT=3 ;; 4) LAYER_RS_WAIT=7 ;; *) LAYER_RS_WAIT=9 ;; esac
  log "layer: mi_thermald restart not confirmed (attempt $LAYER_RS_N); next attempt in ~$(( (LAYER_RS_WAIT+1)*30 ))s"
  return 1
}
layer_restore() {
  if [ "$LAYER_RS_DTJ" = 1 ]; then
    if dyntj_write "$TJ_FACTORY"; then LAYER_RS_DTJ=0; else log "layer: dynamic_tj $TJ_FACTORY not confirmed after revert; will retry"; fi
  fi
  layer_td_try
  [ "$LAYER_RS_DTJ" = 0 ] && [ "$LAYER_RS_TD" = 0 ]
}
layer_pend_save() { # 有待恢复就落盘，全部确认后删除；内容不变不重写
  if [ "$LAYER_RS_DTJ$LAYER_RS_TD" = 00 ]; then
    [ -e "$LAYER_PEND" ] && rm -f "$LAYER_PEND" 2>/dev/null
    return 0
  fi
  _pv="dtj=$LAYER_RS_DTJ td=$LAYER_RS_TD"
  [ "$(read_value "$LAYER_PEND")" = "$_pv" ] && return 0
  echo "$_pv" > "$LAYER_PEND" 2>/dev/null || log "layer: cannot save pending restore to $LAYER_PEND"
}
layer_td_hold() { # 即将改动服务已加载或要加载的文件：先记为待重启并落盘；之前的待重启状态存在 _hold
  _hold="$LAYER_RS_TD $LAYER_RS_N $LAYER_RS_WAIT"
  layer_rs_td_new; layer_pend_save
}
layer_td_unhold() { # $1=_hold：实际没有改动服务要加载的文件，回到预记之前的状态（磁盘由下次落盘更正）
  set -- $1; LAYER_RS_TD=$1; LAYER_RS_N=$2; LAYER_RS_WAIT=$3
}
layer_pend_load() { # 启动时读回上一实例没确认的恢复：按待恢复处理，首轮同步时补做
  [ -f "$LAYER_PEND" ] || return 0
  _pv=$(read_value "$LAYER_PEND")
  case "$_pv" in *dtj=1*) LAYER_RS_DTJ=1 ;; esac
  case "$_pv" in *td=1*) LAYER_RS_TD=1 ;; esac
  [ "$LAYER_RS_DTJ$LAYER_RS_TD" = 00 ] && { rm -f "$LAYER_PEND" 2>/dev/null; return 0; }
  LAYER="error:restore"
  log "layer: pending restore from previous run ($_pv)"
}
layer_tmp_clean() { rm -f "$LAYER_DST"/.xtc.*.tmp 2>/dev/null; }   # 复制中断留下的本模块临时文件
layer_out() { # $1 = 撤下/跳过后的目标状态；恢复未确认则报 error:restore
  if layer_restore; then LAYER=$1; else LAYER="error:restore"; fi
}
layer_revert() { # 只删本模块的文件；阈值先回出厂（即使删除失败，放宽不能残留）；全部删净才返回 0
  layer_tmp_clean
  _rm=0; _own=$(layer_owned)
  if [ -n "$_own" ]; then
    if dyntj_write "$TJ_FACTORY"; then LAYER_RS_DTJ=0; else LAYER_RS_DTJ=1; fi
  fi
  _rmall=0; _hold=""
  # 要删的文件里有服务已加载过的：删之前先记待重启并落盘，删到一半被结束也不丢
  for _name in $_own; do
    case " $LAYER_FRESH " in *" $_name "*) ;; *) layer_td_hold; break ;; esac
  done
  for _name in $_own; do
    chattr -i "$LAYER_DST/$_name" 2>/dev/null
    if rm -f "$LAYER_DST/$_name" 2>/dev/null && [ ! -e "$LAYER_DST/$_name" ]; then
      _rmall=$((_rmall+1))
      case " $LAYER_FRESH " in *" $_name "*) ;; *) _rm=$((_rm+1)) ;; esac
    fi
  done
  LAYER_FRESH=""
  _left=$(layer_owned_count)
  [ "$_left" = 0 ] && rm -f "$LAYER_MAN" 2>/dev/null
  LAYER_SET=""
  [ "$_rmall" -gt 0 ] && log "layer: reverted $_rmall files"
  # 只有删掉服务已加载过的文件才需要重启服务（由 layer_restore 重启并确认）；一个也没删掉就撤回预记
  [ "$_rm" -gt 0 ] || [ -z "$_hold" ] || layer_td_unhold "$_hold"
  if [ "$_left" != 0 ]; then
    log "layer: revert incomplete, $_left files left; threshold set to $TJ_FACTORY, will retry"
    # 已删掉的文件不等全部删净：立即让服务重新加载回到原厂规则；未确认的留待后续重试（按退避）
    layer_restore
    return 1
  fi
  return 0
}
layer_drop() { # 有本模块文件就撤下；撤不净返回 1（调用方报 error:revert，不能报 off/skip）
  layer_tmp_clean
  # 原先已接管：先回出厂阈值。即使所有权记录已丢、认不出自己的文件，放宽也不能残留
  case "$LAYER" in active|error:*)
    if dyntj_write "$TJ_FACTORY"; then LAYER_RS_DTJ=0; else LAYER_RS_DTJ=1; fi ;;
  esac
  [ "$(layer_owned_count)" -gt 0 ] || return 0
  layer_revert
}
# 已经接管且无需换载荷时，批量核对全部原厂、载荷和目标文件。
# 每次重新读取清单并重新计算哈希；失败只回到原有逐文件诊断/恢复路径。
# 不改节点、文件或状态；仅接受简单唯一文件名和完整SHA256，其余走原路径。
layer_batch_current() {
  _bc_src=""; _bc_out=""; _bc_ok=""; _bc_names=" "; _bc_n=0
  while read -r _bc_name _bc_s _bc_o _bc_extra; do
    [ -n "$_bc_name" ] || continue
    [ -z "$_bc_extra" ] || return 1
    case "$_bc_name" in .|..|-*|*[!a-zA-Z0-9._-]*) return 1 ;; esac
    case "$_bc_s$_bc_o" in *[!a-f0-9]*) return 1 ;; esac
    [ "${#_bc_s}" = 64 ] && [ "${#_bc_o}" = 64 ] || return 1
    case "$_bc_names" in *" $_bc_name "*) return 1 ;; esac
    _bc_names="$_bc_names$_bc_name "
    if [ "$_bc_n" -gt 0 ]; then
      _bc_src="$_bc_src
"; _bc_out="$_bc_out
"; _bc_ok="$_bc_ok
"
    fi
    _bc_src="$_bc_src$_bc_s  $_bc_name"
    _bc_out="$_bc_out$_bc_o  $_bc_name"
    _bc_ok="${_bc_ok}${_bc_name}: OK"
    _bc_n=$((_bc_n+1))
  done < "$LAYER_SRC/manifest.txt"
  # 非完整末行不走快路径，也不接受空清单。
  [ -z "$_bc_name" ] && [ "$_bc_n" -gt 0 ] || return 1
  _bc_count=0
  for _bc_f in "$LAYER_DST"/*; do
    [ -e "$_bc_f" ] || continue
    [ -f "$_bc_f" ] || return 1
    _bc_b=${_bc_f##*/}
    case "$_bc_names" in *" $_bc_b "*) ;; *) return 1 ;; esac
    _bc_count=$((_bc_count+1))
  done
  [ "$_bc_count" = "$_bc_n" ] || return 1
  # 显式指定stdin，并核对每个文件的确认行；不能只看工具退出码。
  _bc_actual=$(cd "$LAYER_ODM" && sha256sum -c - 2>/dev/null <<EOF
$_bc_src
EOF
  ) || return 1
  [ "$_bc_actual" = "$_bc_ok" ] || return 1
  _bc_actual=$(cd "$LAYER_SRC" && sha256sum -c - 2>/dev/null <<EOF
$_bc_out
EOF
  ) || return 1
  [ "$_bc_actual" = "$_bc_ok" ] || return 1
  _bc_actual=$(cd "$LAYER_DST" && sha256sum -c - 2>/dev/null <<EOF
$_bc_out
EOF
  ) || return 1
  [ "$_bc_actual" = "$_bc_ok" ] || return 1
  return 0
}
# $1=是否要求启用(0/1) $2=载荷 base|nogpu|nochg|nogpu-nochg；结果写入 LAYER：active | off | skip:<原因>
layer_sync() {
  if [ "$1" != 1 ]; then
    layer_drop || { LAYER="error:revert"; return 0; }
    layer_out off; return 0
  fi
  _set=${2:-base}; LAYER_SRC=$(layer_set_dir "$_set"); LAYER_FRESH=""
  if [ ! -f "$LAYER_SRC/manifest.txt" ]; then
    layer_drop || { LAYER="error:revert"; return 0; }
    layer_out "skip:no_payload"; return 0
  fi
  if [ -d "$LAYER_PEER" ] && [ ! -e "$LAYER_PEER/disable" ] && [ ! -e "$LAYER_PEER/remove" ]; then
    layer_drop || { LAYER="error:revert"; return 0; }
    layer_out "skip:conflict_eclipse"; return 0
  fi
  layer_tmp_clean
  if [ "$LAYER" = active ] && [ "$LAYER_SET" = "$_set" ] && layer_batch_current; then
    # 保留所有权落盘失败处理和待重启补做，不能把校验通过当成恢复已确认。
    if ! layer_record; then
      layer_drop || { LAYER="error:revert"; return 0; }
      layer_out "skip:record_failed"; log "layer: cannot save ownership record $LAYER_MAN; not applying"
      return 0
    fi
    LAYER_RS_DTJ=0; layer_td_try
    LAYER=active; LAYER_SET=$_set; return 0
  fi
  _total=0; _bad=""; _pbad=""; _foreign=""
  while read -r _name _src _out; do
    [ -n "$_name" ] || continue
    _total=$((_total+1))
    [ "$(sha_of "$LAYER_ODM/$_name")" = "$_src" ] || _bad="$_bad $_name"
    [ "$(sha_of "$LAYER_SRC/$_name")" = "$_out" ] || _pbad="$_pbad $_name"
  done < "$LAYER_SRC/manifest.txt"
  if [ -n "$_bad" ] || [ -n "$_pbad" ]; then
    layer_drop || { LAYER="error:revert"; return 0; }
    if [ -n "$_bad" ]; then layer_out "skip:odm_mismatch"; else layer_out "skip:payload_corrupt"; fi
    log "layer: $LAYER${_bad:+ odm:$_bad}${_pbad:+ payload:$_pbad}"
    return 0
  fi
  for _f in "$LAYER_DST"/*; do
    [ -e "$_f" ] || continue
    _b=${_f##*/}
    layer_is_ours "$_b" "$(sha_of "$_f")" || _foreign="$_foreign $_b"
  done
  if [ -n "$_foreign" ]; then
    layer_drop || { LAYER="error:revert"; return 0; }
    layer_out "skip:foreign_config"; log "layer: $LAYER$_foreign"; return 0
  fi
  # 先记录所有权（含仍在目录中的旧载荷），确认写入后才放文件：中途退出、卸载都能按清单撤下
  if ! layer_record; then
    layer_drop || { LAYER="error:revert"; return 0; }
    [ "$LAYER" = skip:record_failed ] || log "layer: cannot save ownership record $LAYER_MAN; not applying"
    layer_out "skip:record_failed"; return 0
  fi
  if [ "$(layer_match "$LAYER_SRC/manifest.txt")" = "$_total" ]; then
    # 文件已就位：阈值由 tj_step 持有；先前没确认的服务重启在这里按退避补上，让它加载当前文件
    LAYER_RS_DTJ=0; layer_td_try
    LAYER=active; LAYER_SET=$_set; return 0
  fi
  mkdir -p "$LAYER_DST" 2>/dev/null
  # 每个文件先写到同目录隐藏临时名、核对哈希后再改名：复制中途失败不会在正式文件名留下半截文件
  # 放入或覆盖之前先记待重启并落盘：放到一半被结束，新实例看到文件已就位也会补重启
  _cfail=0; _mvold=0; layer_td_hold; _thold=$_hold
  while read -r _name _src _out; do
    [ -n "$_name" ] || continue
    _tmp="$LAYER_DST/.xtc.$_name.tmp"
    rm -f "$_tmp" 2>/dev/null
    if cp -f "$LAYER_SRC/$_name" "$_tmp" 2>/dev/null && [ "$(sha_of "$_tmp")" = "$_out" ]; then
      chmod 0771 "$_tmp" 2>/dev/null
      chown root:system "$_tmp" 2>/dev/null
      _new=0; [ -e "$LAYER_DST/$_name" ] || _new=1
      chattr -i "$LAYER_DST/$_name" 2>/dev/null
      if mv -f "$_tmp" "$LAYER_DST/$_name" 2>/dev/null; then
        if [ "$_new" = 1 ]; then LAYER_FRESH="$LAYER_FRESH $_name"; else _mvold=1; fi
      else
        _cfail=1
      fi
    else
      _cfail=1
    fi
    rm -f "$_tmp" 2>/dev/null
  done < "$LAYER_SRC/manifest.txt"
  restorecon -RF "$LAYER_DST" >/dev/null 2>&1
  # 下面两个撤回分支：只放了新文件（服务没加载过）就不需要重启，先撤回预记；覆盖过旧文件则保留
  if [ "$_cfail" = 1 ] || [ "$(layer_match "$LAYER_SRC/manifest.txt")" != "$_total" ]; then
    [ "$_mvold" = 1 ] || layer_td_unhold "$_thold"
    layer_revert || { LAYER="error:revert"; return 0; }
    layer_out "skip:copy_failed"; log "layer: copy failed, reverted"; return 0
  fi
  if ! layer_record; then   # 旧载荷已被覆盖：去掉不再存在的旧条目；写不进则撤回刚放的文件
    [ "$_mvold" = 1 ] || layer_td_unhold "$_thold"
    layer_revert || { LAYER="error:revert"; return 0; }
    layer_out "skip:record_failed"; log "layer: cannot update ownership record; reverted"; return 0
  fi
  LAYER_RS_DTJ=0; LAYER_FRESH=""
  # 新放的文件要服务重启才加载：未确认时记为待重启，按退避补做（状态 layer_reload=1）
  LAYER_RS_TD=1; LAYER_RS_WAIT=0; layer_td_try
  LAYER=active; LAYER_SET=$_set; log "layer: applied $_total files ($_set)"
  return 0
}
# 主循环每轮（2 秒）调用：期望变化、配置重载（LAYER_WANT 清空）或到期时同步。
# 到期间隔：正常 300 秒复核；撤不净、恢复未确认、服务待重载或记录写不进 30 秒（服务重启另按退避）
LAYER_WANT=""; LAYER_AGE=0
layer_tick() { # $1=是否要求启用 $2=载荷
  LAYER_AGE=$((LAYER_AGE+2))
  _lretry=300; case "$LAYER" in error:*|skip:record_failed) _lretry=30 ;; esac
  [ "$LAYER_RS_TD" = 1 ] && _lretry=30
  if [ "$1:$2" != "$LAYER_WANT" ] || [ "$LAYER_AGE" -ge "$_lretry" ]; then
    _prev="$LAYER/$LAYER_SET"
    layer_sync "$1" "$2"; LAYER_WANT="$1:$2"; LAYER_AGE=0
    layer_pend_save
    [ "$LAYER/$LAYER_SET" != "$_prev" ] && log "layer: $_prev -> $LAYER/$LAYER_SET"
  fi
  return 0
}

# ============ 芯片温度阈值（dynamic_tj） ============
# mi_thermald 收到 dynamic_tj 后下发到 CPU 两个 hw trip 与 GPU/NSP trip2（CPU 固件上限 105000，
# 超出返回 -34）。配置层删除了 DYNAMIC-TTJ 段，此后只有本模块写它；因此只在配置层生效时持有。
# 独立 Tj 保险：CPU/GPU/NSP 传感器最高值持续 >= TJ_GUARD 达 TJ_GUARD_HOLD 秒，写回出厂 95000，
# 让固件按 95°C 闭环；降到 TJ_GUARD_REARM 以下持续 TJ_GUARD_COOL 秒后恢复目标值。
TJ_FACTORY=95000
DTJF=$TM/dynamic_tj
TJ_ZONES=""; HWTRIP0=""; GTRIP=""; TRIPS=""
# 降频点校正：mi_thermald 把 dynamic_tj 下发到 17 个 trip 时，固件偶发以 SCMI 拒绝（-13）返回，
# 而 mi_thermald 只在目标变化或自身重启时下发，被拒的那个 trip 会一直停在旧值。
# 持有期间逐个读回，不一致持续 TRIP_FIX_GAP 秒后由本模块直写；直写失败按 6->60 秒退避。
TRIP_BAD=0; TRIP_BAD_T0=""; TRIP_FIX_GAP=6; TRIP_FIXES=0; TRIP_FIX_LOGT=0
TJ_STATE=off; TJ_HOT=0; TJ_COOL=0; TJ_WANT=""; TJ_NOW=0; DTJ_WARNED=""
TJ_HOT_T0=""; TJ_COOL_T0=""
uptime_v() { # 开机整秒数放进 UPS（读不到为 0）；内建 read 取首字段整数部分，同原 cut -d. -f1
  UPS=0; _up_s=""
  { IFS=' ' read -r _up_s _up_rest < /proc/uptime; } 2>/dev/null
  _up_s=${_up_s%%.*}
  case "$_up_s" in ''|*[!0-9]*) ;; *) UPS=$_up_s ;; esac
  return 0
}
discover_tj() {
  TJ_ZONES=""; HWTRIP0=""; GTRIP=""; TRIPS=""
  for z in /sys/class/thermal/thermal_zone*; do
    t=$(read_value "$z/type")
    case "$t" in
      cpu-0-*|cpu-1-*|cpullc-*|gpuss-*|nsphmx-*) TJ_ZONES="$TJ_ZONES $z/temp" ;;
    esac
    case "$t" in
      cpu-hw-trip-*) [ -e "$z/trip_point_0_temp" ] && TRIPS="$TRIPS $z/trip_point_0_temp" ;;
      gpuss-*|nsphmx-*) [ -e "$z/trip_point_2_temp" ] && TRIPS="$TRIPS $z/trip_point_2_temp" ;;
    esac
    case "$t" in
      cpu-hw-trip-0) HWTRIP0="$z/temp" ;;
      gpuss-0) GTRIP="$z/trip_point_2_temp" ;;
    esac
  done
}
tj_max_v() { # 芯片最高温(m°C)放进 TJM；没有任何有效读数时为空（故障），不能当作 0°C
  TJM=""
  for _p in $TJ_ZONES; do
    read -r _v 2>/dev/null < "$_p" || continue
    case "$_v" in ''|*[!0-9]*) continue ;; esac
    if [ -z "$TJM" ] || [ "$_v" -gt "$TJM" ]; then TJM=$_v; fi
  done
  return 0
}
tj_cpu_max_v() { # 只取 CPU 核心传感器(cpu-0-*/cpu-1-*)的最高值(m°C)放进 TJCM；无读数为空
  TJCM=""
  for _p in $TJ_ZONES; do
    case "$_p" in */thermal_zone*) ;; *) continue ;; esac
    _ty=""
    { IFS= read -r _ty < "${_p%/temp}/type"; } 2>/dev/null || [ -n "$_ty" ] || continue
    case "$_ty" in cpu-0-*|cpu-1-*) ;; *) continue ;; esac
    read -r _v 2>/dev/null < "$_p" || continue
    case "$_v" in ''|*[!0-9]*) continue ;; esac
    if [ -z "$TJCM" ] || [ "$_v" -gt "$TJCM" ]; then TJCM=$_v; fi
  done
  return 0
}
# 芯片温度曲线：命中档阈值记在 TJC_TH；温度回落到 TJC_TH-回差 以上时仍按 TJC_TH 这档
TJC_TH=0
tj_curve_eval() { # $1=CPU 芯片温度(m°C) -> CURVE_HIT/CURVE_V0/CURVE_V6（与 curve_lookup_rt 相同输出）
  _t=$1; CURVE_HIT=0; CURVE_V0=""; CURVE_V6=""
  [ -n "$TJ_CURVE" ] && [ -n "$_t" ] || { TJC_TH=0; return 1; }
  _hit_th=0; _hyst_th=0
  for e in $TJ_CURVE; do
    th=${e%%:*}; case "$th" in ''|*[!0-9]*) continue;; esac
    [ "$_t" -ge "$th" ] && _hit_th=$th
    [ $((_t + TJ_CURVE_HYST)) -ge "$th" ] && _hyst_th=$th
  done
  # 回差（与充电曲线同义）：目标档比当前档更松时，按 T+回差 再判一次，取两者中更紧的
  if [ "$_hit_th" -lt "$TJC_TH" ] && [ "$_hyst_th" -gt "$_hit_th" ]; then
    [ "$_hyst_th" -le "$TJC_TH" ] && _hit_th=$_hyst_th || _hit_th=$TJC_TH
  fi
  TJC_TH=$_hit_th
  [ "$_hit_th" -gt 0 ] || return 1
  curve_lookup_rt "$_hit_th" "$TJ_CURVE"
}
dyntj_write() { echo "$1" > "$DTJF" 2>/dev/null; rval "$DTJF"; [ "$RVAL" = "$1" ]; }
trip_check() { # $1 = 期望值；仅在 dynamic_tj 已等于期望值时调用
  _want=$1; _bad=""; _n=0
  for _p in $TRIPS; do
    read -r _v < "$_p" 2>/dev/null || continue
    [ "$_v" = "$_want" ] || { _bad="$_bad $_p"; _n=$((_n+1)); }
  done
  TRIP_BAD=$_n
  if [ "$_n" = 0 ]; then TRIP_BAD_T0=""; TRIP_FIX_GAP=6; return 0; fi
  uptime_v; _now=$UPS
  [ -n "$TRIP_BAD_T0" ] || { TRIP_BAD_T0=$_now; return 0; }
  [ $((_now - TRIP_BAD_T0)) -ge "$TRIP_FIX_GAP" ] || return 0
  _ok=0; _fail=0
  for _p in $_bad; do
    echo "$_want" > "$_p" 2>/dev/null
    rval "$_p"
    if [ "$RVAL" = "$_want" ]; then _ok=$((_ok+1)); else _fail=$((_fail+1)); fi
  done
  TRIP_FIXES=$((TRIP_FIXES + _ok)); TRIP_BAD=$_fail
  if [ $((_now - TRIP_FIX_LOGT)) -ge 60 ] || [ "$_fail" -gt 0 ]; then
    log "tj: trip mismatch $_n (want $_want): fixed $_ok failed $_fail"; TRIP_FIX_LOGT=$_now
  fi
  if [ "$_fail" -gt 0 ]; then
    TRIP_BAD_T0=$_now; TRIP_FIX_GAP=$((TRIP_FIX_GAP * 2)); [ "$TRIP_FIX_GAP" -le 60 ] || TRIP_FIX_GAP=60
  else
    TRIP_BAD_T0=""; TRIP_FIX_GAP=6
  fi
}
tj_step() {
  tj_max_v; TJ_NOW=$TJM
  if [ "$LAYER" != active ] || [ "$ENABLE" != 1 ] || [ "$TJ_LAYER" != 1 ]; then
    TJ_STATE=off; TJ_HOT=0; TJ_COOL=0; TJ_HOT_T0=""; TJ_COOL_T0=""; TJ_WANT=""; TRIP_BAD=0; TRIP_BAD_T0=""; return 0
  fi
  if [ "$state" = TRIPPED ] && [ "$TRIP_SRC" = batt ]; then
    TJ_STATE=fuse; TJ_HOT=0; TJ_COOL=0; TJ_HOT_T0=""; TJ_COOL_T0=""; TJ_WANT=$TJ_FACTORY
  elif [ -z "$TJ_NOW" ]; then
    # 芯片温度全部读不到：不计冷却也不计过热；保护中保持保护，否则标记故障。两者都回出厂阈值
    TJ_HOT=0; TJ_COOL=0; TJ_HOT_T0=""; TJ_COOL_T0=""
    if [ "$TJ_STATE" != guard ] && [ "$TJ_STATE" != fault ]; then
      TJ_STATE=fault; log "tj: no valid chip temperature; factory threshold until readings return"
    fi
    TJ_WANT=$TJ_FACTORY
  else
    [ "$TJ_STATE" = fault ] && { TJ_STATE=armed; log "tj: chip temperature readings back (tj=$TJ_NOW)"; }
    if [ "$TJ_STATE" = guard ]; then
      uptime_v; _now=$UPS
      if [ "$TJ_NOW" -le "$TJ_GUARD_REARM" ]; then
        [ -n "$TJ_COOL_T0" ] || TJ_COOL_T0=$_now
        TJ_COOL=$((_now - TJ_COOL_T0))
      else
        TJ_COOL_T0=""; TJ_COOL=0
      fi
      if [ -n "$TJ_COOL_T0" ] && [ "$TJ_COOL" -ge "$TJ_GUARD_COOL" ]; then
        TJ_STATE=armed; TJ_COOL=0; TJ_HOT=0; TJ_COOL_T0=""; TJ_HOT_T0=""
        log "tj: guard re-armed (tj=$TJ_NOW <= $TJ_GUARD_REARM for ${TJ_GUARD_COOL}s)"
      fi
    else
      uptime_v; _now=$UPS
      if [ "$TJ_NOW" -ge "$TJ_GUARD" ]; then
        [ -n "$TJ_HOT_T0" ] || TJ_HOT_T0=$_now
        TJ_HOT=$((_now - TJ_HOT_T0))
      else
        TJ_HOT_T0=""; TJ_HOT=0
      fi
      if [ -n "$TJ_HOT_T0" ] && [ "$TJ_HOT" -ge "$TJ_GUARD_HOLD" ]; then
        TJ_STATE=guard; TJ_COOL=0; TJ_COOL_T0=""; TJ_HOT_T0=""
        log "tj: guard trip (tj=$TJ_NOW >= $TJ_GUARD for ${TJ_HOT}s)"
      else
        TJ_STATE=armed
      fi
    fi
    if [ "$TJ_STATE" = guard ]; then TJ_WANT=$TJ_FACTORY; else TJ_WANT=$TJ_TARGET; fi
  fi
  rval "$DTJF"; _cur=$RVAL
  [ "$_cur" = "$TJ_WANT" ] && { DTJ_WARNED=""; trip_check "$TJ_WANT"; return 0; }
  TRIP_BAD_T0=""; TRIP_FIX_GAP=6
  if dyntj_write "$TJ_WANT"; then
    log "tj: dynamic_tj ${_cur:-?} -> $TJ_WANT ($TJ_STATE)"; DTJ_WARNED=""
  elif [ "$DTJ_WARNED" != "$TJ_WANT" ]; then
    log "tj: dynamic_tj write $TJ_WANT failed (now ${_cur:-?})"; DTJ_WARNED=$TJ_WANT
  fi
  return 0
}

# ============ 启动 ============
# 配置变更检测：加载前用 touch -r 把锁目录里的参考文件对齐到配置文件 mtime。
# 平时只用内建 -nt/-ot 比较两者（都为假即 mtime 未变），不为此启动 stat；有差异或参考文件
# 不可用（建不出、被删、配置文件缺失）时才用 stat 复核，是否重载仍按原来的 stat 秒值比较决定。
CONF_REF="$LOCK/conf.ref"
conf_dirty() { # 0 = 需要用 stat 复核
  [ -f "$CONF_REF" ] && [ -f "$CONF" ] || return 0
  [ "$CONF" -nt "$CONF_REF" ] || [ "$CONF" -ot "$CONF_REF" ]
}
conf_mark() { # 先对齐参考文件再取 mtime：之后的保存一定与参考文件不同，下一轮必被发现
  if [ -f "$CONF" ]; then
    touch -r "$CONF" "$CONF_REF" 2>/dev/null || rm -f "$CONF_REF" 2>/dev/null
  else
    rm -f "$CONF_REF" 2>/dev/null
  fi
  CONF_MT=$(stat -c %Y "$CONF" 2>/dev/null || echo 0)
}
# 先取 mtime 再读配置：等待节点（最长约 180 秒）期间的保存会在首轮被发现并重载
conf_mark
load_conf
# 已加载配置的哈希写进状态文件：WebUI 用它与文件当前哈希比较，区分「已保存」和「已生效」
CONF_SHA=$(sha_of "$CONF")
layer_pend_load
VERSION=$(sed -n 's/^version=//p' "$SELFDIR/module.prop" 2>/dev/null | head -1)
[ -n "$VERSION" ] || VERSION=unknown
log "start $VERSION: ENABLE=$ENABLE RT=$RUNTIME_ENABLE/$RUNTIME_TRIGGER CH=$CHARGE_ENABLE/$CHARGE_CLAMP"
log "  RT_CURVE=$RUNTIME_CURVE (withdraw>=$RUNTIME_WITHDRAW)"
log "  CH_CURVE=$CHARGE_CURVE"
log "  FUSE=$FUSE_TEMP/$TDIE_FUSE rearm=$REARM_ENABLE/$REARM_TEMP/${REARM_HOLD}s"
log "  BOOST_ENABLE=$BOOST_ENABLE"
log "  GPU_ENABLE=$GPU_ENABLE curve='${GPU_CURVE:-none}' withdraw>=$GPU_WITHDRAW"

i=0
while [ ! -e "$WTR" ] && [ $i -lt 90 ]; do sleep 2; i=$((i+1)); done
if [ ! -e "$WTR" ]; then
  log "FATAL: $WTR 不存在，退出"
  # 守护不运行就没有芯片过热保险与 GPU 曲线：先撤下本模块放进系统的温控文件、撤销上一实例可能残留的豁免
  nolimit_off
  layer_sync 0; layer_pend_save
  rm -rf "$LOCK" 2>/dev/null
  exit 1
fi

discover || log "WARN: 部分节点缺失，降级运行"
discover_tj
log "  TJ_LAYER=$TJ_LAYER GPU_STOCK_OFF=$GPU_STOCK_OFF target=$TJ_TARGET guard=$TJ_GUARD/${TJ_GUARD_HOLD}s rearm=$TJ_GUARD_REARM/${TJ_GUARD_COOL}s"

# 清理历史版本遗留文件（原地升级路径不经过管理器，需自行兜底）
CLEANED=$(sh "$SELFDIR/clean.sh" "$SELFDIR" 2>/dev/null)
[ -n "$CLEANED" ] && log "clean:$CLEANED"

cleanup() {
  # 冷却设备只在本模块持有时归零：已交还、未开启或从未接管时它们归原厂，不能把原厂限频清掉
  if [ "$RT_ACTIVE" = 1 ]; then
    [ -n "$CD_L0" ] && echo 0 > "$CD_L0/cur_state" 2>/dev/null
    [ -n "$CD_L1" ] && echo 0 > "$CD_L1/cur_state" 2>/dev/null
    RT_ACTIVE=0
  fi
  if [ "$GPU_ACTIVE" = 1 ]; then
    [ -n "$CD_GPU" ] && echo 0 > "$CD_GPU/cur_state" 2>/dev/null
    GPU_ACTIVE=0
  fi
  [ -e "$NLIMIT" ] && echo 0 > "$NLIMIT" 2>/dev/null
  charge_original
  # 退出时还原 boost，不留残留
  [ -e "$BOOSTF" ] && echo 1 > "$BOOSTF" 2>/dev/null
  # 配置层文件保留（原厂其余规则都在），但芯片阈值回到出厂值：守护不在就没有 Tj 保险
  case "$LAYER" in active|error:*) dyntj_write "$TJ_FACTORY" ;; esac
  # 撤下或接管途中（服务重启最长阻塞约 10 秒）被结束：把未确认的恢复落盘，新实例读回补做
  layer_pend_save
  return 0
}
trap 'cleanup; rm -rf "$LOCK" 2>/dev/null; echo "[run] exit: restore attempted" >> "$LOG" 2>/dev/null; exit 0' EXIT TERM INT HUP

state=IDLE
hold=0; miss=0
# RT_REL=1：上一实例可能被强杀而留下 cpu_nolimit_temp 放宽；首轮按"交还未确认"只撤豁免（不碰冷却设备），
# 运行曲线生效时由正常路径接管清零
RT_REL=1
RT_ACTIVE=0; RT_DESC="off"; CH_MODE=original; TRIP_REASON=""; TRIP_SRC=""; BOOST_ACTIVE=0; BOOST_WARN=""; VOTE_WARNED=0
GPU_ACTIVE=0; GPU_DESC="off"; GPU_LAST=""
BIND_AGE=0; NL_BIND=""

while :; do
  sleep 2

  if conf_dirty; then
    _cm=$CONF_MT; conf_mark
    if [ "$CONF_MT" != "$_cm" ]; then
      load_conf; CONF_SHA=$(sha_of "$CONF"); LAYER_WANT=""; log "config reloaded: RT=$RUNTIME_ENABLE CH=$CHARGE_ENABLE TJ=$TJ_LAYER/$TJ_TARGET"
    fi
  fi

  if [ "$LOG_DIRTY" = 1 ]; then
    LOG_DIRTY=0
    sz=$(wc -c < "$LOG" 2>/dev/null | tr -d ' ')
    [ -n "$sz" ] && [ "$sz" -gt 131072 ] && tail -n 400 "$LOG" > "$LOG.tmp" 2>/dev/null && mv "$LOG.tmp" "$LOG" 2>/dev/null
  fi

  if ! [ -f "$SELFDIR/module.prop" ]; then
    miss=$((miss+1))
    if [ $miss -ge 3 ]; then
      cleanup
      layer_sync 0
      log "module dir gone; restored; exit"; exit 0
    fi
  else
    miss=0
  fi

  rtemp "$BATTT"; T=$RTEMP
  rtemp "$TDIEF"; CP=$RTEMP
  calc_body

  # ---- ① 保险丝（最高优先级） ----
  # 两个来源分开处理，语义完全不同：
  #   batt -> 恢复充电；FUSE_CPU_KEEP=0 时另撤 CPU/GPU 曲线
  #   tdie -> 充电泵(CP)热了：**只撤充电**。tdie 由充电加热，与 CPU 温度无关；
  #            连带撤掉 CPU 曲线会把 CPU 从"模块曲线"打回更严的工厂表
  #            （实测 1.3~1.7GHz），既无助保护 CP，也让"充电时跑高负载"不可能。
  # 注意：本块在 TRIPPED 期间也要继续评估 —— 否则"先 tdie 触发、随后电池真热"
  # 这一路径会被漏掉，CPU 曲线将无人收回。
  if [ "$ENABLE" = 1 ]; then
    tripped=""; tsrc=""
    if [ -n "$T" ] && [ "$T" -ge "$FUSE_TEMP" ]; then tripped="batt ${T}>=${FUSE_TEMP}"; tsrc="batt"; fi
    if [ -z "$tripped" ] && [ -n "$CP" ] && [ "$CP" -ge "$TDIE_FUSE" ]; then tripped="tdie ${CP}>=${TDIE_FUSE}"; tsrc="tdie"; fi
    if [ "$tsrc" = "batt" ] && [ "$FUSE_CPU_KEEP" = 1 ]; then
      # 电池热但用户选择只交还充电：CPU/GPU 曲线保留（与 tdie 路径相同），避免被原厂表压到约 1GHz
      if [ "$TRIP_SRC" != "batt" ]; then
        charge_original
        state=TRIPPED; hold=0; TRIP_REASON="$tripped"; TRIP_SRC="batt"
        log "fuse trip: $tripped; charge only (cpu/gpu curve kept, FUSE_CPU_KEEP=1)"
      fi
    elif [ "$tsrc" = "batt" ]; then
      # 电池真热：整机退让（含由 tdie 升级为 batt 的情形）
      if [ "$TRIP_SRC" != "batt" ]; then
        # 只撤本模块持有的：CPU 曲线生效中才交还并清零冷却设备一次，交还未确认时只撤豁免；
        # 已交还、关闭或刚启动时冷却设备归原厂，最热的时候更不能把原厂限频清掉。GPU 同理
        if [ "$RT_ACTIVE" = 1 ] || [ "$RT_REL" = 1 ]; then rt_release fuse; else RT_DESC=fuse; fi
        if [ "$GPU_ACTIVE" = 1 ]; then
          [ -n "$CD_GPU" ] && echo 0 > "$CD_GPU/cur_state" 2>/dev/null
        fi
        GPU_ACTIVE=0
        [ "$GPU_DESC" != off ] && { GPU_DESC="off"; GPU_LAST=$GPU_DESC; }
        charge_original
        state=TRIPPED; hold=0; TRIP_REASON="$tripped"; TRIP_SRC="batt"
        log "fuse trip: $tripped; runtime curve off, charge restored"
      fi
    elif [ "$tsrc" = "tdie" ] && [ "$state" != "TRIPPED" ]; then
      # 充电泵热：只撤充电，CPU/GPU 曲线保留（由体感曲线自己管）
      charge_original
      state=TRIPPED; hold=0; TRIP_REASON="$tripped"; TRIP_SRC="tdie"
      log "fuse trip: $tripped; charge only (cpu/gpu curve kept)"
    fi
  fi

  # ---- ①b boost 开关（独立项，不并入曲线；与保险丝无关——关闭 boost 本身更保守）----
  if [ "$ENABLE" = 1 ] && [ "$BOOST_ENABLE" = 0 ]; then
    # 节点不存在或读不到时不动作；写不进时每轮重试但只记一次日志
    rclean "$BOOSTF"; _bv=$RVAL
    if [ -n "$_bv" ] && [ "$_bv" != 0 ]; then
      boost_apply
      [ "$BOOST_WARN" != disable ] && log "boost: disabled (Prime 上限降至 4396800)"
      BOOST_WARN=disable
    elif [ "$_bv" = 0 ]; then
      BOOST_WARN=""
    fi
    BOOST_ACTIVE=1
  elif [ "$BOOST_ACTIVE" = 1 ]; then
    boost_restore; BOOST_ACTIVE=0; log "boost: restored"
  elif [ "$ENABLE" = 1 ] && [ -e "$BOOSTF" ]; then
    # BOOST_ENABLE=1 的语义是「保持系统默认（boost 启用）」，但默认值可能被外部工具改掉
    # 且没有任何一方还原（实测：某性能工具只在 powersave 档写 boost=0，无档位恢复它），
    # 所以必须主动校核，不能只信任系统默认。读到空值时不动作（避免读失败导致误写）。
    rclean "$BOOSTF"; BVAL=$RVAL
    if [ -n "$BVAL" ] && [ "$BVAL" != 1 ]; then
      boost_restore
      [ "$BOOST_WARN" != "$BVAL" ] && {
        log "boost: corrected $BVAL -> 1 (外部改动且无人还原)"
        BOOST_WARN=$BVAL
      }
    else
      BOOST_WARN=""
    fi
  fi

  # ---- ①c 配置层与芯片温度阈值 ----
  # 文件校验较重：只在期望变化、配置重载或每 300 秒复核；阈值与保险每轮评估。
  _lw=0; [ "$ENABLE" = 1 ] && [ "$TJ_LAYER" = 1 ] && _lw=1
  if [ -e "$SELFDIR/disable" ] || [ -e "$SELFDIR/remove" ]; then _lw=0; fi
  # 保险丝期间换回保留原厂段的载荷：电池保险丝整机退让（FUSE_CPU_KEEP=0）时模块撤销 GPU 曲线，不能让 GPU 无人限制；
  # 任一保险丝触发时充电已交还系统，原厂按机身温度压充电的段也要在场
  _lg=0; _lc=0
  if [ "$GPU_STOCK_OFF" = 1 ] && ! { [ "$state" = TRIPPED ] && [ "$TRIP_SRC" = batt ] && [ "$FUSE_CPU_KEEP" != 1 ]; }; then _lg=1; fi
  if [ "$CHG_STOCK_OFF" = 1 ] && [ "$state" != TRIPPED ]; then _lc=1; fi
  case "$_lg$_lc" in 00) _ls=base ;; 10) _ls=nogpu ;; 01) _ls=nochg ;; *) _ls=nogpu-nochg ;; esac
  layer_tick "$_lw" "$_ls"
  tj_step

  # ---- ② 运行侧曲线 ----
  # CPU 曲线只在功能关闭或电池保险丝且 FUSE_CPU_KEEP=0 时放手；tdie 过热不影响 CPU 曲线
  # （否则 CPU 被打回工厂表，实测 1.3–1.7GHz）。
  RT_ALLOW=1
  [ "$ENABLE" = 1 ] || RT_ALLOW=0
  if [ "$state" = TRIPPED ] && [ "$TRIP_SRC" = "batt" ] && [ "$FUSE_CPU_KEEP" != 1 ]; then RT_ALLOW=0; fi
  RT_RESULT=""
  if [ "$ENABLE" = 1 ] && [ "$RUNTIME_ENABLE" = 1 ] && [ "$RT_ALLOW" = 1 ]; then
    # 过热交还原厂优先：cpu_nolimit_temp 是全局节点，交还必然同时影响两簇
    if [ "$RUNTIME_WITHDRAW" -gt 0 ] && [ "$BODY" -ge "$RUNTIME_WITHDRAW" ]; then
      if [ "$RT_ACTIVE" = 1 ] || [ "$RT_REL" = 1 ]; then
        rt_release withdrawn && log "runtime: withdrawn (body=$BODY >= $RUNTIME_WITHDRAW)"
      elif [ "$RT_DESC" = error ]; then
        RT_DESC=withdrawn
      fi
    else
    # 芯片温度曲线（实验项）：与机身曲线各自算出档位，每簇取较严（state 更大）的那个
    tj_cpu_max_v; TJ_CPU=$TJCM; tst=0; tst6=0; TJC_DESC=""
    if tj_curve_eval "$TJ_CPU"; then
      if [ "$CURVE_V0" = 0 ]; then tst=0; else sof_v "$CURVE_V0" "$CDEV_F0"; tst=$SOF; fi
      if [ -z "$CURVE_V6" ]; then tst6=$tst
      elif [ "$CURVE_V6" = 0 ]; then tst6=0
      else sof_v "$CURVE_V6" "$CDEV_F6"; tst6=$SOF; fi
      TJC_DESC=" tj:${CURVE_V0}/${CURVE_V6:-follow}@$TJC_TH"
    fi
    if curve_lookup_rt "$BODY" "$RUNTIME_CURVE"; then
      if [ "$CURVE_V0" = 0 ]; then st=0; else sof_v "$CURVE_V0" "$CDEV_F0"; st=$SOF; fi
      if [ -z "$CURVE_V6" ]; then st6=$st
      elif [ "$CURVE_V6" = 0 ]; then st6=0
      else sof_v "$CURVE_V6" "$CDEV_F6"; st6=$SOF; fi
      [ "$tst" -gt "$st" ] && st=$tst
      [ "$tst6" -gt "$st6" ] && st6=$tst6
      # 先写上限并读回确认，再放宽原厂表；任一簇失败则撤豁免，下一轮重试
      if set_cpu_state "$st" "$st6"; then
        nolimit_on
        RT_ACTIVE=1; RT_REL=0; RT_DESC="p0:${CURVE_V0} p6:${CURVE_V6:-follow}$TJC_DESC"
        if [ "$RT_DESC" != "$RT_LAST" ]; then
          log "runtime: cap p0=${CURVE_V0}(s$st) p6=${CURVE_V6:-follow}(s$st6) body=$BODY${TJC_DESC:+ tjcpu=$TJ_CPU$TJC_DESC}"
        fi
      else
        rt_release error
        [ "$RT_DESC" = error ] && [ "$RT_DESC" != "$RT_LAST" ] && log "runtime: cap write s$st/s$st6 not confirmed (l0=${CD_L0:-MISSING} l1=${CD_L1:-MISSING}); stock limits kept"
      fi
    else
      # 机身未过热：只按芯片曲线（无命中即 0/0 不设 cap）；同样要求两簇确认
      if set_cpu_state "$tst" "$tst6"; then
        nolimit_on
        RT_ACTIVE=1; RT_REL=0
        if [ -n "$TJC_DESC" ]; then RT_DESC="nolimit$TJC_DESC"; else RT_DESC="nolimit"; fi
        if [ "$RT_DESC" != "$RT_LAST" ]; then log "runtime: nolimit no-cap (body=$BODY)${TJC_DESC:+ tjcpu=$TJ_CPU$TJC_DESC s$tst/s$tst6}"; fi
      else
        rt_release error
        [ "$RT_DESC" = error ] && [ "$RT_DESC" != "$RT_LAST" ] && log "runtime: cap reset not confirmed (l0=${CD_L0:-MISSING} l1=${CD_L1:-MISSING}); stock limits kept"
      fi
    fi
    fi
    RT_LAST=$RT_DESC
  elif [ "$RT_ACTIVE" = 1 ] || [ "$RT_REL" = 1 ]; then
    _rd=off; [ "$state" = TRIPPED ] && [ "$TRIP_SRC" = batt ] && [ "$FUSE_CPU_KEEP" != 1 ] && _rd=fuse
    rt_release "$_rd" && log "runtime: disabled ($_rd)"
    RT_LAST=$RT_DESC
  elif [ "$RT_DESC" = error ]; then
    RT_DESC=off; RT_LAST=$RT_DESC
  fi

  # ---- ②b GPU 上限曲线（独立项，默认关闭；与 CPU 曲线互不影响）----
  # GPU 上限 = 冷却设备 type=gpu（内核 qti_devfreq_cdev）与 type=kgsl（专有）取较严者，
  # state 就是频率档位序号（0=满频）。原厂会按体感与场景反复改写，所以每轮都要重写。
  if [ "$ENABLE" = 1 ] && [ "$GPU_ENABLE" = 1 ] && [ "$RT_ALLOW" = 1 ] && [ -n "$CD_GPU" ]; then
    if [ "$GPU_WITHDRAW" -gt 0 ] && [ "$BODY" -ge "$GPU_WITHDRAW" ]; then
      [ "$GPU_DESC" != "withdrawn" ] && {
        # 只在本模块持有时归零一次；之后 GPU 冷却设备归原厂
        [ "$GPU_ACTIVE" = 1 ] && echo 0 > "$CD_GPU/cur_state" 2>/dev/null
        GPU_DESC="withdrawn"; log "gpu: withdrawn (body=$BODY >= $GPU_WITHDRAW)"
      }
      GPU_ACTIVE=0
    elif curve_lookup "$BODY" "$GPU_CURVE"; then
      if [ "$CURVE_VAL" = 0 ]; then gs=0; else sof_v "$CURVE_VAL" "$CDEV_G0"; gs=$SOF; fi
      echo "$gs" > "$CD_GPU/cur_state" 2>/dev/null
      GPU_ACTIVE=1; GPU_DESC="cap ${CURVE_VAL}(s$gs)"
    else
      echo 0 > "$CD_GPU/cur_state" 2>/dev/null
      GPU_ACTIVE=1; GPU_DESC="nolimit"
    fi
    if [ "$GPU_DESC" != "$GPU_LAST" ]; then
      log "gpu: $GPU_DESC body=$BODY"
      GPU_LAST=$GPU_DESC
    fi
  elif [ "$GPU_ACTIVE" = 1 ]; then
    echo 0 > "$CD_GPU/cur_state" 2>/dev/null
    GPU_ACTIVE=0; GPU_DESC="off"; GPU_LAST=$GPU_DESC
    log "gpu: disabled"
  fi

  # ---- ③ 充电侧曲线 ----
  # 台账可能晚挂载或失效；未就绪不允许保持强制限流/放行状态。
  if [ -z "$VOTE" ] || [ ! -r "$VOTE/status" ] || [ ! -e "$VOTE/force_active" ]; then
    VOTE=$(find_vote)
  fi
  CH_NEXT=original; CH_KEEP=0
  if [ "$ENABLE" = 1 ] && [ "$CHARGE_ENABLE" = 1 ] && [ "$state" = ARMED ] && [ -n "$T" ]; then
    # 回差：目标档比当前档更松（温度回落）时，按 T+CHARGE_HYST 再判一次，取两者中更紧的
    curve_band "$T" "$CHARGE_CURVE"; _b=$BAND
    if [ "$CHARGE_CURVE" = "${CH_BAND_CURVE:-}" ] && [ -n "${CH_BAND:-}" ] && [ "$_b" -lt "$CH_BAND" ]; then
      curve_band $((T + CHARGE_HYST)) "$CHARGE_CURVE"
      [ "$BAND" -lt "$CH_BAND" ] || BAND=$CH_BAND
      [ "$BAND" -gt "$_b" ] && _b=$BAND
    fi
    CH_BAND=$_b; CH_BAND_CURVE=$CHARGE_CURVE
    if [ "$_b" -gt 0 ]; then
      band_value "$_b" "$CHARGE_CURVE"
      cval=$CURVE_VAL
      # 零值档是曲线本身要求交还原厂：保留档位记录，降温时照样按回差放宽
      [ "$cval" = 0 ] && CH_KEEP=1
      if [ "$cval" != 0 ]; then
        lim=$cval
        if [ "$CHARGE_CLAMP" = 1 ]; then
          adapter_vote_v; av=$ADPV
          if [ -n "$av" ] && [ "$lim" -gt "$av" ]; then lim=$av; fi
        fi
        if [ "$lim" = 0 ]; then
          # 充电器明确要求 0：不强制（force_val=0 语义未标定），交给系统；档位记录保留以便按回差恢复
          CH_KEEP=1
          [ "$CH_MODE" != original ] && log "charge: adapter vote 0; handing back to stock"
        elif charge_limit "$lim"; then
          CH_NEXT="limit:$lim"
        else
          log "charge: limit failed; restoring original"
        fi
      fi
    elif [ -n "$VOTE" ] && [ -r "$VOTE/status" ]; then
      if charge_bypass; then CH_NEXT=bypass; fi
    fi
  fi
  if [ "$CH_NEXT" = original ]; then
    [ "$CH_KEEP" = 1 ] || CH_BAND=""
    if ! charge_original; then CH_NEXT=error; log "charge: restore failed"; fi
  fi
  if [ "$CH_MODE" != "$CH_NEXT" ]; then log "charge: $CH_NEXT (batt=$T)"; fi
  CH_MODE=$CH_NEXT

  # ---- ④ 状态文件（供 WebUI 读取） ----
  # 每轮只调用一次 date；节点读数用 rval 内建读取，机身七个传感器复用本轮 calc_body 的原始读数。
  # 绑定挂载计数只用于显示，每 15 轮（约 30 秒）重查一次 /proc/mounts。
  S_NOW=$(date '+%Y-%m-%d %H:%M:%S %s')
  BIND_AGE=$((BIND_AGE+1))
  if [ -z "$NL_BIND" ] || [ "$BIND_AGE" -ge 15 ]; then
    NL_BIND=$(grep -c 'thermal_message/cpu_nolimit_temp' /proc/mounts 2>/dev/null); BIND_AGE=0
  fi
  vote_effective
  if [ -n "$TJ_NOW" ]; then S_TJS=ok; else S_TJS=fault; fi
  {
    echo "ts=${S_NOW% *}"
    echo "ts_epoch=${S_NOW##* }"
    echo "mode=$state"
    echo "body=$BODY"
    echo "dirs=F:$DIR_F B:$DIR_B L:$DIR_L R:$DIR_R T:$DIR_T"
    echo "sensors=pa1:$S_PA1 ct:$S_CT pa2:$S_PA2 qt:$S_QT wt:$S_WT bt:$S_BT cu:$S_CU"
    # 注意：每行只放一个 key=value —— WebUI 侧按行解析，同一行多个键值只会读到第一个
    echo "rt_enable=$RUNTIME_ENABLE"
    echo "rt_active=$RT_ACTIVE"
    echo "rt_desc=${RT_DESC:-off}"
    echo "trip_src=${TRIP_SRC:-}"
    rval "$NLIMIT"; echo "nolimit=$RVAL"
    rval "$CD_L0/cur_state"; echo "cdev0=$RVAL"
    rval "$CD_L1/cur_state"; echo "cdev1=$RVAL"
    echo "gpu_enable=$GPU_ENABLE"
    echo "gpu_active=$GPU_ACTIVE"
    echo "gpu_desc=${GPU_DESC:-off}"
    rval "$CD_GPU/cur_state"; echo "gpu_cdev=$RVAL"
    rval /sys/class/kgsl/kgsl-3d0/max_gpuclk; echo "gpu_max=$RVAL"
    rval /sys/devices/system/cpu/cpufreq/policy0/scaling_max_freq; echo "p0_max=$RVAL"
    rval /sys/devices/system/cpu/cpufreq/policy0/scaling_min_freq; echo "p0_min=$RVAL"
    rval /sys/devices/system/cpu/cpufreq/policy6/scaling_max_freq; echo "p6_max=$RVAL"
    rval /sys/devices/system/cpu/cpufreq/policy6/scaling_min_freq; echo "p6_min=$RVAL"
    echo "ch_enable=$CHARGE_ENABLE"
    echo "ch_mode=$CH_MODE"
    echo "ch_band=${CH_BAND:-}"
    echo "batt=$T"
    echo "tdie=$CP"
    rval /sys/class/power_supply/usb/online; echo "usb=$RVAL"
    echo "ch_effective=$S_EFF"
    # 充电测量：WebUI 并排显示模块动作、系统动作与测量值，不由页面推断因果
    rval /sys/class/power_supply/usb/voltage_now; echo "usb_uv=$RVAL"
    rval /sys/class/power_supply/usb/current_now; echo "usb_ua=$RVAL"
    rval /sys/class/power_supply/battery/current_now; echo "bat_ua=$RVAL"
    rval "$CP_VBUS"; echo "cp_vbus=$RVAL"
    rval "$CP_IBUS"; echo "cp_ibus=$RVAL"
    rval "$WTR"; echo "wtr=$RVAL"
    rval "$WCTRL"; echo "wctrl=$RVAL"
    echo "conf_sha=$CONF_SHA"
    echo "boost_enable=$BOOST_ENABLE"
    rval "$BOOSTF"; echo "boost=$RVAL"
    rval "$SCONF"; echo "sconfig=$RVAL"
    echo "trip=$TRIP_REASON"
    echo "layer=$LAYER"
    echo "layer_set=$LAYER_SET"
    echo "layer_reload=$LAYER_RS_TD"
    echo "gpu_stock_off=$GPU_STOCK_OFF"
    echo "chg_stock_off=$CHG_STOCK_OFF"
    echo "fuse_cpu_keep=$FUSE_CPU_KEEP"
    echo "tj_cpu=${TJ_CPU:-}"
    echo "tjc_th=${TJC_TH:-0}"
    echo "tj_layer=$TJ_LAYER"
    echo "tj_target=$TJ_TARGET"
    echo "tj_state=$TJ_STATE"
    echo "tj_sensor=$S_TJS"
    echo "tj_max=$TJ_NOW"
    echo "tj_guard=$TJ_GUARD"
    rval "$DTJF"; echo "dyntj=$RVAL"
    rval "$HWTRIP0"; echo "hwtrip=$RVAL"
    rval "$GTRIP"; echo "gpu_trip=$RVAL"
    echo "nolimit_bind=$NL_BIND"
    echo "trip_bad=$TRIP_BAD"
    echo "trip_fixes=$TRIP_FIXES"
  } > "$STATEF.tmp" 2>/dev/null && mv "$STATEF.tmp" "$STATEF" 2>/dev/null

  # ---- ⑤ 状态机 ----
  if [ "$state" = IDLE ]; then
    if [ "$ENABLE" = 1 ]; then
      state=ARMED; TRIP_REASON=""
      log "armed"
    fi
  elif [ "$state" = ARMED ]; then
    if [ "$ENABLE" != 1 ]; then
      [ "$RT_ACTIVE" = 1 ] && rt_release off
      state=IDLE
      [ "$BOOST_ACTIVE" = 1 ] && { boost_restore; BOOST_ACTIVE=0; }
      log "disabled"
      # 充电动作统一由上方曲线分支每轮校核；不得绕过模式重写 WTR。
    fi
  elif [ "$state" = TRIPPED ]; then
    # 只等【触发它】的那个条件回落：
    #   batt 触发 -> 等电池凉（REARM_TEMP）
    #   tdie 触发 -> 等充电泵凉（TDIE_REARM）
    # tdie 触发不看电池：充电时电池常驻 44~46°C，等电池回落会让 tdie 回落后仍无法 re-arm。
    cool_ok=0
    if [ "$REARM_ENABLE" = 1 ]; then
      # 同时要求低于对应上限：上限设得不高于恢复温度时，不能"恢复→立即再触发"反复跳闸
      if [ "$TRIP_SRC" = "tdie" ]; then
        if [ -n "$CP" ] && [ "$CP" -le "$TDIE_REARM" ] && [ "$CP" -lt "$TDIE_FUSE" ]; then cool_ok=1; fi
      else
        if [ -n "$T" ] && [ "$T" -le "$REARM_TEMP" ] && [ "$T" -lt "$FUSE_TEMP" ]; then
          if [ -n "$CP" ]; then [ "$CP" -le "$TDIE_REARM" ] && [ "$CP" -lt "$TDIE_FUSE" ] && cool_ok=1; else cool_ok=1; fi
        fi
      fi
    fi
    if [ "$cool_ok" = 1 ]; then
      hold=$((hold+2))
      if [ $hold -ge "$REARM_HOLD" ]; then
        state=ARMED; hold=0; TRIP_REASON="re-armed"
        log "re-arm: src=${TRIP_SRC:-batt} batt=$T tdie=$CP held ${REARM_HOLD}s"
        TRIP_SRC=""
      fi
    else
      hold=0
    fi
  fi
done
