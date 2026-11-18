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
chmod 755 "$MODPATH/xtcd" "$MODPATH/ctl.sh" "$MODPATH/service.sh" "$MODPATH/action.sh" "$MODPATH/uninstall.sh" 2>/dev/null
chmod 644 "$MODPATH/module.prop" "$MODPATH/config.default.conf" "$MODPATH"/webroot/*.html "$MODPATH"/webroot/*.css "$MODPATH"/webroot/*.js "$MODPATH/system.prop" 2>/dev/null
echo "- Xiaomi 17 温控模块文件已就位"
