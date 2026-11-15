# CPU 降频点写入返回 -13 的来源（2026-10-07）

结论（-13 是 CPUCP 固件经 SCMI 拒绝，SCMI 错误码映射，对模块的影响）见 [lmh-device-trials.md](../../../docs/lmh-device-trials.md)「配置层持有dynTj与-13来源」；模块的 17 个降频点读回与 6 秒后直写在 `module/v3/daemon/internal/layer/tj.go`。参考源码为 `references/lmh-mechanism/qti_dynamic_hw_trip.c`。

| 文件 | 内容 |
|---|---|
| `set_trip_temp.objdump.txt` | 设备 `qti_dynamic_hw_trip.ko` 中 `qcom_dynamic_hw_set_trip_temp` 反汇编（含重定位） |
| `ko.sha256` | 该模块文件的 SHA-256 |
| `eacces-kprobe-excerpt.txt` | 从 `data/trip-guard/20261007/` kprobe 记录中截取的 -13 事件及前后各 3 行 |

摘录里的三组 -13：退出相机后守护重写 105000（两簇，0.70 秒后同值重写成功）；双方每约 2 秒互写的第 23 轮里 mi_thermald 写第二个簇；打开相机瞬间（CPU 传感器 104.7°C）观察脚本中止恢复写 95000。另一次在开机约 64 秒、芯片 107.4°C 时由 mi_thermald 写 95000/96000 返回 -13，dmesg 已轮转，只有会话记录，不在摘录里。
