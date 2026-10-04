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

# 1) wait USB online (up to 6 min)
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

# 2) confirm + start load
sleep 20
log "start load (6 procs)"
sh $W/load_cpu.sh 6 >/dev/null 2>&1 &
sleep 2

# 3) baseline 180s
sleep 180

# 3b) usb still on?
j=0
while [ "$(cat $USB 2>/dev/null)" != "1" ] && [ $j -lt 60 ]; do sleep 2; j=$((j+1)); done
if [ "$(cat $USB 2>/dev/null)" != "1" ]; then
  log "USB lost pre-arm; abort; stop load"
  touch $W/load.stop
  exit 3
fi

# 4) trigger arm
touch "$ARM"
log "arm_trigger touched; waiting node=1"

# 5) wait node=1 (up to 2 min)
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

# 6) wait node=0 (up to 16 min)
i=0
while [ $i -lt 480 ]; do
  [ "$(cat $NODE 2>/dev/null)" = "0" ] && break
  sleep 2; i=$((i+1))
done
log "node=0 restored (or timeout)"

# 7) stop load + sampler
touch $W/load.stop
sleep 3
rm -f $W/load.pids
touch $W/zones.stop
T=$(cat /sys/class/power_supply/battery/temp 2>/dev/null)
log "final: node=$(cat $NODE 2>/dev/null) batt=$T"
log "=== orchestrator end ==="
exit 0
