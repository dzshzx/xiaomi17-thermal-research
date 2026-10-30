#!/system/bin/sh
# xiaomi17_charge_thermal — late_start service 入口（KernelSU/Magisk 开机调用）
#
# 职责单一：用 setsid 拉起 Go 守护 xtcd。是否重复启动由 xtcd 自己的 mkdir 原子锁判定。
export PATH="/data/adb/ksu/bin:/data/adb/magisk:/system/bin:$PATH"

MODDIR=$(dirname "$0")
DATA=${XTC_DATA:-/data/adb/xiaomi_charge_thermal}
mkdir -p "$DATA" 2>/dev/null

[ -x "$MODDIR/xtcd" ] || exit 0

if command -v setsid >/dev/null 2>&1; then
  setsid "$MODDIR/xtcd" >/dev/null 2>&1 < /dev/null &
else
  "$MODDIR/xtcd" >/dev/null 2>&1 < /dev/null &
fi
exit 0
