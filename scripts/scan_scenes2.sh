#!/system/bin/sh
# 遍历 sconfig 索引，记录每个场景的 CPU 天花板（SS 段 target 最大值）
M=/sys/class/thermal/thermal_message/sconfig
D=/data/vendor/thermal/decrypt.txt
OUT=/data/local/tmp/thermal_work/scene_scan2.txt

for idx in "$@"; do
  echo "$idx" > "$M" 2>/dev/null
  sleep 1.2
  name=$(grep -m1 '^\[' "$D" 2>/dev/null | tr -d '[]')
  size=$(wc -c < "$D" 2>/dev/null)
  secs=$(grep -c '^\[' "$D" 2>/dev/null)
  # SS-CPU0 段内 target 的最大值 = 该场景对 p0 的天花板
  max0=$(awk '/SS-CPU0\]/{f=1} /^\[/&&!/SS-CPU0\]/{if(f)exit} f&&/^target/{for(i=2;i<=NF;i++) if($i>m)m=$i} END{print m+0}' "$D" 2>/dev/null)
  max6=$(awk '/SS-CPU6\]/{f=1} /^\[/&&!/SS-CPU6\]/{if(f)exit} f&&/^target/{for(i=2;i<=NF;i++) if($i>m)m=$i} END{print m+0}' "$D" 2>/dev/null)
  echo "$idx|$name|$size|$secs|$max0|$max6" >> "$OUT"
  echo "$idx|${name:-?}|cap=${max0:-NA}/${max6:-NA}" >&2
done

echo 0 > "$M"; sleep 1; echo -1 > "$M"
echo "DONE" >&2
