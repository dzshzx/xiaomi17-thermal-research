#!/system/bin/sh
set -u
D=/data/adb/xiaomi_charge_thermal
C=$D/config.conf
CTL=/data/adb/modules/xiaomi17_charge_thermal/ctl.sh
W=/sys/class/xm_power/charger/charger_thermal/wired_thermal_remove
N=/sys/class/thermal/thermal_message/cpu_nolimit_temp
OUT=$(mktemp -d /data/local/tmp/thermal_work/audit-fix/next-test.XXXXXX) || exit 1
cp "$C" "$OUT/config.before" || exit 1
OE=$(sh "$CTL" get ENABLE)
OG=$(sh "$CTL" get GPU_CURVE)
OC=$(sh "$CTL" get CHARGE_ENABLE)
RESTORED=0
restore() {
 [ "$RESTORED" = 1 ] && return
 sleep 2; sh "$CTL" gpu-curve "$OG"
 sleep 2; sh "$CTL" set CHARGE_ENABLE "$OC"
 sleep 2; sh "$CTL" enable "$OE"
 RESTORED=1
 echo RESTORED_CONFIG
}
trap restore EXIT
trap 'exit 2' TERM INT HUP
exec > "$OUT/results.txt" 2>&1
echo "EVIDENCE=$OUT"
V=""; G=""
for v in /dev/*/*/business-votable/curr_max; do [ -r "$v/status" ] && { V=$v; break; }; done
for g in /sys/class/thermal/cooling_device*; do [ "$(cat "$g/type" 2>/dev/null)" = gpu ] && { G=$g; break; }; done
[ -n "$V" ] && [ -n "$G" ] || { echo 'ABORT nodes unavailable'; exit 1; }
FAIL=0
sample() {
 b=$(cat /sys/class/power_supply/battery/temp); cp=$(cat /sys/class/xm_power/cp_master/tdie)
 echo "SAMPLE phase=$1 time=$(date +%s) batt=$b tdie=$cp WTR=$(cat "$W") force=$(cat "$V/force_active") NL=$(cat "$N") gpu_state=$(cat "$G/cur_state") gpu_max=$(cat /sys/class/kgsl/kgsl-3d0/max_gpuclk)"
 grep -E '^(mode|ch_mode|rt_active|gpu_active|gpu_desc)=' "$D/state.txt"
 [ "$b" -lt 480 ] && [ "$cp" -lt 850 ] || { echo 'ABORT conservative temperature guard'; exit 3; }
}
sample baseline
sleep 2
sh "$CTL" enable 0 || exit 1
sleep 6
i=0
while [ "$i" -lt 14 ]; do
 sample total_off
 [ "$(cat "$W")" = 0 ] && [ "$(cat "$V/force_active")" = 0 ] && [ "$(cat "$N")" = 0 ] || FAIL=$((FAIL+1))
 i=$((i+1)); sleep 3
done
# Keep charging under original protection while exercising GPU branches.
sh "$CTL" ch-off || exit 1
sleep 2
sh "$CTL" gpu-curve '0:578000000' || exit 1
sleep 2
sh "$CTL" enable 1 || exit 1
sleep 6
HIT=0
i=0
while [ "$i" -lt 6 ]; do
 sample gpu_cap
 [ "$(cat "$G/cur_state")" = 8 ] && HIT=$((HIT+1))
 i=$((i+1)); sleep 2
done
echo "GPU_CAP_HITS=$HIT/6"
[ "$HIT" -gt 0 ] || FAIL=$((FAIL+1))
sh "$CTL" gpu-curve '0:578000000 200:0' || exit 1
sleep 6
HIT=0
i=0
while [ "$i" -lt 6 ]; do
 sample gpu_zero
 [ "$(cat "$G/cur_state")" = 0 ] && HIT=$((HIT+1))
 i=$((i+1)); sleep 2
done
echo "GPU_ZERO_HITS=$HIT/6"
[ "$HIT" -gt 0 ] || FAIL=$((FAIL+1))
restore
sleep 6
sample restored
cp "$C" "$OUT/config.after"
if cmp -s "$OUT/config.before" "$OUT/config.after"; then echo CONFIG_EXACT_MATCH=YES; else echo CONFIG_EXACT_MATCH=NO; FAIL=$((FAIL+1)); fi
echo "ASSERTION_FAILURES=$FAIL"
echo TEST_COMPLETE
exit "$FAIL"
