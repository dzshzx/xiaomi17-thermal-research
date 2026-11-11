#!/system/bin/sh
# 轻量充电采样器：每 10 秒记录一次，最多 20 分钟
# 开销极小，不影响息屏充电
OUT=/data/local/tmp/thermal_work/charge_trace.csv
cd /sys 2>/dev/null || :
echo "time,usb_on,vbus_mV,cp_ibus_mA,vpack_mV,bat_mA,bat_mV,bat_temp_C,cap,W_TL,wired_chg_curr,ichg_lim,screen,status" > $OUT
for _ in $(seq 1 120); do
  T=$(date +%H:%M:%S)
  UO=$(cat /sys/class/power_supply/usb/online 2>/dev/null)
  VB=$(cat /sys/class/xm_power/cp_master/vbus 2>/dev/null)
  CI=$(cat /sys/class/xm_power/cp_master/ibus 2>/dev/null)
  VP=$(cat /sys/class/xm_power/cp_master/vpack 2>/dev/null)
  BC=$(cat /sys/class/power_supply/battery/current_now 2>/dev/null)
  BV=$(cat /sys/class/power_supply/battery/voltage_now 2>/dev/null)
  BT=$(cat /sys/class/power_supply/battery/temp 2>/dev/null)
  CP=$(cat /sys/class/power_supply/battery/capacity 2>/dev/null)
  WT=$(cat /sys/devices/platform/soc/soc:mca_charger_thermal/wired_ctrl_limit 2>/dev/null)
  WC=$(cat /sys/devices/platform/soc/soc:mca_charger_thermal/wired_chg_curr 2>/dev/null)
  IL=$(cat /sys/class/xm_power/charger/charge_interface/ichg_limit 2>/dev/null | head -1 | tr -d ' ')
  SC=$(cat /sys/class/thermal/thermal_message/screen_state 2>/dev/null)
  ST=$(cat /sys/class/power_supply/battery/status 2>/dev/null)
  echo "$T,$UO,$VB,$CI,$VP,$BC,$BV,$BT,$CP,$WT,$WC,$IL,$SC,$ST" >> $OUT
  sleep 10
done
