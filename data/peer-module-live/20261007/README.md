# 2026-10-07 定制温控v6.2安装后实测：danger模式、Scene共存与真实负载

时间为Asia/Shanghai（UTC+08:00），采集于11:53–15:48。结论见[社区研究对照](../../../docs/community-research.md)“S11：定制温控v6.2”一节中的“安装后实测”。

## 条件

- 用户已安装定制温控v6.2（与[静态分析](../../community-research/20261007-peer-module/README.md)同一ZIP，SHA-256 `c50bc533…6747`，各脚本与WebUI文件哈希一致），模式danger，`thermal_lock=1`。本项目模块xiaomi17_charge_thermal当时不在`/data/adb/modules`，只留配置目录。
- 全程未接USB。全部采集只读：负载步不使用FIXF/DYNTJ/HWTRIP，未写任何sysfs或配置。“卓越性能”、Scene模板切换均由用户在Scene内操作。
- mi_thermald在11:31启动后PID一直为3981，未重启。

## 观察

### danger模式的实际内容

- `/data/vendor/thermal/config`的98个文件与模块`pudding/danger`逐字节一致，全部`chattr +i`；`decrypt.txt`与danger版thermal-normal解密结果一致，即mi_thermald读取的是模块配置。
- 用模块自带`ecrypt`解密（只读副本）：97个conf中88个为空文件，其余9个normal类只含BAT_SOC、TEMP_AWARE与虚拟传感器段。与`/odm/etc`原厂thermal-normal相比，删除了SS-CPU0/6、SS-LMH_CPU6、MONITOR-GPU/NPU/BAT/BCL、SIC-BAT及MONITOR-DYNAMIC-TTJ等全部动作段。cool/pro/extreme三个模式仍保留MONITOR-DYNAMIC-TTJ（见`state-capture-1548.txt`）。
- 结果：`dynamic_tj=0`，cpu-hw-trip-0/1 温度回读105000（`trip_point_0_temp`缓存95000）。
- 同一时刻（11:5x）gpuss-0..10与nsphmx-0的trip2为95000，nsphmx-1..3的trip2为105000、trip1为95000（会话内只读输出转录，未单独存档）。即danger下CPU与GPU内核阈值来自不同来源：CPU回读105000，GPU降频点仍为95000。

### e轮：danger模式下的短负载（12:00–12:04，`load-thermal-20261007e`）

| 步 | 主核稳态 | 峰值 | 大核最终上限 | PMU时钟 |
|---|---|---|---|---|
| e-spin-a | 101.9°C | 102.7°C | 3.97GHz（LMH） | 3.67GHz |
| e-sha-a | 100.8°C | 101.1°C | 4.26GHz（LMH） | 4.11GHz |
| e-spin-b | 102.3°C | 102.7°C | 3.86GHz（LMH） | 3.63GHz |
| e-sha-b | 100.8°C | 103.9°C（cpu-0-4-1） | 4.26GHz（LMH） | 4.06GHz |

稳态与[阈值放松对照](../../load-thermal/20261007-relax/README.md)的h105（102.3–102.7°C）同一量级，高于95°C基线（约91°C）。无≥105°C样本，无中止，前后trip与mi_thermald不变。电池31–33°C，较h105轮低约8–10°C，频率不可跨轮直接比较。

### Scene“卓越性能”开关（15:09–15:11）

- 开启后`dynamic_tj`读回1105105并被设为只读；mi_thermald把该值下发到15个gpuss/nsphmx区域的trip2（`thermal-zones-1509.txt`），这些trip绑定kgsl与cdsp_sw_hmx的step_wise降频。CPU两个trip下发失败（`ret=-34`，`dmesg-dyntj-transcribed.txt`），仍为105000。
- 关闭后`dynamic_tj`变为1095095（仍只读），15个trip2随之变为1095095，未恢复105000。CPU两个trip再次下发失败。
- Scene源码只读确认：开关执行daemon命令`extreme-perf`，状态判断读`/sys/kernel/thermal/ttj`（本机不存在）或`dynamic_tj`。具体写入值在混淆的原生daemon中，未直接取证。
- 截至15:48，状态未变（`state-capture-1548.txt`）。

### f轮：Scene HP模板（15:11–15:15，`load-thermal-20261007f`）

HP一般应用fast档的大核上限3648000。单核spin稳态102.7–103.1°C，LMH降到3.65GHz，PMU约3.22–3.24GHz；双核sha被Scene上限封顶在3.65GHz，稳态只有78–83°C，LMH未介入。电池35.5–38.5°C。

### g轮：Scene EP模板（15:18–15:22，`load-thermal-20261007g`）

EP的`powercfg.sh`与HP在thermal_message、msm_performance上的处理相同，fast档大核上限4070400，另有pedestal档（4396800/3033600）。单核spin稳态102.3–102.7°C（LMH 3.65–3.76GHz，PMU 3.32–3.42GHz）；双核sha稳态101.1°C，PMU约3.95–3.97GHz，Scene上限与LMH同时贴近。无≥105°C样本。电池38.4–40.6°C。

### 真实负载APP（15:36:15–15:44:41，`real-load-20261007`）

用户运行`com.ioncannon.cpuburn.gpugflops`，`scripts/real_load_observe.sh`以2Hz只读记录953行（`real-load/`，摘要`summary.json`，10秒分箱`bins-10s.csv`）。

- CPU+GPU同载段（约53–160秒）：GPU 1200MHz、占用99%、109–112°C；大核上限被LMH从约3.7GHz逐步降到2.0–3.1GHz，大核最高104.2°C。
- 纯GPU段（约223–385秒）：GPU 1200MHz持续约2.7分钟，108–112°C；大核不受限（4.07GHz）。
- 纯CPU段（约391–500秒）：小核最高105.8°C（6个样本≥105°C），小核被LMH压到约2.9–3.0GHz，大核约3.13GHz。
- 本段开始前GPU/NPU trip2已被“卓越性能”遗留值1095095推高，因此GPU无降频反映的是该状态，不是danger单独的行为。
- 全程kgsl、gpu、cdsp_sw_hmx、cpu-cluster0/1冷却设备state均为0；GPU≥105°C样本496个、≥110°C样本271个，最高112.1°C。
- 电池37.2→52.7°C（内核batt_thermal最后一条54.6°C），quiet_therm最高54.9°C，显示屏47.4°C，电量58→52%。
- `dynamic_tj`、cpu-hw-trip、GPU/NSP trip、mi_thermald、温控模式全程未变；Scene只随前台应用改CPU上限，回到桌面后恢复4070400。

## 文件

| 文件 | 内容 |
|---|---|
| `steps.csv` | e/f/g三轮共12步的一行摘要 |
| `summary-e-danger.json`、`summary-f-scene-hp.json`、`summary-g-scene-ep.json` | `load_thermal_analyze.py`对各轮的完整输出 |
| `matrix-*.log`、`trip-snapshot-*.txt` | 步序、降温等待，及每轮前后的dynTj/trip/上限/进程快照 |
| `steps/*/meta.txt` | 每步条件与中止记录（已去除模块state.txt的嵌入行） |
| `real-load/` | 真实负载的快照、事件、元数据、dmesg尾部、`summary.json`与`bins-10s.csv` |
| `thermal-zones-1509.txt` | “卓越性能”开启时gpuss/nsphmx/cpu-hw-trip的trip与cdev绑定 |
| `dmesg-dyntj-transcribed.txt` | 两次dyntj下发失败的内核行（环形缓冲已轮转，为会话内转录） |
| `state-capture-1548.txt` | 模块与Scene文件哈希、配置一致性、各模式段名、当前dynTj/trip/bind挂载 |
| `device-artifacts-*.sha256` | 设备端完整原始数据的SHA-256 |
| `SHA256SUMS.txt` | 本目录文件校验 |

## 保留在设备上的原始数据

- `/data/local/tmp/thermal_work/load-thermal-20261007e|f|g/`：完整`fast.csv`、`trace.txt`、`cycles.txt`。
- `/data/local/tmp/thermal_work/real-load-20261007/`：完整`fast.csv`、`cycles.txt`。
- `/data/local/tmp/eta/eclipse-check-20261007/`：danger、各模式与odm thermal-normal的解密副本（第三方配置派生内容，不入库）。

## 未覆盖

- “卓越性能”写入1105105/1095095的具体代码位置，以及重启或切换其他模式能否恢复105000。
- 充电、长时间游戏与Scene游戏档（pedestal 4396800）下的行为。
