#!/system/bin/sh
# 采集指定场景索引的完整策略表（用于离线验证 dump）
M=/sys/class/thermal/thermal_message/sconfig
D=/data/vendor/thermal/decrypt.txt
OUT=/data/local/tmp/thermal_work/scenes_captured
mkdir -p "$OUT"

# 索引:场景名  （来自 thermal-map.conf）
LIST="0:normal 1:huanji 5:phone 6:nolimits 7:class0 9:arvr 10:navigation 11:video \
14:videochat 15:camera 16:4k 18:tgame 19:mgame 27:charge 700:cgame 701:cclassvideo 703:recharge"

for pair in $LIST; do
  idx=${pair%%:*}
  name=${pair##*:}
  echo "$idx" > "$M" 2>/dev/null
  sleep 1.3
  first=$(grep -m1 '^\[' "$D" 2>/dev/null | tr -d '[]')
  size=$(wc -c < "$D" 2>/dev/null)
  md5=$(md5sum "$D" 2>/dev/null | cut -c1-8)
  cp "$D" "$OUT/$name.conf" 2>/dev/null
  echo "idx=$idx name=$name -> first=$first size=$size md5=$md5" >&2
done

# 还原：显式 0，再 -1（-1 是 no-op，仅恢复节点读数）
echo 0 > "$M"; sleep 1
echo -1 > "$M"
echo "DONE restored" >&2
