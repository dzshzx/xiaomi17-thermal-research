#!/system/bin/sh
O=/data/local/tmp/eta/release-v2014-20261012-1350
D=/data/adb/xiaomi_charge_thermal
M=/data/adb/modules/xiaomi17_charge_thermal
IFS= read -r P < "$D/engine.pid" || exit 1
[ "$P" = 28612 ] || { echo PID_CHANGED; exit 1; }
i=0; ready=0
while [ "$i" -lt 45 ]; do
 ts=; mode=; layer=; setname=; tj=; bad=
 while IFS='=' read -r k v; do case "$k" in ts_epoch) ts=$v;; mode) mode=$v;; layer) layer=$v;; layer_set) setname=$v;; tj_state) tj=$v;; trip_bad) bad=$v;; esac; done < "$D/state.txt"
 now=$(date +%s)
 if [ -n "$ts" ] && [ $((now-ts)) -le 5 ] && [ "$mode/$layer/$setname/$tj/$bad" = ARMED/active/nogpu-nochg/armed/0 ] && grep -q 'start v2.0.14:' "$D/engine.log"; then ready=1; break; fi
 sleep 2; i=$((i+1))
done
[ "$ready" = 1 ] || { echo STARTUP_NOT_CONFIRMED; exit 1; }
date -Iseconds > "$O/runtime-start.txt"
printf 'uptime\tpid\tstate_epoch\tmode\tlayer\tset\ttj\ttrip_bad\tconf_sha\tself_ticks\tchild_ticks\n' > "$O/runtime.tsv"
i=0
while [ "$i" -le 60 ]; do
 IFS=' ' read -r U R < /proc/uptime
 IFS= read -r NOWP < "$D/engine.pid"; [ "$NOWP" = "$P" ] || exit 2
 IFS= read -r S < "/proc/$P/stat" || exit 3; S=${S##*) }; set -- $S; shift 11; SELF=$(($1+$2)); CHILD=$(($3+$4))
 ts=; mode=; layer=; setname=; tj=; bad=; conf=
 while IFS='=' read -r k v; do case "$k" in ts_epoch) ts=$v;; mode) mode=$v;; layer) layer=$v;; layer_set) setname=$v;; tj_state) tj=$v;; trip_bad) bad=$v;; conf_sha) conf=$v;; esac; done < "$D/state.txt"
 printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n' "$U" "$P" "$ts" "$mode" "$layer" "$setname" "$tj" "$bad" "$conf" "$SELF" "$CHILD" >> "$O/runtime.tsv"
 [ "$i" = 60 ] && break
 sleep 2; i=$((i+1))
done
date -Iseconds > "$O/runtime-end.txt"
cp "$D/state.txt" "$O/state.final.txt"
cp "$D/engine.log" "$O/engine.final.log"
{ "$M/ctl.sh" version; "$M/ctl.sh" alive; sha256sum "$M/run.sh" "$D/config.conf"; cmp "$D/config.conf" "$O/config.pre-atomic"; echo config_cmp_rc=$?; cat /proc/sys/kernel/random/boot_id; } > "$O/runtime-final.txt"
cat "$O/runtime-final.txt"; echo RUNTIME_OBSERVATION_COMPLETE
