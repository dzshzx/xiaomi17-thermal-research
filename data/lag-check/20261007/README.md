# 日常操作掉帧排查（2026-10-07 18:16–18:19）

结论见 [lmh-hardware-limit.md](../../../docs/lmh-hardware-limit.md)「仍成立的设备事实」与 [gpu-thermal.md](../../../docs/gpu-thermal.md)「共享节点复核」。采集条件：模块 v2.0.9 前的配置层候选、dynamic_tj=105000，配置层仍保留原厂 GPU 段（`GPU_STOCK_OFF` 尚未实现）；用户正常操作（Eta、微信等前台切换），无人为负载。

## 文件

- `fast.csv`：约 0.5 秒一行，338 行。CPU 两簇/GPU/NSP 传感器最高值、cpu_therm 等板温、两簇 scaling_max（QoS 聚合）与当前频率、LMH 上报上限（lmh0/lmh6）、gpuclk 与忙度、各冷却设备 state、电池电流电压。
- `events.log`：前台应用切换、每 5 秒的 dynamic_tj/sconfig/硬件 trip/GPU 上限快照，以及传感器超过 55°C 的 WARN 行。
- `snapshots.txt`：起止状态；`meta.txt`：采样周期与传感器分组；`cycles.txt`：simpleperf 各核 cycles 计数。
- `dmesg_tail.txt`、`dmesg_mark.txt`：结束时内核日志尾部与起始标记。
- 采集脚本未保留；设备原始目录 SHA-256 见 `device-artifacts.sha256`。

LMH 短压在 1533.8–1541.8 秒（uptime），GPU 冷却设备首次被原厂段改写在 1523.07 秒。
