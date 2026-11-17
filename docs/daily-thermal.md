# 日常 CPU/GPU 降频侦察

> 方法：只读侦察 + 少量可回滚写值实验（均已还原）。

## 当前结论速览

本页以ROM体感/场景策略样本为主。固件限值也是独立的CPU上限来源，SCMI/PLM及测温口径见[lmh-mechanism.md](lmh-mechanism.md)。


1. **`scaling_max_freq = min(所有 FREQ_QOS_MAX 请求)`**，持有者至少四类：
   `mi_thermald`（主动、最活跃）/ `PERFLOCKSD` / 冷却设备驱动（空闲时不参与）/
   Scene `@cpu_freqs_max`（天花板，较凉时才 binding）。
   另有 `msm_performance` 的独立 per-CPU 请求，见[control-map.md](control-map.md)。
   这解释了"写高无效""释放冷却设备无效""数值漂移"等观测。
2. **策略本体是明文**：`/data/vendor/thermal/decrypt.txt` 是当前场景的解密策略表，
   源头是加密的 `/odm/etc/thermal-*.conf`。
3. **性能台阶主要来自场景而非温度**：normal 下 p0 天花板 2745600、navigation 1900800、
   class0 1670400。场景由 `sconfig` 控制，写入 1 秒内生效；126 个索引中仅 22 个有效。

**待验证**：一个未命名的周期性写入者（kworker 上下文，单请求在 policy max/min 间交替）；
`PERFLOCKSD` 与本模块的请求交互。上限取较严者不等于已验证整套温控的安全性。

> 后三段（场景机制、sconfig、全场景遍历）在[daily-thermal-scenes.md](daily-thermal-scenes.md)；**下文较前的段落含已被本速览取代的结论**。


## 1. 机制（已确认）

- 日常 CPU 限频由 **mi_thermald** 管理，通道是 `/sys/class/thermal/thermal_message/cpu_limits`（写入格式 `cpuN <freq>`）。
  内核侧 `mi_thermal_interface` 的 `cpu_limits_store` → `freq_qos_update_request`；生效值反映在
  `/sys/devices/system/cpu/cpufreq/policy{0,6}/scaling_max_freq`。
- mi_thermald 对 `cpu_limits` 持有 8 个 fd（cpu0..7），温度状态变化时以 1–2s 粒度周期性写入。
- GPU：type=gpu 的 cooling device（cur_state 0..17，越大越限，mi_thermald 直接写）；
  旁路 `/sys/class/kgsl/kgsl-3d0/max_gpuclk`（rw）。
- 配置在 `/data/vendor/thermal/`（`decrypt.txt` = 当前激活场景明文，可见 SS-CPU0/6、MONITOR-GPU 目标表）；
  `/odm/etc/thermal-*.conf` 为加密场景文件（本仓库 `references/scene-config/` 含解密工作区产物）。

## 2. 实测结果

1. **写低有效**：`cpu0 1113600`、`cpu0 384000` → `scaling_max_freq` 立即变为对应值。
2. **写高无效**：`cpu0 2745600`、`cpu0 3628800` → p0 仍保持 2112000。kprobe 抓到写入确实发生（`fru val=2745600/3628800`），但被另一条约束压住。
3. mi_thermald 自身把同一 request 更新为 3628800 时读数亦不变 → 存在**第二绑定约束**（或驱动聚合语义）。
4. 屏幕开关（Dozing→Awake→Dozing）不影响该上限。
5. 其他可写节点盘点：`cpu_nolimit_temp`（ROM 默认 49500）、`boost`、`special_cpu_limit`(10)、`temp_aware`(10)、`sconfig`(0)、`dynamic_tj`、`xpu_upper_level_limit`、`screen_state`、`usb_online`、modem/wifi/voice/torch 等。
6. `cpu_limits` 默认不可写，手工写值前要先 `chmod 666`（OS4.0.0.32 时的状态，未在现行 ROM 复核）。

## 3. 持有者排查

- 全系统 fd 扫描：只有 mi_thermald 持有 `cpu_limits`（8 个 fd）；`vendor.qti.hardware`（thermal HAL）读 cpufreq 目录；scene-daemon 读 `scaling_cur_freq`。
- 设备较凉时 kprobe 抓到 `scene-daemon` 的两条 per-policy 请求写 2496000 / 2880000，与当时 p0/p6 上限一一对应；kworker 交替写 policy 最大 / 最小频（见启动采集 §4）。`kworker/*` 属于延迟工作上下文，只能证明写入发生在内核线程里，无法据此认定真正的请求方。

## 4. 待验证的"温和开关"

- `/data/vendor/thermal/thermal-qos-config` 的 `qos_enable`（运行时注释称"改后下次温度更新生效"）。
- `thermal_message/boost` 的模式切换效果（`sconfig` 见[daily-thermal-scenes.md](daily-thermal-scenes.md)；`cpu_nolimit_temp` 已由模块用来豁免工厂 SS 表）。
- props：`persist.vendor.thermal.performance.boost`、`persist.sys.turbosched.thermal_break.enable`（需重启 daemon 才可能生效）。

## 5. 安全备注

- 任何"解除日常温控"都会明显改变散热、手感与续航；需要先定义激进程度与安全上限（分档、可回滚）。

---

# 启动采集结果

产物：`data/boot/fq_boot.log`（3719 行 freq_qos 事件）、`data/boot/fq_boot.log.state`（150 条 × 2 秒的 p0/p6 采样，覆盖启动后 300 秒）、`data/boot/cdev_map_20261005.txt`（该次启动的冷却设备映射）。

## 1. 启动时的上限轨迹（`fq_boot.log.state`）

要点：**上限不是固定值，而是随温度连续移动的**。启动后 ~30 秒内 p0 从 3302400 被压到 1.55–2.7M 区间，
此后随温度升降来回调整。2112000 只是这条轨迹上的一个**瞬时档位**，不是常驻上限。

## 2. 期间活跃的写入者（按进程名）

| 进程 | 写入特征 | 说明 |
|---|---|---|
| `mi_thermald` | 两个 req（每 policy 一个），值域覆盖整张频率表 | **与实测上限逐点吻合**（见下），是当前主动约束 |
| `PERFLOCKSD` | 每 CPU 成对注册 MIN=0 / MAX=0x7fffffff；后续写 1324800、2112000、2496000、3513600、4070400 等 | 此前未编目的**独立持有者**，且**会写 2112000** |
| `kworker/u32`、`kworker/u33` | 周期性成对写"policy 最大频 / 最小频" | 另一个每 policy 的请求对，见 §4（开放项） |
| `scene-daemon` | **启动采集窗口内 0 次** | 该窗口内完全不参与 |

`mi_thermald` 的同一 req 写入值与同时刻 p0 读数逐点吻合（1670400、1555200、2496000、2361600 等）。

## 3. 冷却设备不是当前约束（重要）

该次启动下四个 CPU 相关冷却设备（cpufreq-cpu0、cpufreq-cpu6、cpu-cluster0、cpu-cluster1）全部为 state 0（即无限制），
而同一时刻 p0 = 2361600、p6 = 1862400 仍被夹住 → 这些上限**不是冷却设备给的**，
而是 `mi_thermald` 走 `cpu_limits` 路径持有的请求。这修正了此前"上下限由 cooling device 决定"的默认假设：
冷却设备只是众多持有者之一，且在空闲/中温时并不参与。

## 4. 开放项：一个尚未命名的周期性写入者

启动日志中写入次数最多的请求 `req=0xffffff8b6818a748` 只有**两个取值，严格交替**：

```
328 次  0x465000 = 4608000   ← p6 的 cpuinfo_max
327 次  0xbb800  =  768000   ← p6 的 cpuinfo_min
```

同族还有 p0 的对应请求（0x375f00=3628800 / 0x5dc00=384000）。写入者是 `kworker/u*`（延迟上下文，无法据此定请求方），
间隔从 0.01s 到数秒不等。

两种候选解读，**均未验证**：

1. **MIN 类"提频/boost"请求在最大与最小之间切换**（置为 policy max = 请求拉满，置为 policy min = 不请求）。
   与观察相容：p6 提到 4608000 时其 policy max 仍被压着，min 生效值被夹到 policy max，故读数看不出变化。
2. 该请求已与**当前活动的 policy 对象脱钩**（驱动在 CPU 上线时重新注册，旧对象仍在被更新）。
   若成立，则可解释"写冷却设备状态/释放都无效"——更新的可能是失效对象。

要定名需在 `freq_qos_update_request` 上加**调用栈**采集（现用探针只打 req/val，无法回溯请求方）。

## 5. 模型修正：不存在单一的"2112 持有者"

综合三轮数据（会话内实测、设备树/源码枚举、启动采集），日常上限的真实结构是：

```
policy{0,6}.scaling_max_freq = min( 所有 FREQ_QOS_MAX 请求 )
```

而 FREQ_QOS_MAX 的持有者**至少有四类**同时存在：

| 持有者 | 来源 | 是否已编目 |
|---|---|---|
| `mi_thermald` | `cpu_limits` → `mi_thermal_interface` | 是（主要、最活跃） |
| `PERFLOCKSD` | 每 CPU 成对注册 MIN/MAX | **本次新增** |
| 冷却设备驱动 | `cpufreq-cpu0/6`、`cpu-cluster0/1` | 是（空闲时 state=0，不参与） |
| Scene `scene-daemon` | 档位配置 `@cpu_freqs_max` | 是（启动窗口内未出现） |

这解释了此前全部令人困惑的观测：
- **"写高无效"** —— 只要有任一持有者低于目标值，写入就不体现；
- **"释放冷却设备无效"** —— 空闲时冷却设备本来就不参与，是 `mi_thermald` 在持有；
- **数值漂移**（2112000 → 2496000 → 2227200 → 2361600）—— 各持有者随温度/场景变化，min 结果随之移动。

**对上一轮结论的修正**：此前把 2112000 归因于"Scene 的档位配置"，启动采集**不支持**该判断为**主因**——
启动窗口内 `scene-daemon` 一次都没出现，而 `mi_thermald` 与 `PERFLOCKSD` 在持续写入（PERFLOCKSD 明确写过 2112000）。
Scene 的 `@cpu_freqs_max`（2496000/2880000）更像是一个**上限天花板**，只在设备较凉时才成为 binding。

## 6. 采集时的坑

- 采集期间注意：启动采集脚本会每 2 秒清空 tracing 缓冲，与手工 `trace` 抓取冲突（现象是"抓到 0 个事件"），
  需等其结束或改用其他缓冲。

---

# 策略本体是明文

`/data/vendor/thermal/` 下的策略文件**全部是明文**，日常降频的机制在此说清。

## 1. 目录构成

| 文件 | 大小 | 内容 |
|---|---|---|
| `decrypt.txt` | 6.7 KB | **当前激活场景的明文策略表**（289 行，30 个段落） |
| `thermal-qos-config` | 596 B | QoS 模式：`qos_mode=1`（Predict 模式）、`qos_enable=1`；注释称改动"下次温度更新生效" |
| `thermal-qos-parameters` | 1068 B | 传统模式的 温度区间×趋势 → QoS 等级(0-3) 映射表 |
| `thermal-qos-predict-parameters` | 1113 B | Predict 模式的映射表（多两列"预测温度区间"） |
| `thermal-global-mode` | 1 B | `0` |
| `thermal.dump` | 54 KB | **mi_thermald 实时决策日志**，每条含段落名、输出值、全部传感器输入 |
| `last_thermal.dump` | 458 KB | 上次运行的决策日志 |
| `report.dump` | 141 B | 热插拔与 GPU 当前档位 |
| `config/` | 空 | — |

## 2. 核心：SS 段落 = 温度 → 频率 直接表

`[SS-CPU0]`（decision 作用在 p0，polling 1000ms）：

```
sensor  VIRTUAL-SENSOR-FORMULA          ← 不是 cpu_therm
trig    25000 34000 37000 39000 40000 41000 42000 43000 44000 45000 46000 47000 48000 49000 50000
clr     23000 32000 35000 37000 39000 40000 41000 42000 43000 44000 45000 46000 47000 48000 49000
target  2745600 2745600 2361600 2227200 2227200 1670400 1670400 1555200 1555200 1324800 1324800 1113600 ...
```

`[SS-CPU6]`（p6）：

```
trig/target  25000→2668800  34000→2438400  37000→1862400  39000→1497600  40000→1267200 …
```

**三个关键结论：**

1. **天花板低于硬件最大值**：SS-CPU0 最凉档（25°C）即 **2745600**，SS-CPU6 为 **2668800**；
   而硬件 `cpuinfo_max_freq` 是 **3628800 / 4396800**。即 **mi_thermald 从最凉起就压掉一档以上，与温度无关**。
2. **主要降频在 37°C 之后**：SS-CPU0 的 37→2361600、39→2227200、**41→1670400（一次跨两档）**；
   41°C 是全表最陡的一跳。
3. **传感器是合成体感温度**，非 `cpu_therm`：

```
[VIRTUAL-SENSOR-FORMULA]  algo_type=formula  math=0  polling=2000
  sensors = VIRTUAL-SENSOR-FORMULA-{FRONT,BACK,LEFT,RIGHT,TOP}   ← 5 个方位传感器
```

这解释了此前"拿 cpu_therm / zone 温度对不上表"的困惑——驱动限频的是五方位合成值。

`trig`/`clr` 是升温触发/降温清除双阈值（滞后回差），故频率在两点间来回切换而非抖动。

## 3. 其他已读到的段落

| 段落 | 内容 |
|---|---|
| `[SS-LMH_CPU6]` | `device=cpu-cluster1`，`trig 25000` / `clr 23000` / `target 0`（即不限制；LMH 走硬件压力路径） |
| `[TEMP_AWARE]` | `algo_type=simulated`，`path=/sys/class/power_debug/temp_aware`，polling 2000 |
| `[MONITOR-SPECIAL-CPU-LIMIT]` | `trig 1 / clr 2`，`target 537600+1132800+1`，`reverse 1`（反向：触发时**放松**） |
| `[MONITOR-BAT]`、`[SIC-BAT]`、`[MONITOR-BCL]`、`[MONITOR-GPU]`、`[MONITOR-NPU]`、`[MONITOR-BACKLIGHT]`、`[MONITOR-WIFI-LIMIT]`、`[MONITOR-MODEM-*]`、`[MONITOR-TORCH-LIMIT]`、`[MONITOR-DDR-MIN-FREQ]`、`[MONITOR-DYNAMIC-TTJ]` 等 | 各类监视器/限制器，共 30 段 |

## 4. QoS 预测模式（`qos_mode=1`）

`thermal-qos-config` 注释给出三种模式：`0=Traditional`、`1=Predict`、`2=Predict table`；本机为 **1（Predict）**。
`thermal-qos-parameters`（传统）与 `thermal-qos-predict-parameters`（预测）都是
`温度区间 × 温度趋势 → QoS 等级(0-3)` 的规则表，趋势区间为 `[-6,-4] 快速降温 / [-3,0] 缓慢或稳定 / [1,3] 缓慢升温 / [4,6] 快速升温`，
按行优先匹配。预测表额外含"预测温度区间"两列。

## 5. `thermal.dump`：mi_thermald 的决策回放

每条形如（截断）：

```
10-05 01:21:16[SS-CPU0][VIRTUAL-SENSOR-FORMULA 43055] {[cpu0 1555200][sic_output 0][current 2030000]
  [brigntness 1490][pa_therm1 54662][...][battery 39900][cpu_therm 59687][...][cpu_nolimit_temp 0]}
```

字段依次为：时间戳、段落名、传感器与合成值、`{` 决策输出（如 `cpu0 1555200`）`}`、以及**当时的全部传感器输入**。
这使得"策略表 ↔ 实际输出"可以逐点核对，并可直接看出限频是由哪个传感器值驱动的。

## 6. 虚拟体感传感器的公式（已解出）

五个方位的权重与补偿见 `module/v3/daemon/internal/body/body.go`（取自原厂 normal 场景）。

用 `thermal.dump` 的 100 个真实样本反推 `math=0` 的语义（可用 `scripts/frozen/analyze_synth.py` 对 `data/thermal-config/thermal.dump.sample.txt` 重算），四种假设的误差：

| 假设 | 平均误差 | RMSE |
|---|---|---|
| **5 方位取最大** | **+140** | **477 (0.48°C)** |
| BACK 单方位 | -1174 | 3101 |
| FRONT 单方位 | -1634 | 1826 |
| 5 方位平均 | -1668 | 1837 |

→ `math=0` 最可能是**取 5 个方位的最大值**（即最热的那个面）。残余 0.48°C 的 RMSE 可解释为 5 个方位各自 2000ms 轮询的时间不同步。
样本例：实际 41225，BACK 方位算出 41222（差 0.003°C）。

### 主导传感器是 quiet_therm

**quiet_therm 在全部 5 个方位都是最大正贡献项**（权重 775–1140，超过 weight_sum=1000 本身），
其余传感器（尤其 `wifi_therm` 恒为显著负项）作为差分修正 → 这是典型的**热阻网络/多传感器融合模型**，
并非简单平均。设备侧 `quiet_therm = thermal_zone81`。

## 7. 策略表 → 实测 逐点验证（成立）

用 `decrypt.txt` 的 SS 表预测 `thermal.dump` 里的实际输出：

表预期与 dump 实际 cpu0 在 9 个温度点上 9/9 命中（33996–43414，覆盖 2745600 / 2361600 / 1670400 / 1555200 四档）。日常限频的完整因果链由此闭合：

```
物理传感器(7) → 5 个方位体感温度(加权和) → VIRTUAL-SENSOR-FORMULA(max)
   → SS-CPU0/6 按 trig 阈值查表(decrypt.txt) → target 频率
   → cpu_limits → freq_qos_update_request(FREQ_QOS_MAX) → policy{0,6}.scaling_max_freq
```

## 8. 干预空间（仅记录，未执行）

- **表本体**：`decrypt.txt` 是**运行时解密产物**，源头是 `/odm/etc/thermal-*.conf`（105 个场景文件，单个 3–7 KB）。
  改 `decrypt.txt` 很可能被下次解密覆盖；改源文件需处理其加密格式。与充电侧不同，**这里没有厂商预留的官方开关**。
- **天花板**：SS-CPU0/6 最凉档即 2745600 / 2668800，低于硬件 3628800 / 4396800 —— 这是"感觉一直被压着"的根因之一，
  且与温度无关。
- **体感模型**：限频目标是**控制握持表面温度**（体感），不是保护芯片（芯片保护由 LMH 硬件压力路径负责，见 `[SS-LMH_CPU6]`）。
  任何放宽都会直接转化为手感变热，且 41°C 档是全表最陡的一跳。


场景机制、`sconfig` 与全场景遍历三段在[daily-thermal-scenes.md](daily-thermal-scenes.md)。
