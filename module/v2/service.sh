#!/system/bin/sh
# xiaomi17_charge_thermal — late_start service 入口（KernelSU/Magisk 开机调用）
#
# 职责单一：启动 run.sh。是否重复启动由 run.sh 自己的 mkdir 原子锁判定
# （早期版本在此处做 PIDF 预检查，但 PIDF 可能过时，且与锁的逻辑重复）。
export PATH="/data/adb/ksu/bin:/data/adb/magisk:/system/bin:$PATH"

MODDIR=$(dirname "$0")
DATA=${XTC_DATA:-/data/adb/xiaomi_charge_thermal}
mkdir -p "$DATA" 2>/dev/null

[ -f "$MODDIR/run.sh" ] || exit 0

if command -v setsid >/dev/null 2>&1; then
  setsid /system/bin/sh "$MODDIR/run.sh" >/dev/null 2>&1 < /dev/null &
else
  /system/bin/sh "$MODDIR/run.sh" >/dev/null 2>&1 < /dev/null &
fi
exit 0
