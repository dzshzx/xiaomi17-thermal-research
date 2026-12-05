#!/system/bin/sh
MODDIR=${MODDIR:-$(dirname "$0")}
sh "$MODDIR/ctl.sh" status 2>&1
