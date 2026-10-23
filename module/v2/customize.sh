#!/system/bin/sh
# KernelSU / Magisk 模块安装钩子：准备数据目录、保留已有配置、设置权限
DATA=/data/adb/xiaomi_charge_thermal
mkdir -p "$DATA" 2>/dev/null
if [ ! -f "$DATA/config.conf" ]; then
  cp "$MODPATH/config.default.conf" "$DATA/config.conf" 2>/dev/null
  echo "- 已写入默认配置"
else
  echo "- 检测到已有配置，保留不动"
fi
# 清理历史版本遗留文件（跨版本升级时兜底）
if [ -f "$MODPATH/clean.sh" ]; then
  OUT=$(sh "$MODPATH/clean.sh" "$MODPATH" 2>/dev/null)
  [ -n "$OUT" ] && echo "- $OUT"
fi
chmod 755 "$MODPATH/run.sh" "$MODPATH/ctl.sh" "$MODPATH/clean.sh" "$MODPATH/service.sh" "$MODPATH/action.sh" "$MODPATH/uninstall.sh" 2>/dev/null
chmod 644 "$MODPATH/module.prop" "$MODPATH/config.default.conf" "$MODPATH/webroot/index.html" "$MODPATH/webroot/style.css" "$MODPATH/webroot/pure.js" "$MODPATH/webroot/app.js" "$MODPATH/webroot/ui.js" "$MODPATH/system.prop" 2>/dev/null
echo "- Xiaomi 17 温控模块文件已就位"
