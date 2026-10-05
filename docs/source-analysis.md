# 基于开源源码的反证与推论（2026-10-05）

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

> 本文 §3 的归因已被 §5 取代，**下文含被本速览取代的段落**，保留作推理留档。


## 1. 开源边界：能反证什么、不能反证什么

| 对象 | 是否开源 | 说明 |
|---|---|---|
| 设备树数值（`wired_thermal`、JEITA 表） | | `qcom/pudding-charger-common.dtsi`，已逐项核对 150/150 |
| 内核对框架：thermal core、cooling device、cpufreq 框架 | 部分 | `drivers/thermal/qcom/*`、`drivers/cpufreq/qcom-cpufreq-*.c` |
| **充电驱动 `mca_*`（全部 .ko）** | | `drivers/power/supply/mca` 是**符号链接** → `../../../../../vendor/xiaomi/proprietary/mca/driver/mca`；仓库无 `vendor/`（API 404）。路径字面即 `proprietary` |
| `include/linux/mca` | | 同上，指向 `vendor/xiaomi/proprietary/mca/include/mca` |
| **`mi_thermal_interface`（`thermal_message/cpu_limits` 提供者）** | | 全树检索 `cpu_limits` / `thermal_message` 无命中；`drivers/xiaomi/` 下 128 个文件也无 thermal 相关 |
| cpufreq 核心（`drivers/cpufreq/cpufreq.c`） | | OSS 树只有 `qcom-cpufreq-hw.c` / `qcom-cpufreq-thermal.c` / `qcom-cpufreq-hw-debug.c` |

**结论**：小米 17 **确实开源**（内核 + 设备树），但**充电驱动与小米热接口均为专有二进制**。这解释了为什么 mca 侧只能靠反汇编：
不是方法选择，而是没有源码。可反证范围 = 设备树 + 内核通用框架；不可反证 = 驱动实现细节。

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

→ `cooling_device30 = cpu-cluster0`、`cooling_device32 = cpu-cluster1`（实测 max_state 27/28，与两簇频率表长度吻合）。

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
  （若生效，该项目档位会把上限钉到 2500000 → p0 会被夹到 2496000。数值巧合，但已被 governor 证据排除。）

## 3. 「2112 约束」溯源：极可能是 Scene 的自身配置（重要修正）

此前把 2112000 记为"来自小米固件的第二绑定约束，持有者未确证"。追查开源源码后，优先级最高的解释是
**第三方调优 App Scene（`com.omarea.vtools` 9.3.8，root 常驻 `scene-daemon`）的档位配置**。

证据链（旁证，链条完整但非单点直证）：

1. **配置里直接写着这些数值** —— `files/profile.json`：
   ```
   "@cpu_freqs_max", "#2112000", "#2112000"],   ← 某一档（两簇同为 2112000）
   "@cpu_freqs_max", "#2496000", "#2880000"],   ← 当前生效档
   ```
   `files/_Games.json`（"所有游戏" balance 档）同样是 `#2496000` / `#2880000`。
2. **当前设备读数与之完全一致**：`policy0/policy6` 的 `scaling_max_freq` = **2496000 / 2880000**。
3. **抓到写入者**：`data/fq_watch.log`（kprobe `freq_qos_update_request`）中 `scene-daemon` 以
   同一个调用栈写入 `0x261600`=2496000 与 `0x2bf200`=2880000（各 51 次，两个不同 request）。
4. **行为特征吻合**：freq_qos MAX 按 min 聚合 → 同一个应用持更低上限时，任何"往上抬"的写入都无效；
   而释放别的持有者（冷却设备）也不影响它。

同时这也解释了两个既有现象：
- 此前长期观测到的 2112000/2112000，正是上面那条同值档位；
- `/sys/kernel/msm_performance/parameters/cpu_max_freq` 读出 `0:4294967295 …` 是**假的**：
  Scene 的 `powercfg.sh` 用 `hide_value()` 把原节点复制到 tmpfs 后 **bind mount 覆盖**，
  读到的永远是"写入前"的旧内容（`mount` 表可见 `/sys/kernel/msm_performance/parameters/cpu_max_freq → tmpfs`）。

**尚未确证的部分**：`@cpu_freqs_max` 具体落到哪个节点（是 cpufreq 的 `scaling_max_freq`，还是
`msm_performance/cpu_max_freq`，抑或走 `thermal_message/cpu_limits`）——其处理逻辑在 Scene 的应用代码里，
不在已扫描的 `kr-script/`、`toolkit/` 目录。要闭环，可做一次单点区分实验（见 §4）。

**对项目的影响**：日常降频项目此前有一半精力是在追一个**第三方 App 的可配置项**，
而非小米固件/热控的硬限制。在据此改任何内核侧东西之前，应先确认 Scene 的档位设置意图。

## 4. 建议的决定性实验（低风险、可回滚）

1. 记录当前状态：`scaling_max_freq`、`cooling_device{8,9,30,32}/cur_state`、`governor`。
2. 保持 kprobe `fqu` 开启，通过 Scene 切换档位（或改一个档位的 `@cpu_freqs_max`），观察：
   - `policy{0,6}/scaling_max_freq` 是否随之变化；
   - `fq_watch.log` 中是否出现 `scene-daemon` 写入对应值。
3. 若成立 → 日常 CPU 上限的直接杠杆是 **Scene 档位配置**，与充电模块、内核热控无耦合。
4. 反向确认：把 Scene 该档位设为不限（或临时停用 scene-daemon），看 `scaling_max_freq` 是否升到
   `cpuinfo_max_freq`（3628800 / 4396800）。

> Scene 是用户主动安装的调优工具，其档位设置可能是有意为之。本文件只做归因，不建议在未确认意图前改动它。

## 5. 修正（2026-10-05 01:20 启动采集之后）

本节 §3 把 2112000 归因于 Scene 档位配置，当时依据是"配置值 + 当前读数 + 抓到其写入"三者吻合。
**随后的启动采集不支持它作为主因**，此处更正：

- 启动采集窗口内（重启后 300 秒）`scene-daemon` **出现 0 次**，完全不参与；
- 同期实际在写的是 `mi_thermald`（值与其时上限逐点吻合）与 `PERFLOCKSD`（明确写过 2112000）；
- 四个 CPU 相关冷却设备此时全为 state 0，而 p0/p6 仍被夹住 → 约束来自 `cpu_limits` 路径，不是冷却设备。

因此正确的模型是 **min 聚合下的多持有者**（至少四类），而非单一来源；Scene 的
`@cpu_freqs_max`（2496000/2880000）应理解为**上限天花板**，只在设备较凉时 binding。
详见 `daily-thermal.md` 第 5 节。

结论不变的部分：§2 的 freq_qos 结构性分析（min 聚合、四类持有者的源码枚举、冷却设备映射公式与预测校验）
与 §1 的开源边界，均未被本次数据推翻。
