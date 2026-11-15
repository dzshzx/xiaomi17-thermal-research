# 2026-10-07 cpu-hw-trip保持方案实测

时间为Asia/Shanghai（UTC+08:00），采集于02:12–02:29。结论见[LMH真机对照](../../../docs/lmh-device-trials.md)“cpu-hw-trip保持方案实测”一节。

## 条件

- 目标：cpu-hw-trip-0/1的`trip_point_0_temp`统一保持105000；`dynamic_tj`、GPU、NSP trip不写。全程未运行负载，模块ARMED；V2期间按用户操作熄屏/亮屏及插拔USB一次，并经用户同意用`setprop ctl.restart mi_thermald`重启一次（新进程PID 30203）。
- 工具：`scripts/trip_guard_observe.sh`（2Hz读回，异常退出也恢复原值）和`scripts/trip_kprobe.sh`（写路径kprobe；第二版起附加`trip_point_temp_show`与`thermal_dynamic_tj_show`读路径探针）。
- 三次运行：v1（02:12:38–02:17:16）发现被改立即重写，另含一次30秒静置测试；v2-abort104（02:19:26–02:19:42）退避6秒，中止线104°C，打开相机瞬间CPU传感器104.7°C触发中止；v2（02:21:09–02:28:50）退避6秒、10秒内再被改则加倍、最长64秒，中止线106°C。

## 文件

| 文件 | 内容 |
|---|---|
| `guard-v1-immediate.log`、`guard-v2-abort104.log`、`guard-v2-backoff.log` | 守护记录：场景上下文变化（dynTj、sconfig、亮屏、USB、mi_thermald PID）、覆写、重写、心跳 |
| `kprobe-writes-v1.txt`、`kprobe-writes-v2-abort104.txt`、`kprobe-writes-v2.txt` | 从完整kprobe记录中筛出的写事件：dynTj store、`thermal_zone_set_trip_temp`、`qcom_dynamic_hw_set_trip_temp`及返回值 |
| `kprobe-settle-30s.txt` | 30秒静置测试的完整kprobe记录 |
| `device-artifacts-*.sha256` | 设备端原始目录（含完整读写kprobe记录）的SHA-256 |
| `SHA256SUMS.txt` | 本目录文件校验 |

kprobe中的`<...>`是ftrace未缓存的进程名，按PID可与mi_thermald线程对应（4005、4211、30207为旧/新进程的工作线程）。原始目录在设备`/data/local/tmp/thermal_work/trip-guard-20261007-v1/`、`-v2-abort104/`、`-v2/`。
