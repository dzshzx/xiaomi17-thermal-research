#!/system/bin/sh
# test_run_logic.sh — run.sh 的隔离逻辑测试（不触碰真实温控节点）
# 思路：复制 run.sh，把三个路径替换到临时目录，模拟温度变化验证状态机。
cd /data/local/tmp/thermal_work || exit 1
T=/data/local/tmp/thermal_work/conv_test
rm -rf $T; mkdir -p $T/data
cp ksu_module/run.sh $T/run_test.sh
sed -i "s#/sys/class/xm_power/charger/charger_thermal/wired_thermal_remove#$T/node#; s#/sys/class/power_supply/battery/temp#$T/batt#; s#/data/adb/xiaomi_charge_thermal#$T/data#g" $T/run_test.sh
echo "== sanity: 真实路径残留检查 =="
grep -n "xm_power\|xiaomi_charge\|power_supply" $T/run_test.sh || echo "(clean)"
touch $T/module.prop
printf '0\n' > $T/node
printf '400\n' > $T/batt
printf 'ENABLE=1\nFUSE_TEMP=480\nREARM_ENABLE=1\nREARM_TEMP=430\nREARM_HOLD=10\nREASSERT=1\n' > $T/data/config.conf
echo "== start =="
sh $T/run_test.sh >/dev/null 2>&1 &
P=$!
sleep 8;  echo "t1 (expect node=1)         node=$(cat $T/node 2>/dev/null)"
echo 490 > $T/batt
sleep 7;  echo "t2 (expect node=0, fuse)   node=$(cat $T/node 2>/dev/null)"
echo 420 > $T/batt
sleep 12; echo "t3 (expect node=1, re-arm) node=$(cat $T/node 2>/dev/null)"
echo 0 > $T/node
sleep 7;  echo "t4 (expect node=1, reassert) node=$(cat $T/node 2>/dev/null)"
kill $P 2>/dev/null; sleep 1; kill -9 $P 2>/dev/null
echo "== lingering: $(ps -A | grep '[r]un_test' | wc -l) =="
echo "== engine.log =="
cat $T/data/engine.log 2>/dev/null
echo "== done =="
