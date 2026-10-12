#!/system/bin/sh
# Read-only known-PID CPU/battery/state observation; no /proc traversal or settings writes.
O=/data/local/tmp/eta/daemon-overhead-deploy-20261012-1325
TAG=$1; COUNT=${2:-60}
case "$TAG" in before|after|extended) ;; *) exit 2;; esac
case "$COUNT" in ''|*[!0-9]*) exit 2;; esac
[ "$COUNT" -ge 1 ] && [ "$COUNT" -le 300 ] || exit 2
M=/data/adb/modules/xiaomi17_charge_thermal
D=/data/adb/xiaomi_charge_thermal
B=/sys/class/power_supply/battery
IFS= read -r PID < "$D/engine.pid" || exit 2
case "$PID" in ''|*[!0-9]*) exit 2;; esac
[ -r "/proc/$PID/stat" ] || exit 2
printf '%s\n' "$PID" > "$O/$TAG.pid"
date -Iseconds > "$O/$TAG-start-time.txt"
cat /proc/sys/kernel/random/boot_id > "$O/$TAG-boot-id.txt"
dumpsys power > "$O/$TAG-power-start.txt"
cat /proc/stat > "$O/$TAG-cpu-start.txt"
sha256sum "$M/run.sh" "$D/config.conf" > "$O/$TAG-start.sha256"
rd() { V=; { IFS= read -r V < "$1"; } 2>/dev/null || :; }
printf 'uptime_s\tpid\tstart_ticks\tself_ticks\treaped_ticks\tstate_epoch\tmode\tlayer\tlayer_set\ttj_state\ttrip_bad\tcurrent_ua\tvoltage_uv\tcharge_uah\tbatt_deciC\tusb\tp0_min\tp0_max\tp6_min\tp6_max\tstate_conf_sha\ttj_max\n' > "$O/$TAG.tsv"
if [ "$TAG" = extended ]; then : > "$O/extended-layer-record.tsv"; fi
i=0
while :; do
 IFS=' ' read -r U REST < /proc/uptime
 IFS= read -r S < "/proc/$PID/stat" || { echo PID_LOST >&2; exit 3; }
 S=${S##*) }; set -- $S; shift 11
 SELF=$(($1+$2)); CHILD=$(($3+$4)); shift 8; START=$1
 ts=; mode=; layer=; setname=; tj=; bad=; conf=; tjmax=
 while IFS='=' read -r k v; do
  case "$k" in ts_epoch) ts=$v;; mode) mode=$v;; layer) layer=$v;; layer_set) setname=$v;; tj_state) tj=$v;; trip_bad) bad=$v;; conf_sha) conf=$v;; tj_max) tjmax=$v;; esac
 done < "$D/state.txt"
 L="$U\t$PID\t$START\t$SELF\t$CHILD\t$ts\t$mode\t$layer\t$setname\t$tj\t$bad"
 for k in current_now voltage_now charge_counter temp; do rd "$B/$k"; L="$L\t$V"; done
 rd /sys/class/power_supply/usb/online; L="$L\t$V"
 for p in 0 6; do for k in scaling_min_freq scaling_max_freq; do rd "/sys/devices/system/cpu/cpufreq/policy$p/$k"; L="$L\t$V"; done; done
 printf '%b\t%s\t%s\n' "$L" "$conf" "$tjmax" >> "$O/$TAG.tsv"
 if [ "$TAG" = extended ] && [ $((i % 5)) -eq 0 ]; then
  printf '%s\t' "$U" >> "$O/extended-layer-record.tsv"
  stat -c '%Y %y' "$D/layer.manifest" >> "$O/extended-layer-record.tsv"
 fi
 [ "$i" -ge "$COUNT" ] && break
 sleep 2; i=$((i+1))
done
cat /proc/stat > "$O/$TAG-cpu-end.txt"
dumpsys power > "$O/$TAG-power-end.txt"
date -Iseconds > "$O/$TAG-end-time.txt"
sha256sum "$M/run.sh" "$D/config.conf" > "$O/$TAG-end.sha256"
echo "MEASURE_DONE $TAG"
