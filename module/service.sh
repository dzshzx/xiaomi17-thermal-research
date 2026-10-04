#!/system/bin/sh
# xiaomi17_charge_thermal — late_start service 入口（KernelSU 调用）
export PATH="/data/adb/ksu/bin:/data/adb/magisk:/system/bin:$PATH"

MODDIR=$(dirname "$0")
DATA=/data/adb/xiaomi_charge_thermal
mkdir -p "$DATA" 2>/dev/null

[ -f "$MODDIR/run.sh" ] || exit 0

# 防双实例：已有 run.sh 存活则直接退出
pid=$(cat "$DATA/engine.pid" 2>/dev/null)
if [ -n "$pid" ] && [ -r "/proc/$pid/cmdline" ]; then
  if tr '\0' ' ' < "/proc/$pid/cmdline" 2>/dev/null | grep -q 'run.sh'; then
    exit 0
  fi
fi

# 后台启动守护（尽量脱离会话）
if command -v setsid >/dev/null 2>&1; then
  setsid /system/bin/sh "$MODDIR/run.sh" >/dev/null 2>&1 < /dev/null &
else
  /system/bin/sh "$MODDIR/run.sh" >/dev/null 2>&1 < /dev/null &
fi
