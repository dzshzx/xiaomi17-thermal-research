# 配置层补充真机验收（2026-10-07 20:09 起）

候选 `xiaomi17_charge_thermal_v2.0.9_tripfix-5f1f8d63.zip`（SHA-256 `7cb6fe71da82923979348d13389d98cd6c10eec6d18284d31ac8b37c3c2fdc9c`，v2 shell 守护）原地部署，在 v2.0.9 基础上加入 17 个降频点的读回与改正。现场配置当时为 TJ_GUARD=110000、FUSE_TEMP=485、CHARGE_HYST=20。三项功能在 v3 的实现与测试见 `module/v3/daemon/internal/layer/`（`tj.go` 的 trip mismatch、`sync.go` 的 `skip:odm_mismatch`）。

| 文件 | 内容 |
|---|---|
| `trip-inject.txt` | 手动把 cpu-hw-trip-1 写成 100000 模拟固件拒绝，守护不一致满 6 秒后直写回 105000 的注入与读回记录（手机在充电） |
| `odm-mismatch-run.txt`、`odm_mismatch_test.sh` | 把模块 nogpu 清单第一行的原厂哈希改成全 0、等效 ROM 升级后重启守护的完整输出与脚本：撤下 105 个文件并跳过，清单恢复后重新应用 |
| `engine-excerpt.txt` | 20:09–20:13 守护日志中与配置层、降频温度有关的行 |
| `fuse_swap_test.sh`、`fuse-swap-test.log` | 电池保险丝换载荷测试脚本与逐秒记录：20:24 拔线、电池 46.6°C 时临时把 FUSE_TEMP 设为 440 触发，之后改 REARM 参数换回；配置前后 SHA-256 均为 `4990bb43…` |
| `fuse_swap_watch.sh`、`fuse-swap-watch.log` | 状态变化观察脚本与记录 |

保险丝触发到阈值回 95000 约 15 秒、期间 state.txt 不刷新，是 v2 换载荷阻塞的表现；v3 的实测见 [safety-audit.md](../../../docs/safety-audit.md)「v3.0.0发布验收」。
