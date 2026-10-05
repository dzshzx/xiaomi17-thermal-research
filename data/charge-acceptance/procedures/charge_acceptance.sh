#!/system/bin/sh
set -u
D=/data/adb/xiaomi_charge_thermal
C=$D/config.conf
CTL=/data/adb/modules/xiaomi17_charge_thermal/ctl.sh
W=/sys/class/xm_power/charger/charger_thermal/wired_thermal_remove
OUT=$(mktemp -d /data/local/tmp/thermal_work/audit-fix/charge-test.XXXXXX) || exit 1
cp "$C" "$OUT/config.before" || exit 1
ORIG_CURVE=$(sh "$CTL" get CHARGE_CURVE)
ORIG_ENABLE=$(sh "$CTL" get CHARGE_ENABLE)
RESTORED=0
restore() {
 [ "$RESTORED" = 1 ] && return
 sleep 2
 sh "$CTL" ch-curve "$ORIG_CURVE"
 sleep 2
 sh "$CTL" set CHARGE_ENABLE "$ORIG_ENABLE"
 RESTORED=1
 echo "RESTORED_CONFIG"
}
trap 'restore' EXIT
trap 'exit 2' TERM INT HUP
exec > "$OUT/results.txt" 2>&1
echo "EVIDENCE=$OUT"
V=""
for v in /dev/*/*/business-votable/curr_max; do [ -r "$v/status" ] && { V=$v; break; }; done
[ -n "$V" ] || { echo 'ABORT no votable'; exit 1; }
sample() {
 b=$(cat /sys/class/power_supply/battery/temp)
 cp=$(cat /sys/class/xm_power/cp_master/tdie)
 usb=$(cat /sys/class/power_supply/usb/online)
 echo "SAMPLE phase=$1 time=$(date +%s) batt=$b tdie=$cp usb=$usb current=$(cat /sys/class/power_supply/battery/current_now) WTR=$(cat "$W") active=$(cat "$V/force_active") value=$(cat "$V/force_val")"
 grep '^curr_max: effective=' "$V/status"
 grep -E '^(mode|ch_mode|rt_active|gpu_active|nolimit)=' "$D/state.txt"
 [ "$usb" = 1 ] && [ "$b" -lt 480 ] && [ "$cp" -lt 850 ] || { echo 'ABORT disconnected or conservative temperature guard'; exit 3; }
}
sample baseline
sleep 2
sh "$CTL" ch-curve '0:5000 480:0' || exit 1
sleep 2
sh "$CTL" ch-on || exit 1
sleep 6
FAIL=0
i=0
while [ "$i" -lt 4 ]; do
 sample limit
 [ "$(cat "$V/force_active")" = 1 ] && [ "$(cat "$V/force_val")" = 5000 ] && [ "$(cat "$W")" = 0 ] || FAIL=$((FAIL+1))
 i=$((i+1)); sleep 3
done
sh "$CTL" ch-off || exit 1
sleep 6
i=0
while [ "$i" -lt 14 ]; do
 sample disabled
 [ "$(cat "$V/force_active")" = 0 ] && [ "$(cat "$W")" = 0 ] || FAIL=$((FAIL+1))
 i=$((i+1)); sleep 3
done
restore
sleep 6
sample restored
cp "$C" "$OUT/config.after"
if cmp -s "$OUT/config.before" "$OUT/config.after"; then echo 'CONFIG_EXACT_MATCH=YES'; else echo 'CONFIG_EXACT_MATCH=NO'; fi
echo "NODE_ASSERTION_FAILURES=$FAIL"
echo 'TEST_COMPLETE'
exit "$FAIL"
