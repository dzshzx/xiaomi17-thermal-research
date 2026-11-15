# v2.0.11 发布与验收证据（2026-10-07）

正式资产 `xiaomi17_charge_thermal_v2.0.11.zip`（SHA-256 `99948891254361fc1e9a2e150048baf7d012f42c2e7acc0b59d80efb5528b8c6`，与 GitHub Release 的 digest 相同），tag v2.0.11 → cc3c08f。变更见 CHANGELOG v2.0.11。验收先在只差 module.prop 的候选 `v2.0.10_issue1-991bead4` 上做，再原地部署正式包（v2 shell 守护，未重启手机）。

| 文件 | 内容 |
|---|---|
| `engine-excerpt.txt` | 22:12 候选部署后守护启动到 WebUI 验收结束的日志：配置层直接认领系统目录中既有的 105 个文件，dynamic_tj 与 17 个降频点 105000 |
