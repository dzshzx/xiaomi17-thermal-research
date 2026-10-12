#!/system/bin/sh
O=/data/local/tmp/eta/daemon-overhead-20261012-1218
D="$O/full-input"
mkdir -p "$D"
copy_leaf() {
 [ -r "$1" ] || return 0
 dst="$D$1"; mkdir -p "${dst%/*}"; cat "$1" > "$dst"
}
for z in /sys/class/thermal/thermal_zone*; do
 for k in type temp trip_point_0_temp trip_point_2_temp; do copy_leaf "$z/$k"; done
done
for z in /sys/class/thermal/cooling_device*; do
 for k in type cur_state; do copy_leaf "$z/$k"; done
done
for k in cpu_nolimit_temp sconfig dynamic_tj; do copy_leaf "/sys/class/thermal/thermal_message/$k"; done
for k in temp current_now voltage_now; do copy_leaf "/sys/class/power_supply/battery/$k"; done
for k in online current_now voltage_now; do copy_leaf "/sys/class/power_supply/usb/$k"; done
for k in wired_thermal_remove wired_ctrl_limit; do copy_leaf "/sys/class/xm_power/charger/charger_thermal/$k"; done
for k in tdie vbus ibus; do copy_leaf "/sys/class/xm_power/cp_master/$k"; done
copy_leaf /sys/devices/system/cpu/cpufreq/boost
for p in 0 6; do for k in scaling_available_frequencies scaling_min_freq scaling_max_freq; do copy_leaf "/sys/devices/system/cpu/cpufreq/policy$p/$k"; done; done
for k in max_gpuclk gpu_available_frequencies; do copy_leaf "/sys/class/kgsl/kgsl-3d0/$k"; done
mkdir -p "$D/vote"
for v in /dev/*/*/business-votable/curr_max; do
 [ -r "$v/status" ] || continue
 for k in status force_val force_active; do cat "$v/$k" > "$D/vote/$k"; done
 break
done
cp /data/adb/xiaomi_charge_thermal/config.conf "$D/config.conf"
cat /proc/mounts > "$D/mounts"
echo SNAPSHOT_DONE
