#!/system/bin/sh
# expE_orchestrator.sh — 实验E 编排器（加压版：8 进程负载）
# 流程：等 USB → 启动 8 负载 → 基线 180s → touch arm_trigger → 守护写 remove=1
#       → 等 node 1→0（红线还原）→ 停负载 → 停 zone 采样 → 汇总
W=/data/local/tmp/thermal_work
NODE=/sys/class/xm_power/charger/charger_thermal/wired_thermal_remove
USB=/sys/class/power_supply/usb/online
ARM=$W/arm_trigger
LOG=$W/expE_orchestrator.log
NLOAD=8
log(){ echo "$(date '+%F %T') $*" >> "$LOG"; }

log "=== expE orchestrator start (load=$NLOAD) ==="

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

# 2) 启动负载
sleep 20
log "start load ($NLOAD procs)"
sh $W/load_cpu.sh $NLOAD >/dev/null 2>&1 &
sleep 2

# 3) 基线期 180s
sleep 90

# 3b) 检查 USB 在线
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

# 5) 等待还原
i=0
while [ $i -lt 480 ]; do
  [ "$(cat $NODE 2>/dev/null)" = "0" ] && break
  sleep 2; i=$((i+1))
done
log "node=0 restored (or timeout)"

# 6) 停止负载与采样器
touch $W/load.stop
sleep 3
rm -f $W/load.pids
touch $W/zones.stop
T=$(cat /sys/class/power_supply/battery/temp 2>/dev/null)
D=$(cat /sys/class/xm_power/cp_master/tdie 2>/dev/null)
log "final: node=$(cat $NODE 2>/dev/null) batt=$T tdie=$D"
log "=== expE orchestrator end ==="
exit 0
