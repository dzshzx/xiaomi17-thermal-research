#!/system/bin/sh
# test_run_logic_v1.sh — run.sh v1.0 隔离逻辑测试（不触碰真实温控节点）
# 覆盖：arm / die 保险丝 / 重新武装 / 电池保险丝 / 再次重新武装 / reassert
cd /data/local/tmp/thermal_work || exit 1
T=/data/local/tmp/thermal_work/conv_test_v10
rm -rf $T; mkdir -p $T/data
cp ksu_module/run.sh $T/run_test.sh
sed -i "s#/sys/class/xm_power/charger/charger_thermal/wired_thermal_remove#$T/node#; s#/sys/class/power_supply/battery/temp#$T/batt#; s#/sys/class/xm_power/cp_master/tdie#$T/die#; s#/data/adb/xiaomi_charge_thermal#$T/data#g" $T/run_test.sh
echo "== sanity: 真实路径残留检查 =="
grep -n "xm_power\|xiaomi_charge\|power_supply\|cp_master" $T/run_test.sh || echo "(clean)"
touch $T/module.prop
printf '0\n' > $T/node
printf '400\n' > $T/batt
printf '600\n' > $T/die
printf 'ENABLE=1\nFUSE_TEMP=480\nTDIE_FUSE=850\nTDIE_REARM=750\nREARM_ENABLE=1\nREARM_TEMP=430\nREARM_HOLD=10\nREASSERT=1\n' > $T/data/config.conf
echo "== start =="
sh $T/run_test.sh >/dev/null 2>&1 &
P=$!
sleep 8;  echo "t1 arm         node=$(cat $T/node 2>/dev/null)   (expect 1)"
echo 860 > $T/die
sleep 8;  echo "t2 tdie fuse   node=$(cat $T/node 2>/dev/null)   (expect 0)"
echo 700 > $T/die
sleep 14; echo "t3 re-arm      node=$(cat $T/node 2>/dev/null)   (expect 1)"
echo 490 > $T/batt
sleep 8;  echo "t4 batt fuse   node=$(cat $T/node 2>/dev/null)   (expect 0)"
echo 400 > $T/batt; echo 600 > $T/die; echo 0 > $T/node
sleep 20; echo "t5 re-arm2     node=$(cat $T/node 2>/dev/null)   (expect 1)"
echo 0 > $T/node
sleep 8;  echo "t6 reassert    node=$(cat $T/node 2>/dev/null)   (expect 1)"
kill $P 2>/dev/null; sleep 1; kill -9 $P 2>/dev/null
echo "== lingering: $(ps -A | grep '[r]un_test' | wc -l) =="
echo "== engine.log =="
cat $T/data/engine.log 2>/dev/null
echo "== done =="
