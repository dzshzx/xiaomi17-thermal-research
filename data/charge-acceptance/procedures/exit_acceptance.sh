#!/system/bin/sh
set -u
D=/data/adb/xiaomi_charge_thermal
M=/data/adb/modules/xiaomi17_charge_thermal
OUT=$(mktemp -d /data/local/tmp/thermal_work/audit-fix/exit-test.XXXXXX) || exit 1
exec > "$OUT/results.txt" 2>&1
echo "EVIDENCE=$OUT"
cp "$D/config.conf" "$OUT/config.before" || exit 1
p=$(cat "$D/engine.pid")
case "$p" in ''|*[!0-9]*) exit 1;; esac
case "$(cat /proc/$p/cmdline | tr '\0' ' ')" in *"$M/run.sh"*) ;; *) echo 'ABORT PID mismatch'; exit 1;; esac
V=""
for v in /dev/*/*/business-votable/curr_max; do [ -r "$v/status" ] && { V=$v; break; }; done
[ -n "$V" ] || exit 1
W=/sys/class/xm_power/charger/charger_thermal/wired_thermal_remove
N=/sys/class/thermal/thermal_message/cpu_nolimit_temp
B=/sys/devices/system/cpu/cpufreq/boost
RESTART_NEEDED=1
restart() {
 [ "$RESTART_NEEDED" = 1 ] || return
 sh "$M/ctl.sh" restart
 rc=$?
 [ "$rc" = 0 ] && RESTART_NEEDED=0
 return "$rc"
}
trap restart EXIT
trap 'exit 2' TERM INT HUP
echo "BEFORE pid=$p wtr=$(cat "$W") nl=$(cat "$N") force=$(cat "$V/force_active")"
kill -TERM "$p" || exit 1
i=0
while [ -e /proc/$p ] && [ "$i" -lt 15 ]; do sleep 1; i=$((i+1)); done
[ ! -e /proc/$p ] || { echo 'FAIL process did not exit'; exit 1; }
FAIL=0
i=0
while [ "$i" -lt 4 ]; do
 echo "STOPPED sample=$i wtr=$(cat "$W") nl=$(cat "$N") force=$(cat "$V/force_active") boost=$(cat "$B") lock=$([ -d "$D/daemon.lock" ] && echo present || echo absent)"
 [ "$(cat "$W")" = 0 ] && [ "$(cat "$N")" = 0 ] && [ "$(cat "$V/force_active")" = 0 ] && [ "$(cat "$B")" = 1 ] && [ ! -d "$D/daemon.lock" ] || FAIL=$((FAIL+1))
 i=$((i+1)); sleep 2
done
restart || exit 1
sleep 15
np=$(cat "$D/engine.pid")
echo "AFTER pid=$np"
cat "$D/state.txt"
case "$(cat /proc/$np/cmdline 2>/dev/null | tr '\0' ' ')" in *"$M/run.sh"*) ;; *) FAIL=$((FAIL+1));; esac
[ "$np" != "$p" ] || FAIL=$((FAIL+1))
cp "$D/config.conf" "$OUT/config.after"
if cmp -s "$OUT/config.before" "$OUT/config.after"; then echo CONFIG_EXACT_MATCH=YES; else FAIL=$((FAIL+1)); echo CONFIG_EXACT_MATCH=NO; fi
echo "ASSERTION_FAILURES=$FAIL"
tail -12 "$D/engine.log"
exit "$FAIL"
