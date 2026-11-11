#!/system/bin/sh
# 采集 mi_thermald 每次场景切换时写出的明文配置 (decrypt.txt)
W=/data/local/tmp/thermal_work
D=/data/vendor/thermal/decrypt.txt
mkdir -p $W/scenes
last=""
for _ in $(seq 1 900); do
  if [ -s $D ]; then
    cp $D $W/tmp_conf 2>/dev/null
    h=$(md5sum $W/tmp_conf 2>/dev/null | cut -d' ' -f1)
    if [ -n "$h" ] && [ "$h" != "$last" ]; then
      p=$(head -1 $W/tmp_conf | sed 's/^\[//;s/\]//;s/-SS-.*//;s/-MONITOR-.*//;s/-SIC-.*//')
      sz=$(wc -c < $W/tmp_conf)
      cp $W/tmp_conf "$W/scenes/${p}_${h}.conf" 2>/dev/null
      echo "$(date +%H:%M:%S) ${p} ${sz}B" >> $W/scene_log.txt
      last=$h
    fi
  fi
  sleep 1
done
