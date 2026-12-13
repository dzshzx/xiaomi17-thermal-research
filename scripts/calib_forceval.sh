#!/system/bin/sh
# force_val 语义标定 — Xiaomi 17 充电 votable curr_max
# 目的：确认 force_val 的单位/边界语义，尤其是 0 = 停充 还是 无限制；以及钳位依据。
# 安全性：最大只测 8400（当前 adapter 能力），不测超规格值。
W=/data/local/tmp/thermal_work/v2
mkdir -p "$W" 2>/dev/null
OUT=$W/calib_forceval.log
B=""
for d in /dev/*/*/business-votable/curr_max; do
  if [ -r "$d/status" ]; then B=$d; break; fi
done
[ -n "$B" ] || { echo "找不到充电台账" >&2; exit 1; }

sample() {
  ts=$(date '+%H:%M:%S')
  fa=$(cat "$B"/force_active 2>/dev/null | tr -d ' \r\n')
  fv=$(cat "$B"/force_val 2>/dev/null | tr -d ' \r\n')
  st=$(cat /sys/class/power_supply/battery/status 2>/dev/null)
  bn=$(cat /sys/class/power_supply/battery/current_now 2>/dev/null)
  bv=$(cat /sys/class/power_supply/battery/voltage_now 2>/dev/null)
  us=$(cat /sys/class/power_supply/usb/current_now 2>/dev/null)
  uv=$(cat /sys/class/power_supply/usb/voltage_now 2>/dev/null)
  um=$(cat /sys/class/power_supply/usb/current_max 2>/dev/null)
  cp=$(cat /sys/class/power_supply/battery/capacity 2>/dev/null)
  bt=$(cat /sys/class/power_supply/battery/temp 2>/dev/null)
  cc=$(cat /sys/class/power_supply/battery/charge_counter 2>/dev/null)
  echo "$ts fa=$fa fv=$fv st=$st batt=${bn}/${bv}uV usb=${us}/${uv}uV imax=$um cap=$cp t=$bt cc=$cc" | tee -a "$OUT"
  sed 's/^\t*//' "$B"/status 2>/dev/null | grep -v 'en=0' | sed 's/^/    /' | tee -a "$OUT"
}

echo "=== force_val 标定 $(date '+%Y-%m-%d %H:%M:%S') ===" | tee -a "$OUT"
on=$(cat /sys/class/power_supply/usb/online 2>/dev/null | tr -d ' \r\n')
cap=$(cat /sys/class/power_supply/battery/capacity 2>/dev/null | tr -d ' \r\n')
echo "usb_online=$on capacity=$cap" | tee -a "$OUT"
if [ "$on" != "1" ]; then
  echo "SKIP: 未插充电器，无法标定。插上后重跑本脚本。" | tee -a "$OUT"
  exit 2
fi
if [ -n "$cap" ] && [ "$cap" -ge 98 ] 2>/dev/null; then
  echo "WARN: SOC=${cap}% 接近满电，充电电流自身受限；建议放电到 <90% 再测" | tee -a "$OUT"
fi

active=$(cat "$B/force_active") || exit 1
saved=$(cat "$B/force_val") || exit 1
[ "$active" = 0 ] || { echo "已有强制投票，停止标定" >&2; exit 1; }
case "$saved" in ''|*[!0-9]*) exit 1;; esac
restore() {
  trap - EXIT
  trap '' INT TERM HUP
  echo 0 > "$B/force_active" && [ "$(cat "$B/force_active")" = 0 ] &&
    echo "$saved" > "$B/force_val" && [ "$(cat "$B/force_val")" = "$saved" ] ||
    { echo "未确认投票恢复" >&2; exit 1; }
}
trap restore EXIT
trap 'exit 130' INT TERM HUP
echo "-- baseline (force_active=0) --" | tee -a "$OUT"
sample; sleep 5; sample

for V in 300 1000 3000 6000 8400 0; do
  echo "-- set force_val=$V (force_active=1) --" | tee -a "$OUT"
  echo "$V" > "$B/force_val" || exit 1
  echo 1 > "$B/force_active" || exit 1
  sleep 12
  sample
  echo 0 > "$B/force_active" || exit 1
  sleep 4
done

echo "-- restore --" | tee -a "$OUT"
restore
sample
echo "=== done ===" | tee -a "$OUT"
