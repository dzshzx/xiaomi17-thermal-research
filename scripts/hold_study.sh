#!/system/bin/sh
# hold_study.sh — cpu_limits 控制力研究（干净基线→写入→静置观察→轻载观察）
W=/data/local/tmp/thermal_work
T=/sys/class/thermal/thermal_message
P0=/sys/devices/system/cpu/cpufreq/policy0/scaling_max_freq
P6=/sys/devices/system/cpu/cpufreq/policy6/scaling_max_freq
[ -r "$W/load_common.sh" ] && [ -r "$W/load_cpu.sh" ] || { echo "缺少负载脚本" >&2; exit 1; }
. "$W/load_common.sh" || exit 1
discover_cdevs
ZH=""
for z in /sys/class/thermal/thermal_zone*; do
  if [ "$(cat "$z/type" 2>/dev/null)" = cpu_therm ]; then ZH=$z/temp; break; fi
done
B=/sys/class/power_supply/battery/temp
LOG=$W/hold_study.log
: > $LOG
snap(){ echo "$(date +%T) p0=$(cat $P0 2>/dev/null) p6=$(cat $P6 2>/dev/null) cputh=$(cat "$ZH" 2>/dev/null) batt=$(cat $B 2>/dev/null) c36=$(cat "$C36" 2>/dev/null) c8=$(cat "$C8" 2>/dev/null) c9=$(cat "$C9" 2>/dev/null) c34=$(cat "$C34" 2>/dev/null)" | tee -a $LOG; }

trap stop_load EXIT
trap 'exit 130' INT TERM HUP
[ ! -e "$W/load.pids" ] || { echo "已有负载记录，停止实验" >&2; exit 1; }

echo "== pre state (3 samples) ==" | tee -a $LOG
i=1; while [ $i -le 3 ]; do snap; sleep 4; i=$((i+1)); done

echo "== WRITE raise: cpu0 2745600 / cpu6 2880000 ==" | tee -a $LOG
echo "cpu0 2745600" > $T/cpu_limits 2>&1
# shellcheck disable=SC2320 # 要记录的正是上一行 echo 写 cpu_limits 的返回码
echo "w0 rc=$?" | tee -a $LOG
echo "cpu6 2880000" > $T/cpu_limits 2>&1
# shellcheck disable=SC2320 # 要记录的正是上一行 echo 写 cpu_limits 的返回码
echo "w6 rc=$?" | tee -a $LOG
sleep 1
for i in $(seq 1 12); do snap; sleep 5; done

echo "== idle-override check: after 60s ==" | tee -a $LOG

echo "== WRITE raise again (re-apply) ==" | tee -a $LOG
echo "cpu0 2745600" > $T/cpu_limits; echo "cpu6 2880000" > $T/cpu_limits
sleep 1

echo "== load 4 procs ==" | tee -a $LOG
start_load 4 120 || exit 1
sleep 2
for i in $(seq 1 12); do snap; sleep 5; done
echo "== stop load ==" | tee -a $LOG
stop_load || exit 1
sleep 2
for i in $(seq 1 4); do snap; sleep 5; done
echo "== done ==" | tee -a $LOG
