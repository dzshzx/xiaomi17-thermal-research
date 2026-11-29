#!/system/bin/sh
# expD_orchestrator.sh — 实验D 编排器
# 1) 等 USB 上线  2) 启动负载  3) 基线 180s  4) 触发 arm 文件 → 守护写 remove=1
# 5) 等 node 1→0（红线自动还原）  6) 停负载  7) 停 zone 采样
W=/data/local/tmp/thermal_work
NODE=/sys/class/xm_power/charger/charger_thermal/wired_thermal_remove
USB=/sys/class/power_supply/usb/online
ARM=$W/arm_trigger
LOG=$W/expD_orchestrator.log
log(){ echo "$(date '+%F %T') $*" >> "$LOG"; }

log "=== orchestrator start ==="

# 1) 等待 USB 在线（最多 6 分钟）
i=0
while [ $i -lt 180 ]; do
  [ "$(cat $USB 2>/dev/null)" = "1" ] && break
  sleep 2; i=$((i+1))
done
if [ "$(cat $USB 2>/dev/null)" != "1" ]; then
  log "USB never online (6min); abort (nothing written)"
  exit 1
fi
log "USB online"

# 2) 确认状态并启动负载
sleep 20
log "start load (6 procs)"
sh $W/load_cpu.sh 6 >/dev/null 2>&1 &
sleep 2

# 3) 基线期 180s
sleep 180

# 3b) 检查 USB 是否仍在线
j=0
while [ "$(cat $USB 2>/dev/null)" != "1" ] && [ $j -lt 60 ]; do sleep 2; j=$((j+1)); done
if [ "$(cat $USB 2>/dev/null)" != "1" ]; then
  log "USB lost pre-arm; abort; stop load"
  touch $W/load.stop
  exit 3
fi

# 4) 触发 arm
touch "$ARM"
log "arm_trigger touched; waiting node=1"

# 5) 等待 node=1（最多 2 分钟）
i=0
while [ $i -lt 60 ]; do
  [ "$(cat $NODE 2>/dev/null)" = "1" ] && break
  sleep 2; i=$((i+1))
done
if [ "$(cat $NODE 2>/dev/null)" != "1" ]; then
  log "node never armed; stop load"
  touch $W/load.stop
  exit 2
fi
log "node=1 armed; watching for restore"

# 6) 等待 node=0（最多 16 分钟）
i=0
while [ $i -lt 480 ]; do
  [ "$(cat $NODE 2>/dev/null)" = "0" ] && break
  sleep 2; i=$((i+1))
done
log "node=0 restored (or timeout)"

# 7) 停止负载与采样器
touch $W/load.stop
sleep 3
rm -f $W/load.pids
touch $W/zones.stop
T=$(cat /sys/class/power_supply/battery/temp 2>/dev/null)
log "final: node=$(cat $NODE 2>/dev/null) batt=$T"
log "=== orchestrator end ==="
exit 0
