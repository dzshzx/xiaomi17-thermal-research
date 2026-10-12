#!/system/bin/sh
O=/data/local/tmp/eta/daemon-overhead-20261012-1218
S=/data/adb/xiaomi_charge_thermal/state.txt
printf 'uptime_s\tstate_epoch\tmode\tlayer\ttj_state\tpid\n' > "$O/existing-state.tsv"
IFS=' ' read -r start rest < /proc/uptime
start=${start%%.*}
while :; do
 IFS=' ' read -r now rest < /proc/uptime
 [ $((${now%%.*}-start)) -lt 900 ] || break
 ts=; mode=; layer=; tj=; pid=
 while IFS='=' read -r k v; do case "$k" in ts_epoch) ts=$v;; mode) mode=$v;; layer) layer=$v;; tj_state) tj=$v;; esac; done < "$S"
 IFS= read -r pid < /data/adb/xiaomi_charge_thermal/engine.pid
 printf '%s\t%s\t%s\t%s\t%s\t%s\n' "$now" "$ts" "$mode" "$layer" "$tj" "$pid" >> "$O/existing-state.tsv"
 sleep 2
done
echo OBSERVE_DONE
