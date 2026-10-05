# GPU 侧证据（阶段 2）

对应文档：`docs/gpu-thermal.md`。

| 文件 | 内容 |
|---|---|
| `runA2_20workers_cap1200.log/.csv` | 20 路合成 + 3 路编码，上限放开 1200MHz，体感 39.7°C。**峰值/众数 826MHz** —— 负载想要 826 |
| `runA_cap1200_body397.log/.csv` | 先做的 8 路负载，上限放开 1200MHz，峰值仅 382MHz —— 负载量不足 |
| `runB_cap578_body436.log/.csv` | 20 路负载，上限 578MHz，但起始体感已被上一轮抬到 43.6°C，峰值 382MHz（**被温度污染，不作对照**） |
| `step_test.txt` | 单次负载内改上限的阶梯实验（0/8/0/11），45°C 下上限全程不 binding |
| `nowriteback_60s.log` | 写宽上限后 60 秒观察：`cur_state` 稳定、**mi_thermald 未回写**（体感 35.9 -> 36.4°C） |

约定：工具输出见 `scripts/gpu_load.sh`；设备端产物在 `/data/local/tmp/thermal_work/gpu/`。
