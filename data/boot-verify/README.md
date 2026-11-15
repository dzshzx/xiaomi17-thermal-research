# 开机自启验证（v2 shell 守护，2026-10-05）

两次真机重启的自启捕获日志。由此发现并修复的两个缺陷（陈旧锁 PID 复用、votable 路径每次开机随机化）见 CHANGELOG v2.0.7，现行做法是 `module/v3/daemon/internal/engine/startup.go` 的陈旧锁接管与 `internal/nodes/discover.go` 的 glob 发现。

| 文件 | 内容 |
|---|---|
| `selfstart_capture.log` | boot_index 352→353（修复前版本）：`/data/adb/service.d/` 临时捕获脚本（验证后已删除）在 t+0/15/30/60/120/180 秒采样，Eta 未运行也能留下时间线 |
| `selfstart_capture_v2.0.7.log` | boot_index 353→354（v2.0.7）：验证两项修复 |

读法：

- 第二次重启守护 13:53:29 启动，13:53:35 记 `vote=MISSING`，13:54:11 主循环重试才发现 votable，13:54:22 限流生效：台账挂载晚于守护约 36 秒。
- 第二份日志只输出到 t+60s，后三个采样点因开机负载写入不完整；关键事件都在 t+60s 之前。
- 两次开机之间冷却设备编号（32/33→30/31→31/33）、`quiet_therm` 的 zone（81→82→81）与 votable 两段目录名都变了。
