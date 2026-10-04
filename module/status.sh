#!/system/bin/sh
# xiaomi17_charge_thermal — 状态查看
DATA=/data/adb/xiaomi_charge_thermal
NODE=/sys/class/xm_power/charger/charger_thermal/wired_thermal_remove
echo "== xiaomi17_charge_thermal status =="
echo "node  = $(cat "$NODE" 2>/dev/null || echo N/A)"
echo "temp  = $(cat /sys/class/power_supply/battery/temp 2>/dev/null || echo N/A) (0.1°C)"
echo "tdie  = $(cat /sys/class/xm_power/cp_master/tdie 2>/dev/null || echo N/A) (0.1°C)"
echo "usb   = $(cat /sys/class/power_supply/usb/online 2>/dev/null || echo N/A)"
echo "cap   = $(cat /sys/class/power_supply/battery/capacity 2>/dev/null || echo N/A)"
echo "pid   = $(cat "$DATA/engine.pid" 2>/dev/null || echo N/A)"
echo "-- config:"
cat "$DATA/config.conf" 2>/dev/null || echo "(missing)"
echo "-- log tail:"
tail -n 20 "$DATA/engine.log" 2>/dev/null || echo "(no log)"
