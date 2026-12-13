#!/usr/bin/env sh
# GPU 负载与采样工具（设备端，需 root）
#
# 目的：用**Android 原生 GPU 工作**把 GPU 压到持续高占用，同时采样 kgsl 节点，
#       回答两个问题：原厂温控上限在实际负载下是否真正起制约作用；放宽上限后频率是否真上去。
#
# 负载原语（全部是平台自带、走真实 GPU 路径的原生进程）：
#   screencap -p /dev/null   SurfaceFlinger GPU 合成 + 帧缓冲读取（不占前台，可后台跑）
#   screenrecord             GPU 合成 + Adreno 硬件编码（不占前台）
#   两者都是 UID 0 的原生进程，与前台应用可并存 —— 这就是「后台负载」。
#   不用 WebGL：那需要前台浏览器，且会把场景切到 class0 导致上限掉到 902MHz，污染对照。
#
# 硬证据：gpu_clock_stats（每档累计 jiffies）起止差值。瞬时 gpuclk 会漏掉跑过的档位。
#
# 用法：
#   sh gpu_load.sh [-s 秒] [-c 冷却档位] [-n 合成进程数] [-r 编码进程数] [-o 输出目录] [-q]
#     -c STATE  期间把 type=gpu 冷却设备固定在 STATE（0 = 放开上限 1200MHz），退出自动还原
#     -q        只做汇总，不逐秒打印
#
# 典型对照实验（同一负载，只改上限）：
#   sh gpu_load.sh -s 40 -n 8 -r 2 -c 5   # 上限 826MHz（normal 档 35C 以上）
#   sh gpu_load.sh -s 40 -n 8 -r 2 -c 0   # 放开上限 1200MHz
#
# 退出码：0 完成；1 参数/环境错误。
set -u

RUN_S=40
CEIL_STATE=""
N_CAP=6
N_REC=1
OUTDIR=/data/local/tmp/thermal_work/gpu
QUIET=0

usage() { sed -n '2,26p' "$0" | sed 's/^# \{0,1\}//'; exit "${1:-0}"; }

while [ $# -gt 0 ]; do
  case "$1" in
    -s) RUN_S="$2"; shift 2 ;;
    -c) CEIL_STATE="$2"; shift 2 ;;
    -n) N_CAP="$2"; shift 2 ;;
    -r) N_REC="$2"; shift 2 ;;
    -o) OUTDIR="$2"; shift 2 ;;
    -q) QUIET=1; shift ;;
    -h|--help) usage 0 ;;
    *) echo "未知参数: $1" >&2; echo; usage 1 ;;
  esac
done

# 节点全部按 type / 特征动态解析：冷却设备编号与路径每次开机都可能变，写死会静默失效。
find_kgsl() {
  for d in /sys/class/kgsl/*; do
    [ -e "$d/gpuclk" ] && { echo "$d"; return 0; }
  done
  return 1
}
find_cdev() {
  for t in /sys/class/thermal/cooling_device*/type; do
    [ -r "$t" ] || continue
    [ "$(cat "$t" 2>/dev/null)" = "$1" ] && { dirname "$t"; return 0; }
  done
  return 1
}

KGDIR=$(find_kgsl) || { echo "未找到 kgsl 节点，放弃" >&2; exit 1; }
CDEV_GPU=$(find_cdev gpu || true)
CDEV_KGSL=$(find_cdev kgsl || true)
TM=/sys/devices/virtual/thermal/thermal_message
STAMP=$(date +%Y%m%d_%H%M%S)
mkdir -p "$OUTDIR" || exit 1
CSV="$OUTDIR/gpu_load_$STAMP.csv"
LOG="$OUTDIR/gpu_load_$STAMP.log"
TMPD="$OUTDIR/tmp_$STAMP"
mkdir -p "$TMPD" || exit 1

log() { printf '%s\n' "$*" >> "$LOG"; [ "$QUIET" = 1 ] || printf '%s\n' "$*"; }
rd() { cat "$1" 2>/dev/null || echo ""; }
hz2m() { echo "$(( ${1:-0} / 1000000 ))"; }

PIDS=""
ORIG_CEIL=""
# shell 可能已经回收了退出的子进程，发信号前核实 PID 仍属于本脚本。
running_child() {
  IFS= read -r statline 2>/dev/null < "/proc/$1/stat" || return 1
  fields=${statline##*) }
  case "$fields" in "Z "*) return 1;; ?\ "$$ "*) return 0;; *) return 1;; esac
}
cleanup() {
  trap - EXIT
  trap '' INT TERM HUP
  if [ -n "$ORIG_CEIL" ] && [ -n "$CDEV_GPU" ]; then
    echo "$ORIG_CEIL" > "$CDEV_GPU/cur_state" 2>/dev/null
  fi
  for pid in $PIDS; do
    if running_child "$pid"; then kill "$pid" 2>/dev/null; fi
  done
  tries=0
  while [ "$tries" -lt 10 ]; do
    live=""
    for pid in $PIDS; do
      if running_child "$pid"; then
        live="$live $pid"
      elif ! kill -0 "$pid" 2>/dev/null; then
        wait "$pid" 2>/dev/null
      fi
    done
    PIDS=$live
    [ -n "$PIDS" ] || break
    sleep 0.1
    tries=$((tries+1))
  done
  for pid in $PIDS; do
    if running_child "$pid"; then kill -KILL "$pid" 2>/dev/null; fi
    tries=0
    while running_child "$pid" && [ "$tries" -lt 5 ]; do
      sleep 0.1
      tries=$((tries+1))
    done
    if running_child "$pid"; then
      echo "未确认子进程 $pid 退出" >&2
    elif ! kill -0 "$pid" 2>/dev/null; then
      wait "$pid" 2>/dev/null
    fi
  done
  rm -rf "$TMPD" 2>/dev/null
}
trap cleanup EXIT
trap 'exit 130' INT TERM HUP

log "=== gpu_load 开始 $(date '+%F %T') ==="
log "负载: 合成 ${N_CAP} 路 (screencap) + 编码 ${N_REC} 路 (screenrecord)   时长 ${RUN_S}s"
log "kgsl: $KGDIR"
log "冷却设备: type=gpu -> ${CDEV_GPU:-未找到} ；type=kgsl -> ${CDEV_KGSL:-未找到}"

if [ -n "$CEIL_STATE" ] && [ -n "$CDEV_GPU" ]; then
  ORIG_CEIL=$(rd "$CDEV_GPU/cur_state")
  case "$ORIG_CEIL" in ''|*[!0-9]*) ORIG_CEIL=""; exit 1;; esac
  log "上限覆盖: 冷却设备 gpu $ORIG_CEIL -> $CEIL_STATE（退出自动还原）"
  echo "$CEIL_STATE" > "$CDEV_GPU/cur_state" 2>/dev/null
  sleep 1
fi
log "施加上限 = $(hz2m "$(rd "$KGDIR/max_gpuclk")") MHz；场景 sconfig=$(rd "$TM/sconfig")；体感=$(rd "$TM/board_sensor_temp")"

STATS0=$(rd "$KGDIR/gpu_clock_stats" | tr -s ' ')
printf 'epoch,sec,gpuclk_hz,max_gpuclk_hz,busy_pct,pwrlevel,cdev_gpu,cdev_kgsl,body_mC\n' > "$CSV"

i=0
while [ "$i" -lt "$N_CAP" ]; do
  (
    cap=""
    stop_capture() {
      trap '' TERM HUP INT
      if [ -n "$cap" ]; then
        kill -KILL "$cap" 2>/dev/null
        wait "$cap" 2>/dev/null
      fi
      exit 0
    }
    trap stop_capture TERM HUP INT
    while :; do
      screencap -p /dev/null 2>/dev/null &
      cap=$!
      wait "$cap"
      cap=""
    done
  ) &
  PIDS="$PIDS $!"
  i=$((i + 1))
done
j=0
while [ "$j" -lt "$N_REC" ]; do
  screenrecord --time-limit "$((RUN_S + 10))" --bit-rate 60000000 "$TMPD/rec$j.mp4" >/dev/null 2>&1 &
  PIDS="$PIDS $!"
  j=$((j + 1))
done
sleep 3

log ""
log "   t  gpuclk  上限  busy%  pwr  cdev  kgsl  bodyC"
t=0
while [ "$t" -le "$RUN_S" ]; do
  CLK=$(rd "$KGDIR/gpuclk"); MAXC=$(rd "$KGDIR/max_gpuclk")
  BUSY=$(rd "$KGDIR/gpu_busy_percentage" | tr -dc '0-9')
  PWR=$(rd "$KGDIR/thermal_pwrlevel")
  CD=$(rd "${CDEV_GPU:-/dev/null}/cur_state")
  CDK=$(rd "${CDEV_KGSL:-/dev/null}/cur_state")
  BODY=$(rd "$TM/board_sensor_temp")
  printf '%s,%s,%s,%s,%s,%s,%s,%s,%s\n' "$(date +%s)" "$t" "${CLK:-0}" "${MAXC:-0}" \
    "${BUSY:-0}" "$PWR" "$CD" "$CDK" "$BODY" >> "$CSV"
  [ "$QUIET" = 1 ] || printf '%5s  %5s  %5s  %5s  %3s  %4s  %4s  %s\n' "$t" \
    "$(hz2m "${CLK:-0}")" "$(hz2m "${MAXC:-0}")" "${BUSY:-0}" "$PWR" "$CD" "$CDK" "$(( ${BODY:-0} / 1000 ))"
  [ "$t" -eq "$RUN_S" ] && break
  t=$((t + 1))
  sleep 1
done

STATS1=$(rd "$KGDIR/gpu_clock_stats" | tr -s ' ')
CEIL_END=$(rd "${CDEV_GPU:-/dev/null}/cur_state")

log ""
log "=== 档位使用证据（gpu_clock_stats 起止差，只列增量 > 0） ==="
printf '%s\n' "$STATS0" | tr ' ' '\n' | grep . > "$TMPD/b"
printf '%s\n' "$STATS1" | tr ' ' '\n' | grep . > "$TMPD/a"
FQ=$(rd "$KGDIR/freq_table_mhz" | tr -s ' ')
k=1; TOTAL=0
for f in $FQ; do
  b=$(sed -n "${k}p" "$TMPD/b"); a=$(sed -n "${k}p" "$TMPD/a")
  d=$(( ${a:-0} - ${b:-0} )); TOTAL=$((TOTAL + d))
  [ "$d" -gt 0 ] && log "  state $((k - 1))  ${f} MHz  +$d"
  k=$((k + 1))
done
log ""
log "=== 汇总（CSV: $CSV） ==="
log "jiffies 总增量 $TOTAL（档位越靠前=频率越高）"
CAP_M=$(hz2m "$(rd "$KGDIR/max_gpuclk")")
awk -F, -v cap="$CAP_M" 'NR > 1 { p = $3 + 0; if (p > peak) peak = p
  b = $5 + 0; sb += b; if (b > mb) { mb = b; mbt = $2 }
  n++; cnt[p]++ }
END { if (!n) exit 0
  printf "gpuclk 峰值 = %.0f MHz（上限 %s MHz）\n", peak / 1000000, cap
  printf "busy 均值 %.0f%%，峰值 %d%%（t=%ss）\n", sb / n, mb, mbt
  m = 0; for (k in cnt) if (cnt[k] > m) { m = cnt[k]; mk = k }
  printf "gpuclk 众数 = %.0f MHz（%d/%d 采样）\n", mk / 1000000, m, n }' "$CSV" | tee -a "$LOG"
log "结束时冷却设备 gpu 档位 = ${CEIL_END:-?}；上限 = $(hz2m "$(rd "$KGDIR/max_gpuclk")") MHz"
log "判读: 峰值明显低于上限 => 上限不是瓶颈；峰值贴住上限 => 该上限正在限频。"
log "=== 结束 $(date '+%F %T') ==="
