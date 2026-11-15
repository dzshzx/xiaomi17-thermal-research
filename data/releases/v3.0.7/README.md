# v3.0.7 发布（2026-11-13）

WebUI 重写（ColorOS 风格三页、无障碍节点）与两个页面自动化工具，变更与候选验证见 CHANGELOG v3.0.7。正式资产 `xiaomi17_charge_thermal_v3.0.7.zip`（447 条，SHA-256 `e64ba0b3c469baacc15c68b7dbe78b3acc7582e8cd2bea68352d5a088eb19549`，与 GitHub Release 的 digest 相同），tag v3.0.7 → eefb0ee；经手机 Debian 进 Android 一侧原地部署，未重启手机。

## 与已验收候选的关系

候选 `xiaomi17_charge_thermal_v3.0.6_webui-coui-b5fb243.zip`（SHA-256 `c2f8d548fb58650b1de6047a1446f3a130631ee1285f537c0a2ade2fd5b0be7f`）经用户确认原地部署后，在带状态栏的后台虚拟屏上复核。正式 ZIP 与候选文件集合相同，只有 `module.prop`（版本号）与 `xtcd`（写进二进制的提交号）不同；`git diff b5fb243 v3.0.7 -- module/v3` 只有 `module.prop`。

## 未验

- 正式包部署后页面没有重新验收：与候选相比页面文件逐字节相同。
- 预设、添加与删除档位、降温缓冲、过热交还的保存只在离线模拟页上走过；真实页面上走过的保存是开关、充电曲线一档、CPU 与 GPU 曲线各一档、电池与芯片保护的对话框。
- 虚拟屏上底部手势条不占位、状态栏图标是浅色，这两处观感只能在用户自己的屏幕上看；用户本人还没有回报确认。
