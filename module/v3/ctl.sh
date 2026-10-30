#!/system/bin/sh
# xiaomi17_charge_thermal — 运行时调参 / 状态查询的命令入口（WebUI、终端、action.sh 共用）
# v3 起全部命令由守护二进制 xtcd 实现，本脚本只负责转发：`sh ctl.sh <命令> ...` 等于 `xtcd ctl <命令> ...`。
# 环境变量 XTC_DATA、XTC_MODDIR、XTC_SYSROOT 原样传给 xtcd（离线测试用它们指向临时目录）。
MODDIR=${XTC_MODDIR:-$(dirname "$0")}
if [ ! -x "$MODDIR/xtcd" ]; then
  echo "xtcd 不存在或不可执行: $MODDIR/xtcd" >&2
  exit 1
fi
XTC_MODDIR="$MODDIR" exec "$MODDIR/xtcd" ctl "$@"
