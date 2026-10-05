#!/system/bin/sh
# xiaomi17_charge_thermal — 运行时调参 / 状态查询
# 供 KernelSU WebUI、终端、action.sh 调用。改配置后由守护在 2 秒内自动热重载。
DATA=${XTC_DATA:-/data/adb/xiaomi_charge_thermal}
CONF="$DATA/config.conf"
STATE="$DATA/state.txt"
LOG="$DATA/engine.log"
PIDF="$DATA/engine.pid"
MODDIR=/data/adb/modules/xiaomi17_charge_thermal

usage() {
  echo "用法: sh ctl.sh <命令>"
  echo "  status                  打印实时状态"
  echo "  list                    打印当前配置"
  echo "  get <KEY>               读取单项配置"
  echo "  set <KEY> <VALUE>       写入单项配置"
  echo "  rt-on | rt-off          开关运行温控曲线"
  echo "  ch-on | ch-off          开关充电温控曲线"
  echo "  rt-curve \"T:F ...\"      设置运行曲线"
  echo "  ch-curve \"T:I ...\"      设置充电曲线"
  echo "  fuse <BATT> [TDIE]      设置保险丝(0.1°C)"
  echo "  enable <0|1>            总开关"
  echo "  clean                   清理历史版本遗留文件"
  echo "  log [N]                 查看日志尾部"
  echo "  alive                   守护存活检查"
  echo "  restart                 重启守护"
}

set_kv() {
  k=$1; v=$2
  [ -f "$CONF" ] || return 1
  tmp="$CONF.tmp.$$"
  found=0
  : > "$tmp"
  while IFS= read -r line; do
    case "$line" in
      "$k"=*) echo "$k=$v" >> "$tmp"; found=1 ;;
      *) echo "$line" >> "$tmp" ;;
    esac
  done < "$CONF"
  [ "$found" = 0 ] && echo "$k=$v" >> "$tmp"
  mv "$tmp" "$CONF"
}

cmd=$1; shift 2>/dev/null
case "$cmd" in
  status)
    [ -f "$STATE" ] && cat "$STATE" || echo "no state yet"
    ;;
  list)
    cat "$CONF" 2>/dev/null || echo "no config"
    ;;
  get)
    [ -n "$1" ] || { usage; exit 1; }
    grep "^$1=" "$CONF" 2>/dev/null | head -1 | cut -d= -f2-
    ;;
  set)
    [ -n "$1" ] && [ -n "$2" ] || { usage; exit 1; }
    case "$2" in *'"'*|*'$'*|*'`'*) echo "非法字符"; exit 1 ;; esac
    set_kv "$1" "$2" && echo "OK $1=$2"
    ;;
  rt-on)  set_kv RUNTIME_ENABLE 1 && echo "OK 运行温控已开启" ;;
  rt-off) set_kv RUNTIME_ENABLE 0 && echo "OK 运行温控已关闭" ;;
  ch-on)  set_kv CHARGE_ENABLE 1 && echo "OK 充电温控已开启" ;;
  ch-off) set_kv CHARGE_ENABLE 0 && echo "OK 充电温控已关闭" ;;
  enable) set_kv ENABLE "$1" && echo "OK ENABLE=$1" ;;
  rt-curve)
    [ -n "$1" ] || { usage; exit 1; }
    case "$1" in *[!0-9:\ ]*) echo "曲线格式非法（只允许 数字:数字 空格）"; exit 1 ;; esac
    set_kv RUNTIME_CURVE "$1" && echo "OK 运行曲线=$1"
    ;;
  ch-curve)
    [ -n "$1" ] || { usage; exit 1; }
    case "$1" in *[!0-9:\ ]*) echo "曲线格式非法（只允许 数字:数字 空格）"; exit 1 ;; esac
    set_kv CHARGE_CURVE "$1" && echo "OK 充电曲线=$1"
    ;;
  fuse)
    [ -n "$1" ] || { usage; exit 1; }
    set_kv FUSE_TEMP "$1"
    [ -n "$2" ] && set_kv TDIE_FUSE "$2"
    echo "OK 保险丝 电池=$1 die=${2:-不变}"
    ;;
  log)
    tail -n "${1:-30}" "$LOG" 2>/dev/null || echo "no log"
    ;;
  clean)
    out=$(sh "$MODDIR/clean.sh" "$MODDIR" 2>/dev/null)
    if [ -n "$out" ]; then echo "已清理:$out"; else echo "无遗留文件"; fi
    ;;
  alive)
    pid=$(cat "$PIDF" 2>/dev/null)
    if [ -n "$pid" ] && [ -d "/proc/$pid" ]; then
      echo "alive pid=$pid"
    else
      echo "dead"
    fi
    ;;
  restart)
    pid=$(cat "$PIDF" 2>/dev/null)
    [ -n "$pid" ] && kill "$pid" 2>/dev/null
    sleep 2
    if [ -f "$MODDIR/run.sh" ]; then
      XTC_DATA="$DATA" setsid sh "$MODDIR/run.sh" >/dev/null 2>&1 </dev/null &
      echo "restarted"
    else
      echo "run.sh 不存在"
    fi
    ;;
  ""|-h|--help|help)
    usage
    ;;
  *)
    echo "未知命令: $cmd"; usage; exit 1
    ;;
esac
