# 2026-10-07 CPU负载阶梯、固定频率与dynTj对照

时间为Asia/Shanghai（UTC+08:00），主数据采集于00:49–00:57（uptime 87250–87766）。结论与解释见[LMH真机对照](../../../docs/lmh-device-trials.md)“负载阶梯、固定频率与dynTj真机对照”一节。

## 条件

- 主数据（`summary.json`、`steps.csv`）全程未接USB，各步开始时电池38.1–41.9°C，模块v2.0.8为ARMED，运行曲线不限两簇上限。
- 每步3秒前置、20秒负载、10秒后置；步前等待两簇CPU传感器低于62°C且电池低于43°C。
- 负载：`spin`为绑核shell空循环，IPC约6.6；`sha`为绑核`sha256sum /dev/zero`，IPC约1.65。
- 采样：约40Hz读两簇全部CPU/LLC传感器、LMH上报、policy上下限与当前请求、dynTj；ftrace独立实例记录`thermal_hw_freq_limit`、`cpu_frequency_limits`、`cpu_frequency`；`simpleperf stat --interval 100`记录每核cpu-cycles与instructions。采样进程绑定CPU5。
- 写入：实验2按步把policy6的min=max固定为目标频率，负载结束即释放；实验3在整步内以10Hz检查并保持dynTj。两类写入在步结束时恢复，最终读回见`restore-note.txt`。

## 文件

| 文件 | 内容 |
|---|---|
| `summary.json` | 12步分析结果：稳态温度、主导传感器、LMH首次下降、三个时间窗的请求/上报/PMU时钟/IPC |
| `steps.csv` | 每步一行的摘要，后8秒窗口与负载开始0.2–1.2秒窗口 |
| `onset-fixed3130.csv` | 固定3.13GHz单核空循环的100ms序列，含限频开始前后 |
| `round1-summary.json` | 同日首轮5步（充电中开始，后段模块电池保险丝跳闸），只作方法校准参考 |
| `matrix.log` | 主数据的步序、降温等待与完成记录 |
| `steps/<label>/meta.txt` | 每步起止uptime、写入目标、开始与结束读回、模块状态快照 |
| `steps/<label>/hold.log` | 实验2/3的写入、被改回后重写及恢复记录 |
| `restore-note.txt` | 实验后恢复的更正记录 |
| `device-artifacts-b.sha256`、`device-artifacts-round1.sha256` | 设备端完整原始数据的SHA-256 |
| `SHA256SUMS.txt` | 本目录文件校验 |

## 计量口径

- PMU时钟：每100ms区间cpu-cycles差除以区间时长，只取完全落在窗口内的区间。凉态与固定频率未限频时，PMU时钟与请求之比为0.99–1.00。
- 请求：ftrace `cpu_frequency`在窗口内的时间加权平均。`scaling_cur_freq`和`cpuinfo_cur_freq`在本机都读回该请求值，不是硬件实测时钟。
- LMH上报：ftrace `thermal_hw_freq_limit`的时间加权平均，窗口前无事件时按不限（4608000kHz）计。
- 稳态温度取负载最后8秒的中位数与90分位；主导传感器为该窗口中位数最高者。

## 已知问题

- 恢复逻辑把`scaling_min_freq`读回值当作本工具的原请求。该节点读回的是全部QoS客户的聚合值，第4步开始时读到其他客户临时抬高的1017600，结束后把它写回为本工具的请求。已人工改回883200并核实无其他min客户；脚本已改为在整组开始前一次性捕获恢复目标。
- 机身温度随步数累积，电池从38.1°C升至41.9°C；首末两次相同基线（`e1-p7-spin`、`e1r-p7-spin`）的稳态PMU时钟分别为2.99和2.62GHz，跨步比较要考虑该漂移。
- mi_thermald会把dynTj改回95000；`hold.log`记录了每次被改回后的重写，`summary.json`给出负载期间读回为目标值的比例。

## 保留在设备上的原始数据

- `/data/local/tmp/thermal_work/load-thermal-20261007b/`：主数据，含完整`fast.csv`、`trace.txt`、`cycles.txt`，约48MB，不入库。
- `/data/local/tmp/thermal_work/load-thermal-20261007/`：首轮数据，约19MB。
