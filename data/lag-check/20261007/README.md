# 日常操作掉帧排查（2026-10-07 18:16–18:19）

用户反映装配置层候选后偶有卡顿。本组在 tjlayer 候选、dynamic_tj=105000、配置层仍保留原厂 GPU 段（v2.0.9 的 GPU_STOCK_OFF 尚未实现）时采集，用户正常操作（Eta、微信等前台切换），无人为负载。

## 采集

- `fast.csv`：约 0.5 秒一行，338 行。CPU 两簇/GPU/NSP 传感器最高值、cpu_therm 等板温、两簇 scaling_max（QoS 聚合）与当前频率、LMH 上报上限（lmh0/lmh6）、gpuclk 与忙度、各冷却设备 state、电池电流电压。
- `events.log`：前台应用切换、每 5 秒的 dynamic_tj/sconfig/硬件 trip/GPU 上限快照，以及传感器超过 55°C 的 WARN 行。
- `snapshots.txt`：起止状态；`meta.txt`：采样周期与传感器分组；`cycles.txt`：simpleperf 各核 cycles 计数。
- `dmesg_tail.txt`、`dmesg_mark.txt`：结束时内核日志尾部与起始标记。
- 采集脚本未保留；设备原始目录 SHA-256 见 `device-artifacts.sha256`。

## 结论

1. **模块的 CPU/GPU 请求全程满上限**，没有持续降频。scaling_max 低于硬件最高档的 77 行（Prime）来自其他 QoS 客户（含 MSM 4185600 请求），不是模块曲线。
2. **冷启动应用时芯片冲到 105°C，LMH 短暂压大核**：1533.8–1541.8 秒间 lmh6 共 14 个样本低于 4608000，最低 3129600（1538.19 秒，c0 105.1°C、c1 103.8°C），约 2 秒恢复。这是 105°C 阈值下的硬件自保护，不受模块控制。
3. **原厂 GPU 限频段周期性压低 GPU**：`cd_gpu` 出现 11 个非零样本（state 4 与 11，对应 902/422MHz），首次在 1523.07 秒；events.log 1537.00 秒切到微信（sconfig=7）时 gmax=902000000。来源是原厂 CLASS0-MONITOR-GPU 段每秒改写同一冷却设备，模块约 2.5 秒后改回。此结论促成 v2.0.9 的 GPU_STOCK_OFF（移除专用 GPU 段），验证见 `data/releases/v2.0.9/`。
