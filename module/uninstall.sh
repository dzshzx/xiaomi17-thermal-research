#!/system/bin/sh
# xiaomi17_charge_thermal — 卸载时尽力还原；运行时开关本身在重启后也会归零。
DATA=/data/adb/xiaomi_charge_thermal
NODE=/sys/class/xm_power/charger/charger_thermal/wired_thermal_remove
if [ -e "$NODE" ]; then
  echo 0 > "$NODE" 2>/dev/null
fi
echo "$(date '+%Y-%m-%d %H:%M:%S') uninstall: node=$(cat "$NODE" 2>/dev/null)" >> "$DATA/uninstall.log" 2>/dev/null
