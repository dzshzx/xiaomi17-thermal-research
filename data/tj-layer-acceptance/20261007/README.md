# 配置层补充真机验收（2026-10-07 20:09 起）

候选 `xiaomi17_charge_thermal_v2.0.9_tripfix-5f1f8d63.zip`（SHA-256 `7cb6fe71da82923979348d13389d98cd6c10eec6d18284d31ac8b37c3c2fdc9c`）原地部署，在 v2.0.9 基础上加入 17 个降频点的读回与改正。用户现场配置当时为 TJ_GUARD=110000、FUSE_TEMP=485、CHARGE_HYST=20，手机在充电。

## 1. 降频点停在旧值时自动改正（`trip-inject.txt`）

手动把 cpu-hw-trip-1 的 trip_point_0_temp 写成 100000，模拟固件拒绝 mi_thermald 下发（-13，来源见 [tj-eacces](../../tj-eacces/20261007/README.md)）。state.txt 立即报 `trip_bad=1`，守护在不一致满 6 秒时直写回 105000，`trip_fixes=1`，日志 `tj: trip mismatch 1 (want 105000): fixed 1 failed 0`，之后 30 秒保持一致。直写失败后的退避路径只有离线测试覆盖。

## 2. ROM 升级后原厂配置不符时自动退出（`odm-mismatch-run.txt`、`odm_mismatch_test.sh`）

不能改 /odm，因此把模块目录 nogpu 清单第一行的原厂哈希改成全 0，等效于 ROM 升级后 `thermal-4k.conf` 变化，重启守护：

| 阶段 | 结果 |
|---|---|
| 修改前 | active/nogpu，105 个文件，dynamic_tj 与 CPU/GPU 降频点 105000，解密配置无 MONITOR-GPU/dynamic_ttj |
| 哈希不符 | 日志 `layer: reverted 105 files`、`skip:odm_mismatch odm: thermal-4k.conf`；配置目录 0 个文件，mi_thermald 重启（PID 20458→25917），dynamic_tj 与降频点回 95000，tj_state=off，解密配置恢复 MONITOR-GPU 与 dynamic_ttj |
| 清单恢复 | `layer: applied 105 files (nogpu)`，回到 active 与 105000 |

## 3. 电池过热期间换回保留 GPU 段载荷（`fuse-swap-test.log`、`fuse-swap-watch.log`、`fuse_swap_test.sh`）

用户同意后于 20:24 拔线状态下进行，电池 46.6°C。脚本先备份配置，再临时改值，结束时原样恢复（SHA-256 前后均为 `4990bb43…`，逐字节一致）：

| 时间 | 操作/事件 | 结果 |
|---|---|---|
| 20:24:47 | FUSE_TEMP 临时设为 440 | 20:24:48 `fuse trip: batt 466>=440`：CPU 曲线撤销、GPU 曲线撤销、充电回原厂 |
| 20:25:03 | 配置层换载荷 | `active/nogpu -> active/base`，mi_thermald 重启，解密配置出现 MONITOR-GPU；dynamic_tj 与 17 个降频点回 95000（tj_state=fuse）；GPU 冷却设备随即被原厂段写到 11/4 档 |
| 20:25:34 | FUSE_TEMP 恢复 485，REARM_TEMP 临时 480、REARM_HOLD 20 | 20:26:14 `re-arm: src=batt` |
| 20:26:29 | 配置层换回 | `active/base -> active/nogpu`，dynamic_tj 与降频点回 105000，GPU 冷却设备回 0 |
| 20:26:36 | 配置原样恢复 | 20:26:41 重载，REARM_TEMP=430、REARM_HOLD=120 |

时序观察：保险丝触发到换载荷、阈值回 95000 之间约 15 秒，这段时间由复制文件和等待 mi_thermald 重启占用；CPU/GPU 曲线撤销与充电回原厂在触发当轮完成。期间 state.txt 不刷新（守护在等待 mi_thermald）。

## 文件

| 文件 | 内容 |
|---|---|
| `trip-inject.txt` | 注入与读回记录 |
| `odm-mismatch-run.txt`、`odm_mismatch_test.sh` | 哈希不符模拟的完整输出与脚本 |
| `engine-excerpt.txt` | 20:09–20:13 守护日志中与配置层、降频温度有关的行 |
| `fuse_swap_test.sh`、`fuse-swap-test.log` | 电池保险丝换载荷测试脚本与逐秒记录 |
| `fuse_swap_watch.sh`、`fuse-swap-watch.log` | 状态变化观察脚本与记录 |
