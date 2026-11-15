# 基于开源源码的反证与推论

> 前提：本文只使用 **官方开源** 的部分。已在 `Xiaomi_Kernel_OpenSource@popsicle-w-oss`（`45705be1`，共 2370 文件）
> 与 `kernel_devicetree@popsicle-w-oss`（`6674824`）上核对。结论标注了证据等级。

## 当前结论速览

Android Common Kernel的SCMI CPUFreq源码与本机符号已对照；精确构建匹配和硬件控制律的边界见[lmh-mechanism.md](lmh-mechanism.md)。


- **开源边界**：内核 + 设备树开源，可反证数值与框架；`drivers/power/supply/mca` 是指向
  `vendor/xiaomi/proprietary/mca/driver/mca` 的**悬空符号链接**（仓库无 `vendor/`），
  故 mca_* 与 mi_thermal_interface 仅有二进制 `.ko`，**反汇编是唯一路径**。
- **freq_qos 结构**：`scaling_max_freq = min(所有 FREQ_QOS_MAX)`；冷却设备映射公式与预测校验成立。
- **正确模型是 min 聚合下的多持有者**（≥4 类）：mi_thermald / PERFLOCKSD /
  冷却设备驱动 / Scene `@cpu_freqs_max`（天花板，较凉才 binding）。


## 1. 开源边界：能反证什么、不能反证什么

| 对象 | 是否开源 | 说明 |
|---|---|---|
| 设备树数值（`wired_thermal`、JEITA 表） | | `qcom/pudding-charger-common.dtsi`，已逐项核对 150/150 |
| 内核对框架：thermal core、cooling device、cpufreq 框架 | 部分 | `drivers/thermal/qcom/*`、`drivers/cpufreq/qcom-cpufreq-*.c` |
| **充电驱动 `mca_*`（全部 .ko）** | | `drivers/power/supply/mca` 是**符号链接** → `../../../../../vendor/xiaomi/proprietary/mca/driver/mca`；仓库无 `vendor/`（API 404）。路径字面即 `proprietary` |
| `include/linux/mca` | | 同上，指向 `vendor/xiaomi/proprietary/mca/include/mca` |
| **`mi_thermal_interface`（`thermal_message/cpu_limits` 提供者）** | | 全树检索 `cpu_limits` / `thermal_message` 无命中；`drivers/xiaomi/` 下 128 个文件也无 thermal 相关 |
| cpufreq 核心（`drivers/cpufreq/cpufreq.c`） | | OSS 树只有 `qcom-cpufreq-hw.c` / `qcom-cpufreq-thermal.c` / `qcom-cpufreq-hw-debug.c` |

**证据范围**：已核对的小米开源仓库包含内核与设备树；其中mca驱动路径指向缺失的vendor目录，小米热接口实现也未在所查树中取得。设备树数值和通用框架以源码核对，MCA及小米热接口的实现细节以本机二进制反汇编补证。

## 2. 降温机制：谁能限制 `scaling_max_freq`（源码枚举）

`scaling_max_freq` 只有一个来源：内核 freq_qos 的 **FREQ_QOS_MAX** 请求。
对多个 MAX 请求，内核按 **min 聚合** —— 即"最低的那个说了算"。

> 这从源码层面解释了此前实测现象：**写低立即生效，写高无效**。
> 只要还有任何一个持有者把上限压在 2112000，写 2745600 / 3628800 都不会有任何效果；
> 而"把已知的冷却设备全部释放到 0"也只是释放了**其中一部分**持有者。

全树检索 `FREQ_QOS_MAX`，开源可见的持有者共 4 处：

| 位置 | 形态 | 用户态入口 |
|---|---|---|
| `drivers/thermal/qcom/qti_cpufreq_cdev.c` | 每 cluster 一个冷却设备，state→频率**降序表** | cooling_device `cur_state` |
| `drivers/thermal/qcom/cpu_voltage_cooling.c` | 每 policy 一个 FREQ_QOS_MAX | cooling_device `cur_state` |
| `drivers/soc/qcom/msm_performance.c` | **每 CPU** 各一个 MAX + 一个 MIN | `/sys/kernel/msm_performance/parameters/cpu_max_freq`、`cpu_min_freq` |
| `kernel/sched/walt/midpoint.c` | 每 CPU MAX + MIN，固定值 | 无（见下） |

另有 `qcom-cpufreq-hw.c` / `qcom-cpufreq-thermal.c` 走 `arch_update_hw_pressure()`（DCVS 硬件压力），
只影响调度器选频，**不改** `scaling_max_freq`。

### 冷却设备编号已可定位到驱动（源码核对 + 实测互证）

`qti_cpufreq_cdev.c` 用 **DT 子节点名** 命名冷却设备；`canoe-thermal.dtsi` 中为：

```
qcom,cpufreq-cdev { cpu-cluster0 { qcom,cpus = <&CPU0..&CPU5>; }; cpu-cluster1 { qcom,cpus = <&CPU6 &CPU7>; }; };
```

→ 冷却设备 `type` 即 `cpu-cluster0`/`cpu-cluster1`（编号每次开机会变；实测 max_state 27/28，与两簇频率表长度吻合）。

映射公式（源码）：`state 0 = 该簇最高频（即无限制）`，`freq_table[i] = policy->freq_table[count-1-i].frequency`。
用它**预测**此前实测点，全部命中：

| 设备 | 实测 state → 频率 | 源码预测 |
|---|---|---|
| c8 `cpufreq-cpu0` | 16 → 1670400；20 → 1228800；24 → 787200；27 → 384000 | 降序表 idx = 27 − asc_idx |
| c9 `cpufreq-cpu6` | 18 → 1977600；27 → 883200 | |
| c30 `cpu-cluster0` | 18 → 1440000；27 → 384000 | |

（c8/c9 由 `cpu_voltage_cooling.c` 注册、c30/c32 由 `qti_cpufreq_cdev.c` 注册 —— **同一簇有两套独立冷却设备**，
这正是"只释放其中一套无效"的结构性原因。）

### 两个候选被排除

- **`qcom-cpufreq-thermal.c`（DCVS 硬件压力）**：源码会为每个受管 CPU 建 `dcvsh_freq_limit` 节点；
  设备上 `cpu0..cpu7` **均无此节点** → 该驱动未 probe。
- **`walt/midpoint.c`**：`midpoint_init()` 仅在 governor 名为 `powersave` 时继续，否则打印 "It's normal boot" 并 **直接 return**；
  设备两簇 governor 均为 **`walt`** → 未添加任何请求。
  （若生效，该项目档位会把上限固定到 2500000 → p0 会被夹到 2496000。数值巧合，但已被 governor 证据排除。）

## 3. 多持有者模型与读取陷阱

日常 CPU 上限是 min 聚合下的多持有者（至少四类）：mi_thermald（经 `cpu_limits`）、PERFLOCKSD、冷却设备驱动、Scene `@cpu_freqs_max`（天花板，较凉才 binding）。不存在单一的“2112 持有者”：启动采集窗口内四个 CPU 冷却设备全为 state 0 而 p0/p6 仍被夹住，实际在写的是 mi_thermald 与 PERFLOCKSD，scene-daemon 不参与。过程与数据见 `daily-thermal.md`「模型修正：不存在单一的"2112 持有者"」。

读取陷阱：Scene 的 `powercfg.sh` 用 `hide_value()` 把 `/sys/kernel/msm_performance/parameters/cpu_max_freq` 等节点复制到 tmpfs 后 bind mount 覆盖，读到的是写入前的旧内容（如 `0:4294967295 …`），不是真实请求。读这些节点前先看 `mount` 表里有没有对应的 tmpfs。
