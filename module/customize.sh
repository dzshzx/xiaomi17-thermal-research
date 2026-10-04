#!/system/bin/sh
# xiaomi17_charge_thermal — 安装脚本（KernelSU）
# 校验设备；初始化配置目录。
SKIPUNZIP=0

device="$(getprop ro.product.device)"
case "$device" in
  pudding) ;;
  *)
    echo "! 仅支持 Xiaomi 17 (pudding)，当前设备：$device"
    exit 1
    ;;
esac

DATA=/data/adb/xiaomi_charge_thermal
mkdir -p "$DATA" 2>/dev/null

if [ ! -f "$DATA/config.conf" ] && [ -f "$MODPATH/config.default.conf" ]; then
  cp -f "$MODPATH/config.default.conf" "$DATA/config.conf"
fi

echo "- 设备校验通过：$device"
echo "- 配置目录：$DATA（已写入默认配置，可编辑；修改后重启生效）"
echo "- 本模块移除有线充电温度限流；双保险丝兜底（电池 48.0°C / CP die 85.0°C）"
echo "- 重启后生效；卸载或重启可恢复原状"
