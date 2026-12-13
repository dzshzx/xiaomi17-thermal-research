#!/system/bin/sh
# 冷却设备 state <-> 实际生效频率 的权威标定
# 思路：临时用 cpu_nolimit_temp=51000 豁免原厂 SS 表，使 cdev 成为唯一 FREQ_QOS_MAX 请求者，
#       逐档写入 cur_state 并读 scaling_max_freq，得到 ground truth。结束恢复原状。
W=/data/local/tmp/thermal_work/v2
OUT=$W/cdev_map.txt
: > "$OUT"
NL=/sys/class/thermal/thermal_message/cpu_nolimit_temp
saved=$(cat $NL 2>/dev/null | tr -d ' \r\n')
echo "saved nolimit=$saved" >> "$OUT"
case "$saved" in ''|*[!0-9]*) exit 1;; esac
held=""
release_cdev() {
  [ -n "$held" ] || return 0
  echo "$old" > "$held/cur_state" || return 1
  held=""
}
restore() {
  trap - EXIT
  trap '' INT TERM HUP
  failed=0
  release_cdev || failed=1
  echo "$saved" > "$NL" && [ "$(cat "$NL")" = "$saved" ] || failed=1
  [ "$failed" = 0 ] || { echo "未确认标定节点恢复" >&2; exit 1; }
}
trap restore EXIT
trap 'exit 130' INT TERM HUP
echo 51000 > $NL || exit 1
sleep 2
echo "after nolimit=51000: p0max=$(cat /sys/devices/system/cpu/cpufreq/policy0/scaling_max_freq) p6max=$(cat /sys/devices/system/cpu/cpufreq/policy6/scaling_max_freq)" >> "$OUT"

find_cdev() { for d in /sys/class/thermal/cooling_device*; do [ "$(cat "$d/type" 2>/dev/null)" = "$1" ] && { echo "$d"; return 0; }; done; return 1; }

map_one() { # $1=type名 $2=policy
  d=$(find_cdev "$1"); [ -n "$d" ] || { echo "[$1 MISSING]" >> "$OUT"; return; }
  old=$(cat "$d/cur_state") || exit 1
  case "$old" in ''|*[!0-9]*) exit 1;; esac
  held=$d
  mx=$(cat "$d/max_state" 2>/dev/null)
  echo "[$1 $(basename "$d") max_state=$mx policy=$2]" >> "$OUT"
  i=0
  while [ -n "$mx" ] && [ $i -le "$mx" ]; do
    echo "$i" > "$d/cur_state" || exit 1
    sleep 0.3
    m=$(cat "/sys/devices/system/cpu/cpufreq/policy$2/scaling_max_freq" 2>/dev/null)
    echo "  s$i=$m" >> "$OUT"
    i=$((i+1))
  done
  release_cdev || exit 1
}

map_one cpufreq-cpu0 0
map_one cpu-cluster0 0
map_one cpufreq-cpu6 6
map_one cpu-cluster1 6

restore
sleep 1
echo "restored nolimit=$(cat $NL) p0max=$(cat /sys/devices/system/cpu/cpufreq/policy0/scaling_max_freq) p6max=$(cat /sys/devices/system/cpu/cpufreq/policy6/scaling_max_freq)" >> "$OUT"
echo "== DONE ==" >> "$OUT"
cat "$OUT"
