# 2026-10-07 cpu-hw-trip保持方案实测

时间为Asia/Shanghai（UTC+08:00），采集于02:12–02:29。结论见[LMH真机对照](../../../docs/lmh-device-trials.md)“cpu-hw-trip保持方案实测”一节。

## 条件

- 目标：cpu-hw-trip-0/1的`trip_point_0_temp`统一保持105000；`dynamic_tj`、GPU、NSP trip不写。
- 工具：`scripts/trip_guard_observe.sh`（2Hz读回，异常退出也恢复原值）和`scripts/trip_kprobe.sh`（写路径kprobe；第二版起附加`trip_point_temp_show`与`thermal_dynamic_tj_show`读路径探针）。
- 全程未运行负载，模块ARMED；V2期间按用户操作熄屏/亮屏及插拔USB一次。

## 三次运行

| 运行 | 重写策略 | 时长 | 操作与结果 |
|---|---|---|---|
| v1 | 发现被改立即重写 | 02:12:38–02:17:16 | 视频/normal场景互切无覆写；进相机无覆写；退出相机后mi_thermald与守护每约2秒互相改写，52次后手动停止 |
| v1 静置测试 | 不保持 | 30秒 | 单次直写105000后30秒内无其他写入（`kprobe-settle-30s.txt`） |
| v2-abort104 | 退避6秒 | 02:19:26–02:19:42 | 打开相机瞬间CPU传感器104.7°C，触及该次设定的104°C中止线，已恢复 |
| v2 | 退避6秒，10秒内再被改则加倍，最长64秒 | 02:21:09–02:28:50 | 中止线106°C。进相机无覆写；退出相机覆写1次，6秒后重写一次后稳定；`setprop ctl.restart mi_thermald`覆写1次，6秒后稳定；熄屏/亮屏、插入/拔出USB、sconfig 11→0均无覆写 |

## 文件

| 文件 | 内容 |
|---|---|
| `guard-v1-immediate.log`、`guard-v2-abort104.log`、`guard-v2-backoff.log` | 守护记录：场景上下文变化（dynTj、sconfig、亮屏、USB、mi_thermald PID）、覆写、重写、心跳 |
| `kprobe-writes-v1.txt`、`kprobe-writes-v2-abort104.txt`、`kprobe-writes-v2.txt` | 从完整kprobe记录中筛出的写事件：dynTj store、`thermal_zone_set_trip_temp`、`qcom_dynamic_hw_set_trip_temp`及返回值 |
| `kprobe-settle-30s.txt` | 30秒静置测试的完整kprobe记录 |
| `device-artifacts-*.sha256` | 设备端原始目录（含完整读写kprobe记录）的SHA-256 |
| `SHA256SUMS.txt` | 本目录文件校验 |

## 已知问题

- v1退出相机后，首次重写的两个`qcom_dynamic_hw_set_trip_temp`返回-13，0.7秒后的重写返回0。返回-13时mi_thermald正在同一时刻下发95000，原因未进一步定位。
- kprobe中的`<...>`是ftrace未缓存的进程名，按PID可与mi_thermald线程对应（4005、4211、30207为旧/新进程的工作线程）。
- 重启mi_thermald属于中断原厂温控数秒的操作，本组按用户同意执行一次；新进程PID 30203，已持续运行。

## 保留在设备上的原始数据

`/data/local/tmp/thermal_work/trip-guard-20261007-v1/`、`-v2-abort104/`、`-v2/`：完整kprobe（含读路径）与守护日志。
