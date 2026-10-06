#!/system/bin/sh
# Read-only incremental capture of the already-present perflock record ring.
# No trace enable, property change, resource request or hardware writes.
OUT=$1
[ -d "$OUT" ] || exit 2
[ -r /proc/perflock_records ] || exit 3
[ ! -e "$OUT/perflock-history-000000.log" ] || { echo 'Refusing existing output'; exit 1; }
last=''; i=0
trap 'rm -f "$OUT/perflock-records.current.tmp" "$OUT/perflock-records.delta.tmp"' EXIT
trap 'exit 0' TERM INT HUP
while :; do
 if [ $((i%180)) -eq 0 ]; then F=$OUT/perflock-history-$(printf '%06d' $((i/180))).log; fi
 cat /proc/perflock_records > "$OUT/perflock-records.current.tmp" || exit 4
 {
  echo "=== read=$i local_time=$(date '+%Y-%m-%dT%H:%M:%S%z') ==="
  echo 'record_time_basis=UTC; timestamps in source record lines need timezone conversion'
  if [ -z "$last" ]; then
   echo 'initial_snapshot=1'; cat "$OUT/perflock-records.current.tmp"
  else
   awk -v last="$last" 'found { print } $0==last {found=1} END {if (!found) exit 5}' "$OUT/perflock-records.current.tmp" > "$OUT/perflock-records.delta.tmp"
   status=$?
   if [ "$status" = 0 ]; then cat "$OUT/perflock-records.delta.tmp"; else echo 'previous_tail_missing=1 possible_ring_gap_or_reset'; cat "$OUT/perflock-records.current.tmp"; fi
  fi
  echo "=== end_read=$i ==="
 } >> "$F"
 last=$(tail -1 "$OUT/perflock-records.current.tmp")
 i=$((i+1)); sleep 20
done
