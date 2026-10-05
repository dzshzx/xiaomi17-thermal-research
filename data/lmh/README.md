# LMH（硬件频率限制器）证据

对应文档：`docs/lmh-hardware-limit.md`。

| 文件 | 内容 |
|---|---|
| `lmh0.txt` | `/sys/kernel/lmh_stats_0/`（cpu-cluster0）：当前 `dcvsh_freq_limit` + 完整驻留直方图 |
| `lmh6.txt` | `/sys/kernel/lmh_stats_6/`（cpu-cluster1）：同上 |
| `trigger_8threads_cool.txt` | **触发机制定性**：凉温度（33.8→35.9°C）下跑 8 线程，LMH 仍在 2 秒内介入并降 16-18%；同温度 2 线程则完全不限 → 证明是负载/电流驱动而非热驱动 |

驻留表是**累计**的：每一行 = LMH 曾经施加过的限值、驻留时长（Residency）与次数（Count）。
它是"哪些上限是硬件施加的"最直接的名册 —— 实测观测到的每一个值都能在其中找到。
