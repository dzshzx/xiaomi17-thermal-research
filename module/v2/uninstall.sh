#!/system/bin/sh
# 卸载时尽力还原：撤销曲线、恢复原厂保护（运行时开关本身重启后也会归零）
D=/data/adb/xiaomi_charge_thermal
L=$D/uninstall.log
NL=/sys/class/thermal/thermal_message/cpu_nolimit_temp

# votable 台账在 /dev 下的**两段目录名每次开机都随机化**，必须动态发现，不能写死
# （写死会让下面的 force 复位静默跳过）
V=""
for d in /dev/*/*/business-votable/curr_max; do
  [ -d "$d" ] && [ -r "$d/status" ] && { V=$d; break; }
done

[ -e "$NL" ] && echo 0 > "$NL" 2>/dev/null
if [ -n "$V" ]; then
  [ -e "$V/force_active" ] && echo 0 > "$V/force_active" 2>/dev/null
  [ -e "$V/force_val" ] && echo 0 > "$V/force_val" 2>/dev/null
fi
for d in /sys/class/thermal/cooling_device*; do
  t=$(cat "$d/type" 2>/dev/null)
  case "$t" in cpu-cluster0|cpu-cluster1|cpufreq-cpu0|cpufreq-cpu6) echo 0 > "$d/cur_state" 2>/dev/null ;; esac
done
echo 0 > /sys/class/xm_power/charger/charger_thermal/wired_thermal_remove 2>/dev/null
rm -rf "$D/daemon.lock" 2>/dev/null
echo "$(date '+%Y-%m-%d %H:%M:%S') uninstall: nolimit=$(cat $NL 2>/dev/null) votable=${V:-none} wtr=$(cat /sys/class/xm_power/charger/charger_thermal/wired_thermal_remove 2>/dev/null)" >> "$L" 2>/dev/null
