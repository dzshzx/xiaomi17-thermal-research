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
