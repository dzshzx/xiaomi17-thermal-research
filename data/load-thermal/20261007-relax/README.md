# 2026-10-07 CPU热阈值放松对照：dynTj与cpu-hw-trip直写

时间为Asia/Shanghai（UTC+08:00），采集于01:12–01:48。结论与解释见[LMH真机对照](../../../docs/lmh-device-trials.md)“热阈值放松与dynTj传播链”一节。前一组95/90/85对照见[20261007](../20261007/README.md)。

## 条件

- 全程未接USB，模块v2.0.8为ARMED，运行曲线不限两簇上限，sconfig=0（normal）。各步开始时电池37.8–42.9°C。
- 每步3秒前置、20秒负载、10秒后置；步前等待两簇CPU传感器低于62°C且电池低于43°C（最长150/180秒）。
- 负载：`spin`为绑CPU7的shell空循环；`sha`为绑CPU6、7的`sha256sum /dev/zero`。
- 两轮写入方式：
  - dyntj轮（设备目录`load-thermal-20261007c`）：以10Hz保持`thermal_message/dynamic_tj`为97000、100000、103000或105000，由mi_thermald传播到各trip。
  - hwtrip轮（设备目录`load-thermal-20261007d`）：直接写`cpu-hw-trip-0/1`的`trip_point_0_temp`为100000、103000或105000，`dynamic_tj`保持95000；整轮同时运行kprobe。
- 两轮都按“基线、各档交错、基线复测”排序，以分散机身累积升温。
- 中止条件：电池45°C、USB接入，或任一CPU传感器达到目标+2°C（上限106°C）。

## 文件

| 文件 | 内容 |
|---|---|
| `summary-dyntj.json`、`summary-hwtrip.json` | 每步分析：稳态温度、主导传感器、负载期峰值传感器、≥105°C样本数、三个时间窗的请求/LMH上报/PMU时钟 |
| `steps.csv` | 两轮共22步的一行摘要 |
| `matrix-dyntj.log`、`matrix-hwtrip.log` | 步序、恢复目标、降温等待与完成记录 |
| `steps-dyntj/`、`steps-hwtrip/` | 每步`meta.txt`与写入/改回/恢复记录`hold.log` |
| `kprobe-write-test.txt` | 单次写dynTj后的kprobe：sysfs store、mi_thermald的17次trip写入及SCMI setter返回 |
| `kprobe-toggle.txt` | 8次交替写入dynTj，含mi_thermald自行改回及其传播 |
| `kprobe-direct-trip.txt` | 直写cpu-hw-trip 12秒，期间无其他写入者 |
| `kprobe-hwtrip-run.txt` | hwtrip轮全程kprobe |
| `trip-snapshot-dyntj95.txt` | dynTj为95000时全部thermal zone的trip点快照 |
| `device-artifacts-dyntj.sha256`、`device-artifacts-hwtrip.sha256` | 设备端完整原始数据的SHA-256 |
| `SHA256SUMS.txt` | 本目录文件校验 |

## 已知问题

- dyntj轮的`d100-sha`、`d105-sha`两步，写入dynTj后多次出现cpu-hw-trip-1仍读回95000（`hold.log`记录的21次和18次重写中，分别有11次和10次读回`trip1=95000`）。这两步实际阈值在95000与目标值之间切换，稳态温度与基线相同，不能作为100/105°C的数据点。原因见文档的传播链分析；hwtrip轮改用直写，每步只写一次。
- hwtrip轮`h105-sha`中，未加载的第0簇传感器cpu-0-4-1在负载期间有30个样本达到105°C以上，峰值106.2°C（7.18秒、10.39秒各一个约25ms样本），超过本组设定的106°C中止线而未中止：安全检查当时为10Hz，采样器为约40Hz。脚本已改为40Hz检查。
- 机身累积升温明显：hwtrip轮sha基线首末两次PMU时钟为3.16和2.91GHz，前一组同类基线为3.86GHz。跨轮只比较量级，档位间比较以同轮首末基线均值为参照。

## 保留在设备上的原始数据

- `/data/local/tmp/thermal_work/load-thermal-20261007c/`（34MB）与`/data/local/tmp/thermal_work/load-thermal-20261007d/`（30MB）：完整`fast.csv`、`trace.txt`、`cycles.txt`，不入库。
