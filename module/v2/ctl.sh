#!/system/bin/sh
# xiaomi17_charge_thermal — 运行时调参 / 状态查询
# 供 KernelSU WebUI、终端、action.sh 调用。改配置后由守护在 2 秒内自动热重载。
DATA=${XTC_DATA:-/data/adb/xiaomi_charge_thermal}
CONF="$DATA/config.conf"
STATE="$DATA/state.txt"
LOG="$DATA/engine.log"
PIDF="$DATA/engine.pid"
LOCKD="$DATA/daemon.lock"   # 与 run.sh 的单实例锁同一路径，锁内 pid 文件记持有者
MODDIR=${XTC_MODDIR:-/data/adb/modules/xiaomi17_charge_thermal}
# 守护被强杀时 trap 不执行：restart 用这些节点撤掉可能残留的放宽（与 run.sh cleanup 相同的节点）
# XTC_SYSROOT 仅供离线测试把这些节点指向临时目录
SR=${XTC_SYSROOT:-}
SYS_NL=$SR/sys/class/thermal/thermal_message/cpu_nolimit_temp
SYS_DTJ=$SR/sys/class/thermal/thermal_message/dynamic_tj
SYS_WTR=$SR/sys/class/xm_power/charger/charger_thermal/wired_thermal_remove
SYS_BOOST=$SR/sys/devices/system/cpu/cpufreq/boost
VOTE_GLOB="$SR/dev/*/*/business-votable/curr_max"

usage() {
  echo "用法: sh ctl.sh <命令>"
  echo "  status                  打印实时状态"
  echo "  snapshot                一次打印守护存活、版本、状态、生效配置、配置哈希与频率表（WebUI 用）"
  echo "  apply KEY=VALUE ...     校验后一次写入多项配置；任一项非法则整批不写（WebUI 用）"
  echo "  defaults                打印内置默认值（与守护 load_conf 同源）"
  echo "  list                    打印当前配置"
  echo "  get <KEY>               读取单项配置"
  echo "  set <KEY> <VALUE>       写入单项配置"
  echo "  rt-on | rt-off          开关运行温控曲线"
  echo "  ch-on | ch-off          开关充电温控曲线"
  echo "  rt-curve \"T:F ...\"      设置运行曲线"
  echo "  ch-curve \"T:I ...\"      设置充电曲线"
  echo "  fuse <BATT> [TDIE]      设置保险丝(0.1°C)"
  echo "  enable <0|1>            总开关"
  echo "  freqs                   列出运行曲线可选频率档位(Hz)"
  echo "  freqs6                 列出 Prime 核可选频率档位(Hz)"
  echo "  boost-on | boost-off   开关系统 boost（独立省电项）"
  echo "  boostfreqs              列出 boost 专用频率(Hz)"
  echo "  gpu-on | gpu-off        开关 GPU 上限曲线（默认关闭）"
  echo "  gpu-curve \"T:F ...\"      设置 GPU 曲线（温度:频率Hz，0.1°C）"
  echo "  gpfreqs                 列出 GPU 可选频率档位(Hz)"
  echo "  tj-on | tj-off          开关配置层与芯片温度阈值（off = 交还原厂）"
  echo "  gpu-stock-off | gpu-stock-on  移除 / 保留原厂 GPU 限频段（需配置层启用）"
  echo "  tj-target <m°C>         芯片温度阈值，80000..105000"
  echo "  tj-guard <m°C>          独立 Tj 保险阈值（须高于目标，<=115000）"
  echo "  clean                   清理历史版本遗留文件"
  echo "  log [N]                 查看日志尾部"
  echo "  alive                   守护存活检查"
  echo "  version                 打印模块版本（来自 module.prop）"
  echo "  restart                 重启守护"
}

_ws=$(printf ' \t\r')
line_key() { # 键名按守护同样去首尾空白（如 "FUSE_TEMP =500"），结果放在 _lk；不是 键=值 的行为空
  _lk=""
  case "$line" in *=*) _lk=${line%%=*}; _lk=${_lk#"${_lk%%[!$_ws]*}"}; _lk=${_lk%"${_lk##*[!$_ws]}"} ;; esac
}

# 配置行一律用 printf '%s\n' 原样写回：dash、mksh 的 echo 会解释 \n、\c 等转义，
# 会把值拆成新的配置行或吞掉注释后面的内容
set_kv() { # 写入并读回确认；任何一步失败返回 1，配置保持原样
  k=$1; v=$2
  [ -f "$CONF" ] || return 1
  tmp="$CONF.tmp.$$"
  found=0
  true 2>/dev/null > "$tmp" || return 1   # 不用特殊内建 ':'：其重定向失败会让 dash 直接退出
  { while IFS= read -r line || [ -n "$line" ]; do   # 最后一行没有换行也要保留
      # 同名键全部写同一值，避免写一处、守护读另一处
      line_key
      if [ "$_lk" = "$k" ]; then printf '%s\n' "$k=$v"; found=1; else printf '%s\n' "$line"; fi
    done < "$CONF"
    if [ "$found" = 0 ]; then printf '%s\n' "$k=$v"; fi
  } >> "$tmp" 2>/dev/null || { rm -f "$tmp"; return 1; }
  mv -f "$tmp" "$CONF" 2>/dev/null || { rm -f "$tmp"; return 1; }
  grep -qxF -- "$k=$v" "$CONF"
}

# 守护被 kill -9 后没有执行退出清理：撤掉它可能留下的放宽。冷却设备不碰（归属不明，
# 新守护首轮按"交还未确认"处理豁免、按曲线重新写上限）；芯片阈值按状态文件判断是否由本模块持有过
restore_stock() {
  [ -e "$SYS_NL" ] && echo 0 > "$SYS_NL" 2>/dev/null
  for v in $VOTE_GLOB; do
    [ -e "$v/force_active" ] && echo 0 > "$v/force_active" 2>/dev/null
  done
  [ -e "$SYS_WTR" ] && echo 0 > "$SYS_WTR" 2>/dev/null
  [ -e "$SYS_BOOST" ] && echo 1 > "$SYS_BOOST" 2>/dev/null
  case "$(sed -n 's/^layer=//p' "$STATE" 2>/dev/null | head -1)" in
    active|error:*) echo 95000 > "$SYS_DTJ" 2>/dev/null ;;
  esac
  return 0
}

# 列出所有存活的守护 PID（可能有历史残留，因此返回全部而非单个）
# 命令行含 "$MODDIR/run.sh" 的进程。手机上约 1000 个进程，逐个 cat|tr 一次扫描要 3–7 秒；
# 改为一次 grep -l。模式里的点按 BRE 转义：grep 自己的命令行里是 "run\.sh"，不会匹配到自身
daemon_pids() {
  _pat=$(printf '%s' "$MODDIR/run.sh" | sed 's/[][\.*^$]/\\&/g')
  grep -l -- "$_pat" /proc/[0-9]*/cmdline 2>/dev/null | sed -n 's#^/proc/\([0-9]*\)/cmdline$#\1#p'
}

# 找一个守护 PID：PIDF 优先，过时则回退扫描（覆盖 PIDF 未及时写入或 PID 变更）
find_daemon() {
  pid=$(cat "$PIDF" 2>/dev/null)
  if [ -n "$pid" ] && [ -d "/proc/$pid" ]; then
    case "$(cat "/proc/$pid/cmdline" 2>/dev/null | tr '\0' ' ')" in
      *"$MODDIR/run.sh"*) echo "$pid"; return 0 ;;
    esac
  fi
  p=$(daemon_pids | head -1)
  [ -n "$p" ] && { echo "$p"; return 0; }
  return 1
}

# ---- 配置合同：键清单、默认值与校验，供 apply / defaults / snapshot ----
# 默认值与 run.sh load_conf 逐键一致（scripts/test_webui_units.js 与 test_safety.py 核对）
CONF_KEYS="ENABLE RUNTIME_ENABLE RUNTIME_TRIGGER RUNTIME_CURVE RUNTIME_WITHDRAW BOOST_ENABLE GPU_ENABLE GPU_CURVE GPU_WITHDRAW CHARGE_ENABLE CHARGE_CLAMP CHARGE_CURVE CHARGE_HYST FUSE_TEMP TDIE_FUSE TDIE_REARM REARM_ENABLE REARM_TEMP REARM_HOLD REASSERT TJ_LAYER GPU_STOCK_OFF TJ_TARGET TJ_GUARD TJ_GUARD_HOLD TJ_GUARD_REARM TJ_GUARD_COOL CHG_STOCK_OFF FUSE_CPU_KEEP TJ_CURVE TJ_CURVE_HYST"
conf_default() { # $1=KEY -> 打印内置默认
  case "$1" in
    ENABLE|RUNTIME_ENABLE|BOOST_ENABLE|CHARGE_ENABLE|CHARGE_CLAMP|REARM_ENABLE|REASSERT|TJ_LAYER|GPU_STOCK_OFF|CHG_STOCK_OFF|FUSE_CPU_KEEP) echo 1 ;;
    GPU_ENABLE|GPU_WITHDRAW) echo 0 ;;
    GPU_CURVE|TJ_CURVE) echo "" ;;
    TJ_CURVE_HYST) echo 3000 ;;
    RUNTIME_TRIGGER) echo 51000 ;;
    RUNTIME_CURVE) echo "420:3187200/4262400 460:2745600/3859200 500:2227200/3129600 540:1900800/2880000" ;;
    RUNTIME_WITHDRAW) echo 570 ;;
    CHARGE_CURVE) echo "400:8000 450:5000 480:0" ;;
    CHARGE_HYST) echo 10 ;;
    FUSE_TEMP) echo 480 ;;
    TDIE_FUSE) echo 850 ;;
    TDIE_REARM) echo 750 ;;
    REARM_TEMP) echo 430 ;;
    REARM_HOLD) echo 120 ;;
    TJ_TARGET) echo 105000 ;;
    TJ_GUARD) echo 107000 ;;
    TJ_GUARD_HOLD) echo 4 ;;
    TJ_GUARD_REARM) echo 95000 ;;
    TJ_GUARD_COOL) echo 60 ;;
    *) return 1 ;;
  esac
}
# 读生效值：与 get 同一规则（# 行跳过、键名去空白、值剥行尾注释、空值不覆盖、同名取最后一个非空值）
conf_get() {
  _r=""
  if [ -f "$CONF" ]; then
    while IFS= read -r line || [ -n "$line" ]; do
      case "$line" in '#'*) continue ;; esac
      line_key; [ "$_lk" = "$1" ] || continue
      _v=${line#*=}; _v=${_v%%#*}
      _v=${_v#"${_v%%[!$_ws]*}"}; _v=${_v%"${_v##*[!$_ws]}"}
      [ -n "$_v" ] && _r=$_v
    done < "$CONF"
  fi
  printf '%s' "$_r"
}
# 单项校验：$1=KEY $2=VALUE；非法时打印原因并返回 1。规则与各单项命令一致
conf_check() {
  _cr=$(printf '\r'); _lf='
'
  case "$1" in *[!A-Z0-9_]*|'') echo "键名只能是大写字母、数字和下划线"; return 1 ;; esac
  case " $CONF_KEYS " in *" $1 "*) ;; *) echo "未知配置项 $1"; return 1 ;; esac
  case "$2" in *'"'*|*'$'*|*'`'*|*'\'*|*"$_lf"*|*"$_cr"*) echo "$1 含非法字符（引号、\$、反引号、反斜杠或换行）"; return 1 ;; esac
  case "$1" in
    ENABLE|RUNTIME_ENABLE|BOOST_ENABLE|CHARGE_ENABLE|CHARGE_CLAMP|REARM_ENABLE|REASSERT|TJ_LAYER|GPU_STOCK_OFF|GPU_ENABLE|CHG_STOCK_OFF|FUSE_CPU_KEEP)
      case "$2" in 0|1) ;; *) echo "$1 只能是 0 或 1"; return 1 ;; esac ;;
    RUNTIME_CURVE)
      case "$2" in ''|*[!0-9:/\ ]*) echo "曲线格式非法（应为 数字:数字 或 数字:数字/数字，空格分隔）"; return 1 ;; esac ;;
    TJ_CURVE)
      case "$2" in *[!0-9:/\ ]*) echo "曲线格式非法（应为 数字:数字 或 数字:数字/数字，空格分隔）"; return 1 ;; esac ;;
    CHARGE_CURVE|GPU_CURVE)
      case "$2" in *[!0-9:\ ]*) echo "曲线格式非法（应为 数字:数字，空格分隔）"; return 1 ;; esac
      [ "$1" = CHARGE_CURVE ] && [ -z "$2" ] && { echo "充电曲线至少需要一档"; return 1; } ;;
    TJ_TARGET)
      case "$2" in ''|*[!0-9]*) echo "数值非法（m°C 整数）"; return 1 ;; esac
      { [ "$2" -ge 80000 ] && [ "$2" -le 105000 ]; } || { echo "范围 80000..105000"; return 1; } ;;
    TJ_GUARD)
      case "$2" in ''|*[!0-9]*) echo "数值非法（m°C 整数）"; return 1 ;; esac
      { [ "$2" -gt 80000 ] && [ "$2" -le 115000 ]; } || { echo "范围 80001..115000"; return 1; } ;;
    *)
      case "$2" in ''|*[!0-9]*) echo "$1 数值非法（非负整数）"; return 1 ;; esac ;;
  esac
  return 0
}
# 多键原子写入：全部校验通过后一次改写文件，任何一步失败配置保持原样
set_kv_multi() { # $@ = KEY=VALUE ...
  [ -f "$CONF" ] || { echo "配置文件不存在"; return 1; }
  [ $# -gt 0 ] || { echo "用法: apply KEY=VALUE ..."; return 1; }
  _keys=""
  for _a in "$@"; do
    case "$_a" in *=*) ;; *) echo "参数格式应为 KEY=VALUE：$_a"; return 1 ;; esac
    _k=${_a%%=*}; _v=${_a#*=}
    conf_check "$_k" "$_v" || return 1
    case " $_keys " in *" $_k "*) echo "重复的键 $_k"; return 1 ;; esac
    _keys="$_keys $_k"
  done
  tmp="$CONF.tmp.$$"
  true 2>/dev/null > "$tmp" || { echo "无法写入临时文件"; return 1; }
  { while IFS= read -r line || [ -n "$line" ]; do
      line_key
      _hit=""
      if [ -n "$_lk" ]; then
        for _a in "$@"; do
          [ "${_a%%=*}" = "$_lk" ] && { _hit=$_a; break; }
        done
      fi
      if [ -n "$_hit" ]; then printf '%s\n' "$_hit"; else printf '%s\n' "$line"; fi
    done < "$CONF"
    for _a in "$@"; do
      _k=${_a%%=*}
      grep -qE "^[[:space:]]*$_k[[:space:]]*=" "$CONF" || printf '%s\n' "$_a"
    done
  } >> "$tmp" 2>/dev/null || { rm -f "$tmp"; echo "写入失败"; return 1; }
  mv -f "$tmp" "$CONF" 2>/dev/null || { rm -f "$tmp"; echo "替换配置文件失败"; return 1; }
  for _a in "$@"; do
    grep -qxF -- "$_a" "$CONF" || { echo "读回不一致：$_a"; return 1; }
  done
  return 0
}
snapshot() {
  p=$(find_daemon)
  if [ -n "$p" ]; then echo "meta.alive=1"; echo "meta.pid=$p"; else echo "meta.alive=0"; echo "meta.pid="; fi
  echo "meta.version=$(sed -n 's/^version=//p' "$MODDIR/module.prop" 2>/dev/null | head -1)"
  echo "meta.now=$(date +%s)"
  echo "meta.conf_sha=$(sha256sum "$CONF" 2>/dev/null | cut -d' ' -f1)"
  if [ -f "$STATE" ]; then
    while IFS= read -r line || [ -n "$line" ]; do
      case "$line" in *=*) printf 'st.%s\n' "$line" ;; esac
    done < "$STATE"
  fi
  for k in $CONF_KEYS; do printf 'cf.%s=%s\n' "$k" "$(conf_get "$k")"; done
  echo "fq.f0=$(sh "$0" freqs 2>/dev/null | tr '\n' ' ')"
  echo "fq.f6=$(sh "$0" freqs6 2>/dev/null | tr '\n' ' ')"
  echo "fq.boost=$(sh "$0" boostfreqs 2>/dev/null | tr '\n' ' ')"
  echo "fq.gpu=$(sh "$0" gpfreqs 2>/dev/null | tr '\n' ' ')"
}

cmd=$1; [ $# -gt 0 ] && shift   # dash 下无参数时 shift 失败会直接退出
case "$cmd" in
  status)
    [ -f "$STATE" ] && cat "$STATE" || echo "no state yet"
    ;;
  snapshot)
    snapshot
    ;;
  apply)
    if set_kv_multi "$@"; then echo "OK $# 项已写入"; else exit 1; fi
    ;;
  defaults)
    for k in $CONF_KEYS; do printf '%s=%s\n' "$k" "$(conf_default "$k")"; done
    ;;
  list)
    cat "$CONF" 2>/dev/null || echo "no config"
    ;;
  get)
    [ -n "$1" ] || { usage; exit 1; }
    # 与守护 load_conf 同一规则：# 开头的行跳过，键名两侧空白忽略；值剥掉行尾 # 注释、只去首尾空白
    # （值内部的空格要保留，曲线串靠空格分隔）；空值等同缺键、不覆盖前面的值，同名多处取最后一个非空值。
    # 否则用户把覆盖值写在默认模板的空键（如 "FUSE_TEMP="）上方时，守护按覆盖值运行，这里却读出空
    _r=""
    if [ -f "$CONF" ]; then
      while IFS= read -r line || [ -n "$line" ]; do
        case "$line" in '#'*) continue ;; esac
        line_key; [ "$_lk" = "$1" ] || continue
        _v=${line#*=}; _v=${_v%%#*}
        _v=${_v#"${_v%%[!$_ws]*}"}; _v=${_v%"${_v##*[!$_ws]}"}
        [ -n "$_v" ] && _r=$_v
      done < "$CONF"
    fi
    if [ -n "$_r" ]; then printf '%s\n' "$_r"; fi
    ;;
  set)
    [ -n "$1" ] && [ -n "$2" ] || { usage; exit 1; }
    case "$1" in *[!A-Z0-9_]*) echo "键名只能是大写字母、数字和下划线"; exit 1 ;; esac
    _cr=$(printf '\r'); _lf='
'
    # 反斜杠同样拒绝：配置值不需要它，混进去的转义序列在不同 shell 下含义不一
    case "$2" in *'"'*|*'$'*|*'`'*|*'\'*|*"$_lf"*|*"$_cr"*) echo "非法字符（含引号、\$、反引号、反斜杠或换行）"; exit 1 ;; esac
    set_kv "$1" "$2" && echo "OK $1=$2"
    ;;
  rt-on)  set_kv RUNTIME_ENABLE 1 && echo "OK 运行温控已开启" ;;
  rt-off) set_kv RUNTIME_ENABLE 0 && echo "OK 运行温控已关闭" ;;
  ch-on)  set_kv CHARGE_ENABLE 1 && echo "OK 充电温控已开启" ;;
  ch-off) set_kv CHARGE_ENABLE 0 && echo "OK 充电温控已关闭" ;;
  enable)
    case "$1" in 0|1) ;; *) echo "用法: enable <0|1>"; exit 1 ;; esac
    set_kv ENABLE "$1" && echo "OK ENABLE=$1" ;;
  rt-curve)
    [ -n "$1" ] || { usage; exit 1; }
    # 运行曲线是双簇格式 温度:性能核[/Prime核]，必须允许 / —— v2.0.6 引入双簇后
    # 此校验漏改，导致 WebUI「保存运行曲线」对任何带 / 的曲线都报「退出码 1」。
    case "$1" in *[!0-9:/\ ]*) echo "曲线格式非法（应为 数字:数字 或 数字:数字/数字，空格分隔）"; exit 1 ;; esac
    set_kv RUNTIME_CURVE "$1" && echo "OK 运行曲线=$1"
    ;;
  ch-curve)
    [ -n "$1" ] || { usage; exit 1; }
    case "$1" in *[!0-9:\ ]*) echo "曲线格式非法（应为 数字:数字，空格分隔）"; exit 1 ;; esac
    set_kv CHARGE_CURVE "$1" && echo "OK 充电曲线=$1"
    ;;
  fuse)
    [ -n "$1" ] || { usage; exit 1; }
    for x in "$1" ${2:+"$2"}; do case "$x" in *[!0-9]*) echo "数值非法（0.1°C 整数）" >&2; exit 1 ;; esac; done
    set_kv FUSE_TEMP "$1" || { echo "保存失败：电池上限没有写入" >&2; exit 1; }
    if [ -n "$2" ]; then
      set_kv TDIE_FUSE "$2" || { echo "保存失败：电池上限已写入，充电芯片上限没有写入" >&2; exit 1; }
    fi
    echo "OK 保险丝 电池=$1 die=${2:-不变}"
    ;;
  log)
    tail -n "${1:-30}" "$LOG" 2>/dev/null || echo "no log"
    ;;
  freqs)
    # 输出运行曲线可选的频率档位（Hz，降序，每行一个），供 WebUI 生成下拉选项。
    # 来源与 run.sh 相同：freq_table.conf，避免用户手输非法值。
    F0=""
    if [ -f "$MODDIR/freq_table.conf" ]; then
      F0=$(sed -n 's/^F0=//p' "$MODDIR/freq_table.conf" | head -1)
    fi
    if [ -z "$F0" ]; then
      F0=$(cat /sys/devices/system/cpu/cpufreq/policy0/scaling_available_frequencies 2>/dev/null \
           | tr ' ' '\n' | sort -rn | tr '\n' ' ')
    fi
    for f in $F0; do echo "$f"; done
    ;;
  freqs6)
    # Prime 核（policy6 / cpu-cluster1）可选频率档位，供 WebUI 第二列下拉使用
    F6=""
    if [ -f "$MODDIR/freq_table.conf" ]; then
      F6=$(sed -n 's/^F6=//p' "$MODDIR/freq_table.conf" | head -1)
    fi
    if [ -z "$F6" ]; then
      F6=$(cat /sys/devices/system/cpu/cpufreq/policy6/scaling_boost_frequencies 2>/dev/null)
      F6="$F6 $(cat /sys/devices/system/cpu/cpufreq/policy6/scaling_available_frequencies 2>/dev/null | tr ' ' '\n' | sort -rn | tr '\n' ' ')"
    fi
    for f in $F6; do echo "$f"; done
    ;;
  boost-on)
    # 保持系统默认（启用 boost）。内核节点重启归零，守护在启动/循环中会重写。
    set_kv BOOST_ENABLE 1 && echo "OK boost 已启用（保持系统默认）"
    ;;
  boost-off)
    # 关闭 boost：Prime 核最高的两档（4608000/4512000）被拦住，上限降至 4396800。
    # 这是独立的省电开关，不属于温控曲线。
    set_kv BOOST_ENABLE 0 && echo "OK boost 已关闭（守护 2 秒内生效）"
    ;;
  boostfreqs)
    # 输出 boost 专用频率（每行一个）。这些档位不在 scaling_available_frequencies 中，
    # 只在 boost 启用时可用；WebUI 用它给显示加标注，避免用户误以为数值出错。
    cat /sys/devices/system/cpu/cpufreq/policy6/scaling_boost_frequencies 2>/dev/null | tr ' ' '\n' | grep -v '^$'
    ;;
  gpu-on|gpu-off)
    if [ "$cmd" = gpu-on ]; then v=1; else v=0; fi
    set_kv GPU_ENABLE "$v" && echo "OK GPU 曲线已$([ "$v" = 1 ] && echo 启用 || echo 关闭)"
    ;;
  gpu-curve)
    [ -n "$1" ] || { usage; exit 1; }
    case "$1" in *[!0-9:\ ]*) echo "曲线格式非法（应为 数字:数字，空格分隔）"; exit 1 ;; esac
    set_kv GPU_CURVE "$1" && echo "OK GPU 曲线=$1"
    ;;
  gpfreqs)
    # 与 run.sh 同源：gpu_freq_table.conf（state 0 = 最高频，降序）
    G=""
    [ -f "$MODDIR/gpu_freq_table.conf" ] && G=$(sed -n 's/^G0=//p' "$MODDIR/gpu_freq_table.conf" | head -1)
    [ -n "$G" ] || G=$(cat /sys/class/kgsl/kgsl-3d0/gpu_available_frequencies 2>/dev/null)
    for f in $G; do echo "$f"; done
    ;;
  tj-on)  set_kv TJ_LAYER 1 && echo "OK 配置层与芯片温度阈值已启用" ;;
  tj-off) set_kv TJ_LAYER 0 && echo "OK 已交还原厂（守护下一轮撤下配置层）" ;;
  gpu-stock-off) set_kv GPU_STOCK_OFF 1 && echo "OK 原厂 GPU 限频将被移除（守护下一轮切换配置层）" ;;
  gpu-stock-on)  set_kv GPU_STOCK_OFF 0 && echo "OK 原厂 GPU 限频将恢复（守护下一轮切换配置层）" ;;
  tj-target|tj-guard)
    case "$1" in ''|*[!0-9]*) echo "数值非法（m°C 整数）"; exit 1 ;; esac
    if [ "$cmd" = tj-target ]; then
      { [ "$1" -ge 80000 ] && [ "$1" -le 105000 ]; } || { echo "范围 80000..105000"; exit 1; }
      set_kv TJ_TARGET "$1" && echo "OK TJ_TARGET=$1"
    else
      { [ "$1" -gt 80000 ] && [ "$1" -le 115000 ]; } || { echo "范围 80001..115000"; exit 1; }
      set_kv TJ_GUARD "$1" && echo "OK TJ_GUARD=$1"
    fi
    ;;
  clean)
    out=$(sh "$MODDIR/clean.sh" "$MODDIR" 2>/dev/null)
    if [ -n "$out" ]; then echo "已清理:$out"; else echo "无遗留文件"; fi
    ;;
  version)
    # 版本号只有一个来源：module.prop。WebUI 运行时取，避免写死在页面里漂移。
    v=$(sed -n 's/^version=//p' "$MODDIR/module.prop" 2>/dev/null | head -1)
    c=$(sed -n 's/^versionCode=//p' "$MODDIR/module.prop" 2>/dev/null | head -1)
    echo "version=${v:-unknown}"
    echo "versionCode=${c:-0}"
    ;;
  alive)
    p=$(find_daemon)
    if [ -n "$p" ]; then echo "alive pid=$p"; else echo "dead"; fi
    ;;
  restart)
    # 结束所有现存守护：旧版本没有单实例锁，可能残留多个，只杀 PIDF 记录的那个会漏
    n=0
    for q in $(daemon_pids); do kill "$q" 2>/dev/null; n=$((n+1)); done
    [ "$n" -gt 1 ] && echo "检测到 $n 个守护实例，已全部结束"
    i=0
    while [ $i -lt 20 ] && [ -n "$(daemon_pids)" ]; do sleep 1; i=$((i+1)); done
    killed=$(daemon_pids)
    if [ -n "$killed" ]; then
      for q in $killed; do kill -9 "$q" 2>/dev/null; done
      echo "存在未响应 TERM 的守护，已强制结束"
      sleep 2
      # 等待期间可能有另一次 restart 已经起了新守护：此时撤销放宽会把它刚接管的节点改回原厂，
      # 再起一个也会与它并存。认定新守护以锁为准：锁里的 PID 仍存活、不是刚强杀的那些。
      # 只看命令行会把 run.sh 命令替换留下的孤儿子 shell（命令行相同、不持锁）误认成新守护。
      # 强杀后不删锁：run.sh 按 PID 与命令行认出陈旧锁并接管
      left=$(daemon_pids)
      lp=$(cat "$LOCKD/pid" 2>/dev/null)
      case "$lp" in ''|*[!0-9]*) lp=x ;; esac   # 无锁或内容异常：不会与任何 PID 匹配
      case " $(echo $left) " in
        *" $lp "*)
          case " $(echo $killed) " in
            *" $lp "*) ;;
            *)
              echo "另一次重启已启动守护，未撤销放宽、未另起实例"
              echo "restarted pid=$lp"
              exit 0
              ;;
          esac
          ;;
      esac
      # SIGKILL 已送达：被杀进程即使卡在内核读写里暂未结束，也不会再执行退出清理，放宽照样要撤销
      restore_stock
      echo "已撤销被强制结束的守护可能留下的放宽"
      stuck=""
      for q in $left; do
        case " $(echo $killed) " in *" $q "*) stuck="$stuck $q" ;; esac
      done
      if [ -n "$stuck" ]; then
        echo "强制结束失败：守护 pid=${stuck# } 仍未结束；已撤销放宽，未启动新守护"
        exit 1
      fi
    fi
    if [ -f "$MODDIR/run.sh" ]; then
      XTC_DATA="$DATA" setsid sh "$MODDIR/run.sh" >/dev/null 2>&1 </dev/null &
      # 等待新守护真正起来（写 PIDF 需要经过节点探测等步骤）
      i=0
      while [ $i -lt 15 ]; do
        sleep 1
        if find_daemon >/dev/null 2>&1; then break; fi
        i=$((i+1))
      done
      p=$(find_daemon)
      if [ -n "$p" ]; then echo "restarted pid=$p"; else echo "restart 失败：守护未起来"; exit 1; fi
    else
      echo "run.sh 不存在"; exit 1
    fi
    ;;
  ""|-h|--help|help)
    usage
    ;;
  *)
    echo "未知命令: $cmd"; usage; exit 1
    ;;
esac
