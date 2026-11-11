#!/system/bin/sh
# hold_study.sh — cpu_limits 控制力研究（干净基线→写入→静置观察→轻载观察）
W=/data/local/tmp/thermal_work
T=/sys/class/thermal/thermal_message
P0=/sys/devices/system/cpu/cpufreq/policy0/scaling_max_freq
P6=/sys/devices/system/cpu/cpufreq/policy6/scaling_max_freq
ZH=/sys/class/thermal/thermal_zone75/temp
B=/sys/class/power_supply/battery/temp
C36=/sys/class/thermal/cooling_device36/cur_state
C8=/sys/class/thermal/cooling_device8/cur_state
C9=/sys/class/thermal/cooling_device9/cur_state
C34=/sys/class/thermal/cooling_device34/cur_state
LOG=$W/hold_study.log
: > $LOG
snap(){ echo "$(date +%T) p0=$(cat $P0 2>/dev/null) p6=$(cat $P6 2>/dev/null) cputh=$(cat $ZH 2>/dev/null) batt=$(cat $B 2>/dev/null) c36=$(cat $C36 2>/dev/null) c8=$(cat $C8 2>/dev/null) c9=$(cat $C9 2>/dev/null) c34=$(cat $C34 2>/dev/null)" | tee -a $LOG; }

echo "== cleanup ==" | tee -a $LOG
# 杀所有 load_cpu 相关进程（含 spin 子壳）
for p in $(ps -A -o PID,ARGS 2>/dev/null | awk '/load_cpu/ && !/awk/ {print $1}'); do kill -9 "$p" 2>/dev/null; done
rm -f $W/load.stop $W/load.pids $W/zones.stop
sleep 1
# shellcheck disable=SC2009 # 与上面的清理同口径，按 ps 的参数列计数；换 pgrep 会换成另一套匹配规则
left=$(ps -A -o PID,ARGS 2>/dev/null | grep -c '[l]oad_cpu')
echo "leftover_load=$left" | tee -a $LOG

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
sh $W/load_cpu.sh 4 >/dev/null 2>&1 &
sleep 2
for i in $(seq 1 12); do snap; sleep 5; done
echo "== stop load ==" | tee -a $LOG
sh $W/load_cpu.sh stop >/dev/null 2>&1
sleep 2
for i in $(seq 1 4); do snap; sleep 5; done
echo "== done ==" | tee -a $LOG
