# LMH：硬件层的 CPU 频率限制器

> 起因：查"负载下 `scaling_max_freq` 被谁改小"这个悬案。
> 结论：不是 mi_thermald，不是 Scene，也不是本模块，而是 **LMH（Limits Management Hardware）**。
> 这篇同时更正了 `scene-coexistence.md` 里一处错误归因。

## 当前结论速览

- SoC 侧有一个**硬件频率限制器 LMH**，通过 DCVS-H 直接压 `policy->max`，
  用户在 `/sys/devices/system/cpu/cpufreq/policy*/scaling_max_freq` 读到的就是它的结果。
- **它的施加不经过 userspace**：对 `store_scaling_max_freq` 挂 kprobe，跑满载 20 秒
  **触发 0 次**；而 `cpufreq_set_policy` 被 **kworker** 调用 959 次 —— 是内核在工作队列里改的。
- 它的名册在 `/sys/kernel/lmh_stats_{0,6}/dcvsh_freq_limit_residency`（累计驻留直方图）。
  **实测观测到的每一个"神秘上限"都能在其中找到**，含最初的 `2668800`。
- 行为：**负载来了就阶梯式往下压，停止后自动释放**（实测与 `p0max/p6max` 逐秒同步）。
  空闲时不留残留 —— 这点与"某工具钉死档位"有本质区别，可用来区分二者。
- 对模块的意义：我们的曲线给的是**上限**，LMH 在负载下可能给出**更紧的上限**。
  所以"模块上限不 binding"的观测会被 LMH 混淆；**LMH 在模块之上，且模块管不到它**。

## 怎么发现的

### 1. 排除法（每一步都有实测判据）

| 嫌疑 | 排除判据 |
|---|---|
| 本模块 | `cpu-cluster0/1` 冷却设备 `cur_state` 恒为 0（未施加）；曲线首档 48°C，而实测体感仅 42-46°C |
| mi_thermald | 它的 `thermal.dump` 里**根本没有** `2745600/2880000` 这些值 |
| Scene | **冻结 Scene 后重跑同一负载**：`scene` 在场列 120/120 全为 0，上限照样阶梯下降 |
| `msm_performance` | `parameters/cpu_max_freq` 全为 `2147483647`（无限制） |
| 所有 CPU 冷却设备 | `cpufreq-cpu0`、`cpufreq-cpu6`、`cpu-cluster0/1`、`pause-cpu*`、`cpu-hotplug*` 的 `cur_state` 全为 0 |
| userspace 写 sysfs | kprobe `store_scaling_max_freq` 20 秒内 **0 次**触发 |

### 2. 抓住真凶：kprobe `cpufreq_set_policy`

```
echo 'p:setpol cpufreq_set_policy comm=$comm' >> /sys/kernel/tracing/kprobe_events
```

15 秒满载，959 次调用，**全部来自 kworker**
（`kworker/3:1` 213、`kworker/4:0` 203、`kworker/1:2` 133、`kworker/5:2` 132 …）。
即：内核工作队列在改策略 —— 指向驱动/固件侧，而不是任何 userspace 进程。

### 3. 定案：`lmh_stats` 的驻留表

```
/sys/kernel/lmh_stats_0/dcvsh_freq_limit              # 当前 LMH 限值
/sys/kernel/lmh_stats_0/dcvsh_freq_limit_residency    # 累计名册
```

实测中 `dcvsh_freq_limit` 与 `p0max/p6max` **逐秒完全一致**：

```
静置        lmh0=3628800  lmh6=4608000 | p0max=3628800  p6max=4608000
负载 +1s    lmh0=3398400  lmh6=3974400 | p0max=3398400  p6max=3974400
负载 +3s    lmh0=3187200  lmh6=3763200 | p0max=3187200  p6max=3763200
负载 +7s    lmh0=3033600  lmh6=3763200 | p0max=3033600  p6max=3763200
停止后 +1s  lmh0=3628800  lmh6=4608000 | p0max=3628800  p6max=4608000
```

内核侧依据：`lmh_stats` 模块含 `lmh_scmi_limit_notify_cb`，即通过 **SCMI** 接收限值通知；
另有 `scmi_perf_domain` 模块在场。`/proc/kallsyms` 可见这些符号。

## 它施加过哪些限值（累计名册摘要）

来自 `data/lmh/`：

**cpu-cluster0**（`lmh_stats_0`）出现过：
`3628800 / 3513600 / 3398400 / 3302400 / 3187200 / 3033600 / 2899200 / 2745600 /
2611200 / 2496000 / 2361600 / 2227200 / 2112000 / 1996800 / 1900800 / 1785600 /
1670400 / 1555200`

**cpu-cluster1**（`lmh_stats_6`）出现过：
`4608000 / 4512000 / 4396800 / 4339200 / 4262400 / 4185600 / 4070400 / 3974400 /
3859200 / 3763200 / 3648000 / 3398400 / 3129600 / 2880000 / **2668800** / 2438400 /
2227200 / 2112000 / 1977600 / 1862400 / 1747200 / 1632000 / 1497600 / 1382400 / 1267200`

对照实测观测到的 `scaling_max_freq` 取值集合 —— **完全落在上面这些值里**。

## 更正：`scene-coexistence.md` 里的一处错误归因

那篇里我写"负载下 `p0max/p6max` 掉到 2745600/2880000/3129600…，这些正是 Scene 各档的值"，
并据此认为 Scene 在"按需动态调整"。**这个归因是错的。**

错因：Scene 的档位值与 LMH 的限值**取自同一张频率表**，数值撞车，光看数值无法区分。
我当时用的是"数值匹配 + Scene 当时在场"这类旁证，没有做隔离实验。

**正确的判据是隔离**：冻结 Scene 后重跑同一负载，
`scene` 在场列 120/120 全为 0，而同一批值照样出现 → 与 Scene 无关。
`scene-coexistence.md` 里保留原推理过程（便于追溯），结论以本篇为准。

## 分辨"LMH"与"某个工具钉档位"的判据

| 特征 | LMH | 工具钉档位（如 Scene 的档位） |
|---|---|---|
| 空闲时 | **不施加**，回到硬件上限 | 持续钉住（实测 30 秒纹丝不动） |
| 负载时 | 阶梯式下降，值在 LMH 名册里 | 固定值，与负载无关 |
| 可关闭 | **不可**（没有 sysfs 开关） | 可（关工具/改配置） |
| kprobe `store_scaling_max_freq` | 不触发 | 触发，comm = 该工具进程 |

## 方法备忘（下次查"谁改了某个节点"）

1. 先看有没有现成的统计节点（本例 `/sys/kernel/lmh_stats_*`）—— 比追踪更省事。
2. `grep 符号 /proc/kallsyms` 找目标函数（地址为 0 也能用名字挂 kprobe）。
3. `echo 'p:名 函数 comm=$comm' >> /sys/kernel/tracing/kprobe_events`，
   `echo 1 > events/kprobes/名/enable`，跑负载后统计 comm。
   **注意**：`>` 会报 `Device or resource busy`，要用 `>>`；删除用 `echo '-:名' >> kprobe_events`。
4. 若 kprobe 不触发 → 说明不是经该路径改的，转去查内核模块与驱动的旁路
   （本例 `cpufreq_set_policy` 被 kworker 调用就是关键转折）。
5. 隔离实验 > 数值匹配。数值撞车非常常见（本例 Scene 与 LMH 撞车）。

## 能不能关掉它？—— 不能（源码级结论）

用户问"LMH 有没有办法解决"。逐条查过，**没有任何软件入口**：

| 检查项 | 结果 |
|---|---|
| 源码 `drivers/thermal/qcom/lmh_stats.c`（280 行，开源） | **纯观察者**：注册 SCMI PERF notifier，把固件上报的 `range_max_freq` 记进统计并 emit trace。**不产生限值** |
| 它的 sysfs 属性 | `__ATTR_RO_MODE(dcvsh_freq_limit, 0444)` / `..._residency, 0444` —— **只读** |
| 模块参数 | `lmh_stats` 无任何 parameter |
| DT 节点（`canoe-thermal.dtsi`） | `qcom,lmh-stats@0/@6` 只有 `compatible` + `qcom,cpu`，**无 disable 属性** |
| DT binding | `additionalProperties: false`；描述是 "monitor stats driver"（仅监控） |
| cmdline | 无 lmh / dcvsh 相关参数 |
| 限值来源 | 固件通过 SCMI `scmi_perf_limits_report.range_max_freq` 上报 —— **决策在内核之外** |
| 应用限值的驱动 | `scaling_driver = scmi`（`scmi_cpufreq`），**无模块参数**，且源码不在开源树（与 kgsl、mca 同为专有） |
| debugfs / sysfs 写入口 | 无（debugfs 未挂载） |

> 注意一处**易误判**：`/proc/kallsyms` 里有个 `set_lmh_mitigation`，但它在
> **`[leds_qcom_flash]`**（手电筒 LED 驱动的），与 CPU 的 LMH 无关 —— 名字撞车。

结论：**无法从软件关闭/削弱 LMH**。它是 SoC 的硬件安全机制（保护供电轨不过流），
且决策在固件层。绕过它既没有入口，也不是好主意。

## 但它不是热限制，而是"功率/电流护栏"（实测）

这点比"能不能关"更有用。做了一组关键对照：**同一时段、相近温度（33-36°C，全程凉）、不同线程数**。

| 负载 | 体感 | `lmh0`(cluster0) | `lmh6`(cluster1) | 电池电流 |
|---|---|---|---|---|
| 空闲 | 33°C | 3628800（不限） | 4608000（不限） | 509 mA |
| **2 线程** | 33-34°C | **3628800（仍不限）** | 3859200~4608000（轻微） | 最高 3596 mA |
| **8 线程** | 33.8→35.9°C | **3033600（-16%）** | **3763200（-18%）** | 峰值 4362 mA |

**温度几乎没变，限值却从"完全不限"变成 -16%** → 与温度无关，跟随负载/电流。
且响应极快：负载起 **2 秒内**介入，停止后 **2 秒内**完全释放（`trigger_8threads_cool.txt`）。

三条实用推论：

1. **只影响持续高功率，不影响突发性能**。UI 响应、冷启动这类短时爆发不会被它压 ——
   这一点很重要，因为"感知到的卡顿"通常来自突发而非持续。
2. **降幅温和**：8 线程满载稳态也就 -16%/-18%，不是断崖。
3. **要少触发它，只能降峰值功耗**（正当路径）：`boost=0` 削掉 Prime 最高两档、
   限制并发/核心数、或把频率上限压得更紧。这些都是"用性能换不触发"，不是"绕过保护"。

## 与模块的关系：同向，不冲突

| | 依据 | 作用 |
|---|---|---|
| 模块曲线 | **温度** | 温度高时给更紧的上限 |
| LMH | **负载/电流** | 功率高时给更紧的上限 |

两者都落在一个 `policy->max` 上、取 `min`，方向一致（都是保护），只是**触发维度不同**。
所以模块并不能"覆盖"LMH，也不需要：它管的是另一个维度。
**给用户的预期应该是**：模块保证"不因温度而剧烈降频"，但**持续满载时的频率仍会由硬件按功率决定**。

## 追加：确实找到一条可写的硬件阈值通道，但它不解决限频

用户要求"也解决掉它"。上一节的"没有入口"结论需要一处补充 —— 我漏查了
`QTI_DYNAMIC_HW_THERMAL_TRIP` 这条路径。

### 存在的可写通道：动态 Tj 阈值（经 SCMI 直达固件）

| 项 | 内容 |
|---|---|
| 驱动 | `drivers/thermal/qcom/qti_dynamic_hw_trip.c`（开源，231 行） |
| 设备节点 | `thermal_zone70`（`cpu-hw-trip-0`）、`thermal_zone72`（`cpu-hw-trip-1`） |
| 可写属性 | `trip_point_0_temp`（`-rw-r--r--`，trip 带 `THERMAL_TRIP_FLAG_RW_TEMP`） |
| 内核路径 | `set_trip_temp` → `qcom_scmi_vp_set_trip_temp` → SCMI vendor 协议，算法 `"dyntj"`、参数 `OL_TJ_THRESHOLD`，payload `{cluster_id, trip_temp}` → **CPUCP 固件** |
| 实测可写范围 | 写入 80000~105000 被接受；**108000 / 110000 被拒**（读回仍是上一个有效值） |
| 另有一处间接入口 | `/sys/devices/virtual/thermal/thermal_message/dynamic_tj`（mi_thermald 的 `MONITOR-DYNAMIC-TTJ` 段，`trig 95000` 在正常温度下不可达，故从不施加） |

**验证方式**：写入后读回（`temp` 属性本身就是 `get_cur_trip` = SCMI 回读），
写 100000 读回 100000、写 105000 读回 105000 —— 通路确实生效。

### 但抬高它没有任何帮助（实测）

把阈值从 95000 抬到固件允许的最大值 105000，再跑同样的 8 线程负载：

| 阈值 | body | lmh0 稳态 | lmh6 稳态 |
|---|---|---|---|
| 95000（默认） | 35.7→36.6°C | 3033600~3187200 | 3763200 |
| **105000（抬到最大）** | 38.6→39.7°C | 2745600~2899200 | 2880000 |

**抬高后限得更狠** —— 且该段体感也更高（温度混淆），但**至少可以断定"抬高阈值不会放松限频"**：
若 95°C 这个阈值真是约束，那么在体感 35°C（Tj 远低于 95°C）时 8 线程就不该被限，
可实测它被限了。真正的判据是同温度下 **2 线程完全不限、8 线程被限**（见上一节），
即触发源是**负载/电流**，与 Tj 阈值无关。

> 因此**没有采用**这条通道：它对目标无效，却会把硬件被动散热阈值从 95°C 放宽到 105°C，
> 等于白白削弱一层热保护。实验期间写入的值已全部归位（`zone70/zone72/dynamic_tj` 均回 95000）。

### 另外查过、也都不成立的路子

| 路子 | 结果 |
|---|---|
| `lmh_stats` 模块参数 / DT 属性 | 无（`additionalProperties: false`，节点只有 `compatible`+`qcom,cpu`） |
| cmdline 参数 | 无 lmh / dcvsh 相关 |
| `scmi_cpufreq`（实际施加方，`scaling_driver=scmi`） | 无模块参数，源码不在开源树 |
| regulator 电流限制 | `/sys/class/regulator/*/current_limit` **一个都没有**（0 个暴露） |
| `set_lmh_mitigation` 符号 | 属 `[leds_qcom_flash]`（手电筒），与 CPU 无关 |

### 最终结论

**LMH 无法从软件关闭或削弱。** 唯一可行的是降低峰值功耗从而少触发它：
`boost=0`（模块已有该选项）、限制并发/核心数、或把频率上限压紧 —— 都是"用性能换不触发"。

**建设性的替代做法**：既然关不掉，就让它**可见**。
模块可以在 WebUI 里显示 `/sys/kernel/lmh_stats_0|6/dcvsh_freq_limit`，
这样用户看到"频率被压到 2745600"时能立刻分辨是**模块曲线**还是**硬件护栏**在起作用，
不至于误判成模块失灵。

## 重要更正：LMH 是【结温(Tj)】驱动，不是负载驱动

上一节我根据"2 线程不限 / 8 线程被限"判定 LMH 是负载/电流驱动。**这个结论是错的**
——我测的是**体感（皮肤）温度**，它几乎不动，而真正的判据是 **CPU 结温 Tj**。

补测所有 CPU 结温传感器（`cpullc-*`、`cpu-0-N-*`、`cpu-1-N-*`、`cpu_therm`）后：

| 负载 | **Tjmax** | 体感(body) | lmh0(cluster0) | lmh6(cluster1) |
|---|---|---|---|---|
| 空闲 | 45.7°C | ~33°C | 3628800（不限） | 4608000（不限） |
| 2 线程 | **90.3~91.1°C** | 36.6~38.1°C | **3628800（仍不限）** | 3974400~4070400 |
| 8 线程 | **93.0~94.6°C** | 37.7~38.8°C | 3033600~3187200 | 3763200 |

**结温从 45°C 升到 95°C 的同时，皮肤只从 33°C 升到 39°C。**
所以"2 线程不限、8 线程被限"的真正变量是 **Tj 跨越了阈值（`dynamic_tj = 95000` = 95°C）**，
不是负载本身。

## 阈值旋钮：`dynamic_tj`，但 mi_thermald 会抢

| 入口 | 行为 |
|---|---|
| `/sys/devices/virtual/thermal/thermal_message/dynamic_tj` | **主控**：写它会同步推送到 zone70/zone72 |
| `/sys/class/thermal/thermal_zone70|72/trip_point_0_temp` | 直接写也生效（SCMI），但不回写 dynamic_tj |
| 内核路径 | `qti_dynamic_hw_trip.c` → SCMI vendor 协议（算法 `"dyntj"`、参数 `OL_TJ_THRESHOLD`）→ CPUCP 固件 |
| 固件接受范围 | 80000~105000（108000/110000 被拒） |

**关键障碍**：写入后 **约 1 秒内被改回 95000**。用 kprobe `thermal_zone_set_trip_temp` 抓到了回写者：

```
mi_thermald-4270  setztrip: (thermal_zone_set_trip_temp+0x0/0xa4) comm="mi_thermald"
```

即 **mi_thermald 主动维持在 95000**。所以：

- 上一节"抬高到 105000 没用"的**测试是无效的** —— 值在生效前就被改回了，
  那次实际仍在 95000（这解释了当时看似"抬得越高限得越狠"的矛盾）。
- 要真正抬高，必须像模块对待 `cpu_nolimit_temp` 那样**持续压住**（同一套模式）。

## 但抬高阈值也解决不了问题（两个前置障碍）

**障碍一：模块自己的 die 保险丝先跳。**

压测中实测到：

```
18:38:12 [run] fuse trip: tdie 870>=850; runtime curve off, charge restored
```

`tdie` 是**充电泵(CP) die** 温度（`/sys/class/xm_power/cp_master/tdie`），
`TDIE_FUSE=850`（85°C）。持续满载（叠加充电）就会越过它 → 模块交还原厂 →
工厂表把 CPU 压到 1.5~1.7GHz，**比 LMH 的 3.0GHz 狠得多**。

即：在 Tj 爬到 95°C 触发 LMH 之前，模块的 85°C die 保险丝通常已经先跳了。
**LMH 在实践里很少成为真正的约束。**

**障碍二：真要让 LMH 不生效，得同时**
① 持续压住 `dynamic_tj` ≥ 对应值，② 抬高/去掉模块自己的 `TDIE_FUSE`。
两者叠加的效果是**让硅片长期跑在 95~105°C**。这不是"优化"，是把最后一道硬件保护让掉。

## 结论与建议

**结论**：LMH 关不掉；抬高它的阈值在技术上可行（有旋钮、模块也有"抢占并持有"的现成模式），
但**不建议做** —— 它要么被模块自己的保险丝先接管，要么就得把硅片推到 105°C。

**建议**：
1. **让它可见**（推荐）：WebUI 显示 `/sys/kernel/lmh_stats_0|6/dcvsh_freq_limit`，
   用户看到"频率被压到 2745600"时能分辨是**模块曲线**还是**硬件护栏**，避免误判。
2. 真正能减轻它的只有**降峰值功耗**：`boost=0`、限制并发/核心数、压紧频率上限。
3. 顺带发现值得注意：`TDIE_FUSE=850`（CP die 85°C）在**满载 + 充电**时容易触发，
   触发后 CPU 会被工厂表压到 1.5~1.7GHz 并可能反复 trip/re-arm 抖动。
   若用户长期在这种场景下使用，可考虑调高该阈值——但那是放宽保护，需用户自行权衡。

## 追加：理论上唯一可能干预 LMH 的路径（已放弃，仅存档）

用户要求"继续找"，于是把链查到了底。**理论路径存在，但主动放弃**（见文末理由）。

### 机制（代码级确认）

`scaling_driver = scmi`（编译进内核的 `scmi_cpufreq`，专有）。
限值经 **SCMI vendor hook** 下发：

```c
/* include/trace/hooks/cpufreq.h，来自设备 /sys/kernel/kheaders.tar.xz */
DECLARE_RESTRICTED_HOOK(android_rvh_scmi_limit_notify_cb,
	TP_PROTO(bool *done, struct device *cpu_dev, unsigned int limit_freq_khz),
	TP_ARGS(done, cpu_dev, limit_freq_khz), 1);
```

**关键**：第 1 个参数 `bool *done` —— 这是"已处理，跳过"标志。
若回调把它置 1，后续处理（施加限值）就会被跳过。**语义上正是用来取代 LMH 限值的钩子。**

### 实测：写入被硬性拒绝

在 LMH 正在限频时写 `scaling_max_freq`：

```
写前: p0max=3033600 (lmh0=3033600)
echo 3628800 > scaling_max_freq   →  rc=0
+1s ~ +3s: 3033600   （纹丝不动）
+4s: 2745600 (lmh0=2899200)      （还被继续压低）
```

**写入被接受但完全不生效** —— 限值以硬性 ceiling 形式压在上面。

### 前置条件（都已确认具备）

| 项 | 状态 |
|---|---|
| `android_rvh_probe_register` | **已导出**（`T` + `__ksymtab`），可被模块调用 |
| 注册便捷宏 | 头文件提供 `register_trace_android_rvh_scmi_limit_notify_cb(probe, data)` |
| 设备内核头 | `/sys/kernel/kheaders.tar.xz` **存在**（4.3MB）→ 可编译模块 |
| `insmod` | 可用；`modules_disabled=0` |
| **未验证的关键前置** | `CONFIG_MODULE_SIG_FORCE` 是否开启（若开启则未签名模块**不允许加载**，此路直接堵死）。本次**未去验证** |

### 为什么放弃

用户决定不冒这个风险。理由（记录在案，避免以后重复纠结）：

1. **收益不确定**：LMH 本就是"功率高才介入"的机制，绕过它之后频率能否真上去并未验证；
   而它存在意义是防过热，屏蔽等于让 SoC 长期跑 95~110°C。
2. **风险实在**：手动 `insmod` 崩了只是重启一次；但**一旦做成开机自启，崩了就是 bootloop**。
   对日常主力机，代价不划算。
3. **既有的替代收益已经拿到**：模块已经把工厂表 1.1GHz 的档位抬到 2.9GHz（见 `power-limit.md`），
   并且修掉了"保险丝连带撤销 CPU 曲线"的缺陷 —— **"充电时跑高负载"这个原始目标已由那批修复达成**，
   不依赖动 LMH。

### 若要重新评估，唯一可接受的流程

1. 先只读验证 `CONFIG_MODULE_SIG_FORCE`（未签名模块是否可加载）
2. 只做一个**空壳模块**（仅注册 hook、不改任何值）验证加载可行性
3. 确认可加载后，再逐步加"置 `done=1`"的逻辑
4. **绝不写开机自启** —— 崩了最多重启一次
