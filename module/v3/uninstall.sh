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
# 配置层：只删哈希与本模块载荷一致的文件（清单在数据目录，模块目录可能已不存在）
LM=$D/layer.manifest
LD=/data/vendor/thermal/config
LR=0; LF=0
rm -f "$LD"/.xtc.*.tmp 2>/dev/null   # 守护复制中断留下的本模块临时文件
if [ -f "$LM" ]; then
  while read -r n _ o; do
    [ -n "$n" ] || continue
    if [ -f "$LD/$n" ] && [ "$(sha256sum "$LD/$n" 2>/dev/null | cut -d' ' -f1)" = "$o" ]; then
      chattr -i "$LD/$n" 2>/dev/null
      if rm -f "$LD/$n" 2>/dev/null && [ ! -e "$LD/$n" ]; then LR=$((LR+1)); else LF=$((LF+1)); fi
    fi
  done < "$LM"
  # 有文件没删掉时保留清单，便于之后手动按哈希清理
  [ "$LF" = 0 ] && rm -f "$LM" 2>/dev/null
fi
# 守护记下的待恢复（撤下后阈值回写或服务重启没确认）在这里一并补做
LP=0; [ -f "$D/layer.pending" ] && LP=1
[ $((LR+LF+LP)) -gt 0 ] && echo 95000 > /sys/class/thermal/thermal_message/dynamic_tj 2>/dev/null
if [ "$LR" -gt 0 ] || [ "$LP" = 1 ]; then
  setprop ctl.restart mi_thermald 2>/dev/null
fi
rm -f "$D/layer.pending" 2>/dev/null
rm -rf "$D/daemon.lock" 2>/dev/null
# system.prop 设的 persist 属性会持久保存，卸载时清掉（KernelSU/Magisk 都带 resetprop）
RP=""
for p in /data/adb/ksu/bin/resetprop /data/adb/magisk/resetprop; do [ -x "$p" ] && { RP=$p; break; }; done
[ -n "$RP" ] && "$RP" --delete persist.sys.smartpower.display_thermal_temp_threshold 2>/dev/null
echo "$(date '+%Y-%m-%d %H:%M:%S') uninstall: layer_removed=$LR layer_left=$LF pending=$LP nolimit=$(cat $NL 2>/dev/null) votable=${V:-none} wtr=$(cat /sys/class/xm_power/charger/charger_thermal/wired_thermal_remove 2>/dev/null)" >> "$L" 2>/dev/null
