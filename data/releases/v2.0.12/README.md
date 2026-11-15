# v2.0.12 发布与验收证据（2026-10-08）

正式资产 `xiaomi17_charge_thermal_v2.0.12.zip`（SHA-256 `3630a5325947cf8b1ebcd2e8939666b3eb8a955ce376308940bf05352013a61b`，与 GitHub Release 的 digest 相同），tag v2.0.12 → 17e858b。变更见 CHANGELOG v2.0.12。v2 shell 守护，原地部署，未重启手机。

| 文件 | 内容 |
|---|---|
| `engine-excerpt.txt` | 11:38 候选启动、WebUI 验收两次热重载、11:55 正式包启动到 13:04 的守护日志 |
| `stale-observe/` | 状态更新间隔一小时只读观察（`scripts/stale_observe.sh` 的 summary、progress、gaps 及 SHA256SUMS）：11:39:47–12:42:03 每秒读 ts_epoch，3600 样本最大间隔 19 秒，超过 30 秒 0 次，是页面「状态过期」30 秒阈值的依据；只覆盖未充电、日常使用，跨越一次正式包部署重启 |
