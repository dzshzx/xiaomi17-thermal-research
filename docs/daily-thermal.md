# 日常 CPU/GPU 降频侦察（进行中）

> 目标：在充电模块之外，找出"日常使用中 CPU/GPU 被压频"的可控杠杆。
> 方法：只读侦察 + 少量可回滚写值实验（均已还原）。原始笔记见 `archive/daily_thermal_recon.md`。

## 当前结论速览

**本文由六段依次追加**组成（编号各自从 1 开始），是研究过程的完整记录。
当前结论：

1. **不存在隐藏的固定上限**，所谓「2112 源头」是移动靶。
   `scaling_max_freq = min(所有 FREQ_QOS_MAX 请求)`，持有者**至少四类**：
   `mi_thermald`（主动、最活跃）/ `PERFLOCKSD` / 冷却设备驱动（空闲时不参与）/ Scene `@cpu_freqs_max`（天花板，较凉时才 binding）。
   这解释了"写高无效""释放冷却设备无效""数值漂移"等全部困惑观测。
2. **策略本体是明文**：`/data/vendor/thermal/decrypt.txt` 是当前场景的解密策略表，
   源头是加密的 `/odm/etc/thermal-*.conf`。
3. **性能台阶主要来自「场景」而非温度**：normal 下 p0 天花板 2745600、navigation 1900800、
   class0 1670400。场景由 `sconfig` 控制，写入 1 秒内生效；126 个索引中仅 22 个有效。
4. 早期把 2112000 归因于 Scene 档位配置，**启动采集不支持该判断为主因**
   （该窗口内 `scene-daemon` 出现 0 次）——见文末 §5 的模型修正。

**未结案**：一个未命名的周期性写入者（kworker 上下文，单请求在 policy max/min 间交替）；
`PERFLOCKSD` 与本模块的 min 竞争（只会更保守，不影响安全性）。

---

## 1. 机制（已确认）

- 日常 CPU 限频由 **mi_thermald** 管理，通道是 `/sys/class/thermal/thermal_message/cpu_limits`（写入格式 `cpuN <freq>`）。
  内核侧 `mi_thermal_interface` 的 `cpu_limits_store` → `freq_qos_update_request`；生效值反映在
  `/sys/devices/system/cpu/cpufreq/policy{0,6}/scaling_max_freq`。
- mi_thermald 对 `cpu_limits` 持有 8 个 fd（cpu0..7），温度状态变化时以 1–2s 粒度周期性写入。
- GPU：`/sys/class/thermal/cooling_device36`（type=gpu，cur_state 0..17，越大越限，mi_thermald 直接写）；
  旁路 `/sys/class/kgsl/kgsl-3d0/max_gpuclk`（rw）。
- 配置在 `/data/vendor/thermal/`（`decrypt.txt` = 当前激活场景明文，可见 SS-CPU0/6、MONITOR-GPU 目标表）；
  `/odm/etc/thermal-*.conf` 为加密场景文件（本仓库 `references/scene-config/` 含解密工作区产物）。

## 2. 实测结果

1. **写低有效**：`cpu0 1113600`、`cpu0 384000` → `scaling_max_freq` 立即变为对应值。
2. **写高无效**：`cpu0 2745600`、`cpu0 3628800` → p0 仍保持 2112000。kprobe 抓到写入确实发生（`fru val=2745600/3628800`），但被另一条约束压住。
3. mi_thermald 自身把同一 request 更新为 3628800 时读数亦不变 → 存在**第二绑定约束**（或驱动聚合语义）。
4. 冷却设备映射实测（写入生效，但全部被 2112000 顶住）：
   - c8（cpufreq-cpu0）：state 1..12 → 2112000；16→1670400；20→1228800；24→787200；27→384000；0→释放（仍 2112000）
   - c9（cpufreq-cpu6）：1、9 → 2112000；18→1977600；27→883200
   - c30（cpu-cluster0）：1、9 → 2112000；18→1440000；27→384000
5. 屏幕开关（Dozing→Awake→Dozing）不影响该上限。
6. 其他可写节点盘点：`cpu_nolimit_temp`（默认 49500）、`boost`、`special_cpu_limit`(10)、`temp_aware`(10)、`sconfig`(0)、`dynamic_tj`、`xpu_upper_level_limit`、`screen_state`、`usb_online`、modem/wifi/voice/torch 等。
7. 误查排除：`/sys/class/msm_performance` 不存在；`/sys/kernel/lmh_stats_*` 为 I/O error。

## 3. 持有者排查现状

- 全系统 fd 扫描：只有 mi_thermald 持有 `cpu_limits`（8 个 fd）；`vendor.qti.hardware`（thermal HAL）读 cpufreq 目录；scene-daemon 读 `scaling_cur_freq`。
- kprobe 证实写入发生，但读数被第二约束限制 → 该约束的持有者**此前未定位**。

### 新增线索：scene-daemon（2026-10-05 00:55 快照）

过夜监视日志 `data/fq_watch.log`（kprobe fqu，覆盖 uptime 9585–10649s，3252 行）中出现与当前生效上限完全一致的写入：

| 写入值 | 十进制 | 出现次数 | 写入者 |
|---|---|---|---|
| `0x261600` | 2496000 | 51 | `scene-daemon`（req=`…627240`） |
| `0x2bf200` | 2880000 | 51 | `scene-daemon`（req=`…627040`） |
| `0x203a00` | 2112000 | 4 | `scene-daemon` |
| `0x375f00` | 3628800 | 134 | kworker（= p0 最大档，属"无限制"类写入） |
| `0x465000` | 4608000 | 134 | 大于所有可用档位，疑为无限制哨兵 |

同一时刻实测 `policy0/scaling_max_freq = 2496000`、`policy6/scaling_max_freq = 2880000`，与 scene-daemon 写入的那两个 request 一一对应（两个不同 req 对象，符合 per-policy 请求模型）。
**推测**：第二约束很可能来自 scene-daemon 持有的 per-policy freq_qos 请求，而非 mi_thermald。**尚未验证**（需确认这些 req 的聚合关系、以及谁在 min 聚合中胜出）。

同一快照的其他状态：`cpu_limits` 节点当前为空文本；`cooling_device36 cur_state = 4`；在此状态下 p0/p6 上限（2496000 / 2880000）**低于**其最大档（3628800 / 4396800），即在空闲降温后仍存在一定封顶，且数值随场景变化。

## 4. 已部署的监视与采集

| 组件 | 位置 | 状态 |
|---|---|---|
| 过夜监视器 | `scripts/fq_watch.sh` → `data/fq_watch.log` | 运行中（pid 7039） |
| 开机早期探针注册 | `scripts/boot/95_fqboot_en.sh`（`/data/adb/post-fs-data.d/`） | 已部署 |
| 开机采集（5 分钟 fq 事件 + p0/p6 状态） | `scripts/boot/96_fqboot_dump.sh`（`/data/adb/service.d/`） | 已部署，触发文件已放置 |
| 触发文件 | `/data/local/tmp/thermal_work/fq_boot_capture.enable` | 存在；**待一次重启**以采集启动阶段数据（完成后脚本自动删除触发文件） |

## 5. 待验证的"温和开关"

- `cpu_nolimit_temp` 语义（默认 49500；写入被接受，与 SS 算法关联，需负载对比实验）。
- `/data/vendor/thermal/thermal-qos-config` 的 `qos_enable`（运行时注释称"改后下次温度更新生效"）。
- `thermal_message/boost`、`sconfig` 的模式切换效果。
- props：`persist.vendor.thermal.performance.boost`、`persist.sys.turbosched.thermal_break.enable`（需重启 daemon 才可能生效）。

## 6. 安全备注

- 任何"解除日常温控"都会明显改变散热、手感与续航；需要先定义激进程度与安全上限（分档、可回滚）。
- 侦察期间的残留状态：fqu/fqa kprobe 保留注册但已禁用、`tracing_on=0`、`cpu_nolimit_temp=49500`、充电模块 node=1（armed）、无残留负载进程。

> 说明：表中 `kworker/*` 属于延迟工作上下文，只能证明写入发生在内核线程里，无法据此认定真正的请求方；`scene-daemon` 出现在 fqu 的调用栈采样中，因此它是可直接落名的候选。

---

# 启动采集结果（2026-10-05 01:20 重启；此前"待一次重启"的项已完成）

设备于 01:20 重启，部署的一次性启动采集正常触发并收尾（采集完成后自动删除触发文件）。
产物已归档：`data/boot/fq_boot.log`（3719 行 freq_qos 事件）、`data/boot/fq_boot.log.state`
（150 条 × 2 秒的 p0/p6 采样，覆盖启动后 300 秒）、`data/boot/cdev_map_20261005.txt`（本次启动的冷却设备映射）。

## 1. 启动时的上限轨迹（`fq_boot.log.state`）

```
01:20:53 p0=3302400 p6=3398400   ← 启动初期，接近满频
01:20:55 p0=2112000 p6=3398400   ← 约 40 秒后开始被夹
01:20:57 p0=2611200 p6=3398400
01:20:59 p0=2745600 p6=3648000
01:21:01 p0=2112000 p6=3763200
01:21:11 p0=1670400 p6=1862400
01:21:23 p0=1555200 p6=1132800   ← 最紧
01:22:13 p0=1670400 p6=1267200
01:23:16 p0=1670400 p6=1267200
01:26:11 p0=2361600 p6=1862400   ← 随降温回升
```

要点：**上限不是固定值，而是随温度连续移动的**。启动后 ~30 秒内 p0 从 3302400 被压到 1.55–2.7M 区间，
此后随温度升降来回调整。2112000 只是这条轨迹上的一个**瞬时档位**，不是常驻上限。

## 2. 期间活跃的写入者（按进程名）

| 进程 | 写入特征 | 说明 |
|---|---|---|
| `mi_thermald` | 两个 req（每 policy 一个），值域覆盖整张频率表 | **与实测上限逐点吻合**（见下），是当前主动约束 |
| `PERFLOCKSD` | 每 CPU 成对注册 MIN=0 / MAX=0x7fffffff；后续写 1324800、2112000、2496000、3513600、4070400 等 | 此前未编目的**独立持有者**，且**会写 2112000** |
| `kworker/u32`、`kworker/u33` | 周期性成对写"policy 最大频 / 最小频" | 另一个每 policy 的请求对，见 §4（开放项） |
| `scene-daemon` | **启动采集窗口内 0 次** | 该窗口内完全不参与 |

`mi_thermald` 与实测的吻合证据（同一 req，时间 → 写入值 → 同时刻读到的上限）：

| 时间(uptime) | 写入 | 同时刻 p0 读数 |
|---|---|---|
| 60.8s | 1670400 | 1670400 |
| 68.8s | 1555200 | 1555200 |
| 97.4s | 1996800 | ~1996800 |
| 124.4s | 2496000 | 2496000 |
| 近况 | 2361600 | 2361600 |

## 3. 冷却设备不是当前约束（重要）

本次启动下**四个 CPU 相关冷却设备全部为 state 0**（即无限制）：

```
cooling_device0  cpufreq-cpu0   state=0/27
cooling_device1  cpufreq-cpu6   state=0/28
cooling_device32 cpu-cluster0   state=0/27
cooling_device33 cpu-cluster1   state=0/28
```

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

## 6. 运行状态与运维记录

- 充电模块 v1.0 开机自启正常：`engine.log` 记录 `01:20:53 [run] start … armed: node=1`，`status.sh` 显示 `node=1`、pid 4760 在跑。
- 启动采集脚本按设计一次性执行：完成 300 秒采样后**自动删除触发文件**，未残留。
- `fq_watch.sh` 过夜监视器**未能跨重启存活**（属预期，非守护进程）。已在 01:27 重新启动，
  旧日志改名保留为 `data/boot/fq_watch_boot1.log`（对应第一次启动后的观测段）。
- **运维教训**：冷却设备**编号跨重启不稳定**（本次启动 c8=cpu-hotplug7、c30=display-fps；
  上一启动 c8=cpufreq-cpu0、c30=cpu-cluster0），与 thermal zone 一样，脚本必须**按 type 名解析**，不能按编号索引。
- 采集期间注意：启动采集脚本会每 2 秒清空 tracing 缓冲，与手工 `trace` 抓取冲突（现象是"抓到 0 个事件"），
  需等其结束或改用其他缓冲。

---

# 突破：日常温控的策略本体是明文（2026-10-05 01:40）

此前只在 freq_qos 层追"谁持有上限"，从未打开 `/data/vendor/thermal/`。该目录下的策略文件**全部是明文**，
日常降频的机制在此一次性说清。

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

`VIRTUAL-SENSOR-FORMULA` 由 5 个方位传感器经 `math=0` 合成；每个方位是 **7 个物理传感器的加权和**（权重含负值）：

```
sensors     pa_therm1  charger_therm  pa_therm2  quiet_therm  wifi_therm  battery  cpu_therm   weight_sum  compensation
FRONT          -182        -80          80         1082         -360        35       340         1000        1704
BACK           -115       -138         124          775         -265       209       373         1000         212
LEFT           -215         -3         516          866         -369       -30        82         1000        3779
RIGHT          -130        -99          48         1140         -318        30       251         1000        1191
TOP            -195        -13         350         1065         -356       -74        84         1000        3290
```

用 `thermal.dump` 的 100 个真实样本反推 `math=0` 的语义，四种假设的误差：

| 假设 | 平均误差 | RMSE |
|---|---|---|
| **5 方位取最大** | **+140** | **477 (0.48°C)** |
| BACK 单方位 | -1174 | 3101 |
| FRONT 单方位 | -1634 | 1826 |
| 5 方位平均 | -1668 | 1837 |

→ `math=0` 最可能是**取 5 个方位的最大值**（即最热的那个面）。残余 0.48°C 的 RMSE 可解释为 5 个方位各自 2000ms 轮询的时间不同步。
样本例：实际 41225，BACK 方位算出 41222（差 0.003°C）。

### 主导传感器是 quiet_therm

按平均传感器值算各方位的加权贡献（占虚拟值比例）：

| 方位 | 主导项 1 | 主导项 2 | 显著负项 |
|---|---|---|---|
| FRONT | quiet_therm +113% | cpu_therm +44% | wifi_therm -42% |
| BACK | quiet_therm +80% | cpu_therm +48% | wifi_therm -30% |
| LEFT | quiet_therm +90% | pa_therm2 +62% | wifi_therm -42% |
| RIGHT | quiet_therm +122% | cpu_therm +33% | wifi_therm -38% |
| TOP | quiet_therm +112% | pa_therm2 +43% | wifi_therm -41% |

**quiet_therm 在全部 5 个方位都是最大正贡献项**（权重 775–1140，超过 weight_sum=1000 本身），
其余传感器（尤其 `wifi_therm` 恒为显著负项）作为差分修正 → 这是典型的**热阻网络/多传感器融合模型**，
并非简单平均。设备侧 `quiet_therm = thermal_zone81`。

## 7. 策略表 → 实测 逐点验证（成立）

用 `decrypt.txt` 的 SS 表预测 `thermal.dump` 里的实际输出：

| 虚拟体感温度 | 表预期 cpu0 | dump 实际 cpu0 | 命中 |
|---|---|---|---|
| 33996 | 2745600 | 2745600 | ✅ |
| 36798 | 2745600 | 2745600 | ✅ |
| 36965 | 2745600 | 2745600 | ✅ |
| 37105 | 2361600 | 2361600 | ✅ |
| 38995 | 2361600 | 2361600 | ✅ |
| 41225 | 1670400 | 1670400 | ✅ |
| 42197 | 1670400 | 1670400 | ✅ |
| 43055 | 1555200 | 1555200 | ✅ |
| 43414 | 1555200 | 1555200 | ✅ |

**9/9 命中**。日常限频的完整因果链由此闭合：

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

---

# 场景（Scene）机制：已查清（2026-10-05 02:00）

回答"场景怎么切换"。

## 1. 场景由索引编号，映射表是明文可解的

存在两级映射，均为**加密文件 + 运行时解密**，但 MT 的转换工作区已把三张表解开（见 `data/thermal-config/`）：

| 表 | 位置 | 作用 | 解出后 |
|---|---|---|---|
| 区域表 | `/odm/etc/thermal-region-map.conf` (224B) | 地区码 → 用哪张场景表 | 8 行（见下） |
| 基础表 | `/vendor/etc/thermal-map.conf` (4032B) | 场景索引 → 文件名 | 126 条 |
| gl 表 | `/odm/etc/thermal-map-gl.conf` | 同上（海外） | 243 条 |
| ind 表 | `/odm/etc/thermal-map-ind.conf` | 同上（印度） | — |

区域表内容（解出）：

```
2.11.0:thermal-map-gl.conf    2.19.0:thermal-map-gl.conf    2.12.0:thermal-map-gl.conf
2.11.1:thermal-map-gl.conf    2.29.0:thermal-map-ind.conf   2.22.0:thermal-map-ind.conf
2.11.2:thermal-map-gl.conf    2.21.1:thermal-map-ind.conf
```

**本机地区 = CN，不在此表中 → 回落到基础表 `/vendor/etc/thermal-map.conf`。**

## 2. 索引编号体系（从 gl 表归纳，243 条）

索引不是随便排的，而是编码了三层维度：

| 索引区间 | 含义 |
|---|---|
| 0–28 | 基础场景（0=normal、1=huanji、7=class0、11=video、15=camera、18=tgame、19=mgame、20=yuanshen/sphone） |
| 50–61 | `per-`（性能模式）变体 |
| 100–120 | `unfold`（折叠屏展开）变体 |
| 150–161 | `per-` + `unfold` |
| 200–220 | **`iec`** 变体（见 §4） |
| 250–261 / 300–320 / 350–361 | `iec`+`per-` / `iec`+`unfold` / `iec`+`per-`+`unfold` |
| 500–501 / 600–601 | `hp-`（高性能）/ `hp-`+unfold |
| 700–705 | cgame / cclassvideo / comp / recharge / winplay / speedometer |
| 800–801 | 上者 + unfold |
| 900+ | `demo-` 演示模式 |

## 3. 加密格式已确认（可用于校验身份）

密文长度 = **明文向上取整到 16 的倍数**（AES 分组填充）。两对已知样本验证通过：

| 明文 | 取整16 | 实际密文 |
|---|---|---|
| 4029 (thermal-map.conf) | 4032 | 4032 ✅ |
| 218 (thermal-region-map.conf) | 224 | 224 ✅ |

## 4. 当前激活场景 = `thermal-normal.conf`（索引 0）

推导链：

1. 地区 CN → 用基础表；
2. 基础表索引 0 = `thermal-normal.conf`；
3. `/data/vendor/thermal/decrypt.txt`（当前激活场景的明文）为 **6762 字节**，按填充规律其密文应为 `round_up(6762,16) = 6768`；
4. **全设备 `/odm/etc/` 中唯一的 6768 字节场景文件就是 `thermal-normal.conf`** —— 逐一核对过尺寸分布。

即：**当前跑的是"normal"基础场景**。且 `decrypt.txt` 的 mtime 为 01:21（本次开机时刻），此后未变。

关于 `ro.thermal.iec.enable=true`：基础表确有 `[200:thermal-iec-normal.conf]` 等条目，但 **`/odm/etc/` 下不存在任何 `thermal-iec-*.conf` 文件**，故 IEC 变体实际不可用；尺寸证据同样指向 normal。

## 5. 切换由前台应用驱动 —— 但本机缺少对应内核节点

mi_thermald 二进制中的相关字符串：

```
/sys/class/thermal/thermal_message/foreground_app_name     ← 读前台包名
/sys/class/thermal/thermal_message/boost_perapp_track
/sys/class/thermal/thermal_message/therm_log_enable
[thermal_log] foreground package read failed               ← 读取失败的日志
[thermal_log] package info:%s
thermal_log_app_switch / thermal_log_switch_mode / thermal_log_config_switch
scene_app / scene_info                                     ← 配置键
[thermal_log][config_track] set %s = (%ds + %ds), switch_count = %d
```

要点：

- **`foreground_app_name` 节点在本机不存在**（实际 40 个 `thermal_message` 节点中无此项），且内核模块
  `mi_thermal_interface.ko` 的字符串里**完全没有** foreground/perapp/therm_log —— 节点表由设备树生成
  （`of_parse_thermal_message`），本机 DT 未配置该特性。
- 因此 mi_thermald 走的是 "foreground package read failed" 分支。
  > ⚠️ **更正（2026-10-05）**：这不代表"切场景机制不生效"。场景实际由 **`sconfig`** 驱动，该节点存在且 PowerKeeper 正在写入（实测 sconfig 随前台应用变化）。`foreground_app_name` 仅用于**写日志**。详见 `scenario-switching.md`。
  `scene_app` / `scene_info` 也不在已解出的三张表中，应属未启用的配置键。
- 场景切换本身带**停留时长与切换计数**（`config_track` 的 `(%ds + %ds)` 与 `switch_count`），
  说明设计上是有滞回、防抖动的。
- `sconfig` 节点存在但值为 `-1`（未设置）；它是 mi_thermald 读取的场景相关节点之一。

**结论（后被修正）：自动切换在本机不可用，未观测到切换。**
> ⚠️ 更正：本节只说明「自动按应用切换」不可用；**手动强制场景的开关是存在的**（`sconfig`），见后文《场景切换开关找到了：`sconfig`》。

## 6. 这对"日常性能"意味着什么（重要）

不同场景的 SS 表差异**极大**，同一个 CPU 在不同场景下的天花板完全不同：

| 场景 | SS-CPU0 最凉档（p0 上限） | SS-CPU6 最凉档 |
|---|---|---|
| normal（当前） | 2745600 | 2668800 |
| NAVIGATION | **1900800** | 1747200 |
| CLASS0 | **1670400** | 2112000 |

（样例见 `data/thermal-config/scene-sample-NAVIGATION.conf`、`scene-sample-CLASS0.conf`）

也就是说：这套系统的设计意图是**按使用场景给性能设天花板**，而且某些场景的天花板低得惊人
（导航 1.9GHz、class0 1.67GHz）。本机因为场景切换未启用，一直吃的是 normal 那一档
（已低于硬件上限 3628800 / 4396800），而不是更低的导航/class0 档。

这也修正了对"降频"的直觉：日常性能的台阶**不是**来自温度触发，而是来自
"设备当前认为你在干什么"；温度只是在选定场景的表内做微调。

---

# 场景切换开关找到了：`sconfig`（2026-10-05 02:05）

上一节结论"本机场景固定为 normal、切换未启用"需要**重要修正**：自动切换确实不可用，但**存在一个手动强制场景的官方运行时开关**。

## 1. `sconfig` 就是场景索引

`/sys/class/thermal/thermal_message/sconfig`（`rw`，由 `mi_thermal_interface` 提供）直接对应
`thermal-map.conf` 的索引。写入后 **1 秒内生效**：mi_thermald 解密对应场景文件并覆盖 `decrypt.txt`。

实测（每次写入后立即读 `decrypt.txt`）：

| sconfig | 结果文件 | md5 | 大小 | 段数 | 实测 p0 上限 |
|---|---|---|---|---|---|
| **0**（normal） | `thermal-normal.conf` | `1a43c120…` | 6762 | 33 | **2745600** |
| **6**（nolimits） | `thermal-nolimits.conf` | `6424f6eb…` | 2324 | 12 | **3628800**（硬件满频） |
| **7**（class0） | `thermal-class0.conf` | `40416d36…` | 4432 | — | 1670400 |
| **10**（navigation） | `thermal-navigation.conf` | `86699ef0…` | 3569 | — | 1324800 |

两处交叉验证成立：
- 各 md5 与归档样例文件名中的哈希**逐位一致**（`NAVIGATION_86699ef0…`、`CLASS0_40416d36…`）；
- 生效的 p0 上限与该场景 SS 表首档吻合（navigation 表首档 1900800，实测被压到 1324800 属温度再降档）。

## 2. `-1` 的语义（易踩坑）

原始值 `-1` 表示"**未设置**"，而不是"恢复默认"。实测：在 nolimits 状态下写 `-1`，配置**保持不变**（仍是 nolimits）。
要回到默认必须**显式写 0**。本次实验按 `0 → -1` 两步还原，已逐项核对回开机基线
（`decrypt.txt` md5 `1a43c120…` / 6762 字节 / 33 段 / p0 2745600）。

## 3. nolimits 场景长什么样（厂商的"无限制"模式）

全文已归档：`data/thermal-config/scene-sample-NOLIMITS.conf`（2324 字节，仅 12 段）。关键差异：

```
[NOLIMITS-SS-CPU0]   trig 51000 / clr 49000 / target 537600      ← 只有一条！
[NOLIMITS-SS-CPU6]   trig 51000 / clr 49000 / target 883200
```

对照 normal 场景的 15 档表，nolimits **只剩单条规则**：51°C 以下完全不限频，51°C 才压到 537600。
即该场景通过"删掉绝大部分阶梯"来实现放开，而不是把阈值调高。

其余仍保留：`MONITOR-GPU`/`BACKLIGHT`/`TORCH`/`TEMPERATURE_STATE`/`SIC-BAT` 等监视器照旧，
`DYNAMIC-TTJ` 反而更严（`reverse 1`，trig 95000）。**即 nolimits 只放开 CPU 频率这一项。**

## 4. 场景通知链（内核侧）

```
mi_thermal_interface（持有 sconfig 等 40 个节点）
        │  mca_smartchg_set_scene()          ← 依赖关系已由 /proc/modules 证实
        ▼
mca_smart_charge（/dev/smart_charge_cdev，ioctl 通信）
   场景判定依赖：active_stat / online / screen_state / posture / smart_sic_mode
   日志：[mca_smart_charge] set scene: %d:%d => %d
        / report scene: %d => %d
        / unsupport scene: %d        MCA_SMARTCHG_SCENE=%d（上报）
```

`/proc/modules` 依赖行：`mca_smart_charge … depends=…,mi_thermal_interface,…`；
`mi_thermal_interface` 字符串表中含 `mca_smartchg_set_scene`（导入符号）。

## 5. 对"干预空间"的意义 —— 这就是那个"温和开关"

与充电侧的 `wired_thermal_remove` 同类：**厂商自带的运行时开关、可回滚、重启归零**。
日常 CPU 限频因而有一条不用改文件、不用碰内核的入口：

```
echo 0  > /sys/class/thermal/thermal_message/sconfig   # normal（默认）
echo 6  > /sys/class/thermal/thermal_message/sconfig   # nolimits（放开 CPU 限频）
# 还原：echo 0 再 echo -1（写 -1 本身是 no-op，用来恢复节点读数）
```

但性质比充电侧**更粗**：它不是改一个限流通道，而是**整份替换温控策略**，会连带改变
GPU/modem/充电/亮度 等各项限制，不只是 CPU。且 nolimits 之上仍有两层保护：
51°C 的 CPU 兜底、以及 LMH 硬件压力路径（`[SS-LMH_CPU6]`）。

## 6. 本次实验的写入与还原（留档）

- 写入序列：`sconfig = 10 → 7 → 6 → -1 → 0 → -1`；每次写入后 `decrypt.txt` 均随之改变。
- 最终状态与开机基线**完全一致**：`sconfig=-1`、`decrypt.txt` md5 `1a43c120…`、6762 字节、33 段、p0=2745600。
- 全为运行时开关，未修改任何文件；重启亦会恢复默认。

---

# 全场景遍历：126 个索引的实测天花板（2026-10-05 02:10）

用 `sconfig` 逐个写入并读取解密结果，遍历了基础表全部 126 个索引，得到**本机实际可用的场景全表**。
原始数据：`data/thermal-config/scene-index-map.txt`；脚本：`scripts/scan_scenes2.sh`。

## 1. 只有 22 个索引有效，其余 104 个回落 normal

**104 个索引回落到 `thermal-normal.conf`**（判据：解密结果 md5 = `1a43c120…`、6762 字节、33 段）。
原因：基础表列出了 `unfold`（折叠屏）、`iec`、`demo` 等变体，但**本机 `/odm/etc/` 下并无对应文件**
（pudding 是直板机；`iec` 变体文件此前也确认不存在）。回落是静默的——写进去不报错，只是拿到 normal。

## 2. 有效的 22 个场景及其 CPU 天花板

`cap` = 该场景 SS 段 target 的最大值，即**设备最凉时该场景允许的最高频率**：

| idx | 场景 | 段数 | cap p0 | cap p6 |
|---|---|---|---|---|
| **0** | **normal（默认）** | 33 | **2745600** | **2668800** |
| 1 | huanji | — | 2112000 | 1977600 |
| 5 | phone | — | 1113600 | 1017600 |
| **6** | **nolimits** | 12 | *见 §3* | *见 §3* |
| 7 | class0 | — | 1670400 | 2112000 |
| 9 | arvr | — | 1324800 | 1497600 |
| 10 | navigation | — | 1900800 | 1747200 |
| 11 | video | 21 | 1900800 | 2112000 |
| 14 | videochat | 22 | 2112000 | 2112000 |
| 15 | camera | 20 | 2112000 | 2880000 |
| 16/17 | 4k | 20 | 2112000 | 2880000 |
| 18 | tgame | 17 | 998400 | 1017600 |
| 19 | mgame | 17 | 998400 | 1017600 |
| 27 | charge | 22 | 2496000 | 3648000 |
| 57 | per-class0 | 21 | 1670400 | 2112000 |
| 61 | per-video | 21 | 1900800 | 2112000 |
| 500 | hp-normal | 23 | 2112000 | 2438400 |
| 501 | hp-mgame | 20 | 1670400 | 1267200 |
| 700 | cgame | 18 | 1440000 | 1862400 |
| 701 | cclassvideo | 22 | 2361600 | 2438400 |
| 703 | recharge | 24 | 2745600 | **2880000** |
| 705 | speedometer | 21 | 1785600 | 1977600 |

## 3. 最重要的结论：没有"更高性能"的场景可选

**normal 的 2745600 / 2668800 已经是全部常规场景里最高的。**

更反直觉的是，那些听起来该更快的场景，天花板**反而更低**：

- `hp-normal`（高性能）2112000 < normal 2745600
- `hp-mgame` 1670400
- `cgame` 1440000、`tgame` / `mgame` 只有 **998400**
- `arvr` 1324800、`phone` 1113600

这说明厂商的场景设计意图**不是"给不同场景分配不同性能等级"，而是"针对特定使用场景限制发热"**
（游戏要长时间玩、导航要长时间亮屏，所以天花板压得更低）。

唯一例外是 `703 recharge`（充电态），p6 天花板 2880000 略高于 normal 的 2668800。

## 4. 关于 nolimits（idx 6）的读数说明

上表对 nolimits 标"见 §3"是**故意**的：本表的 `cap` 取"SS 段 target 最大值"，而 nolimits 的 SS 段**只有一条规则**：

```
[NOLIMITS-SS-CPU0]  trig 51000 / clr 49000 / target 537600
```

其语义是"**51°C 以下完全不限频**，51°C 才压到 537600"，而不是"天花板 537600"。
用本表口径读它会产生**相反的理解**——所以单列说明。nolimits 是唯一突破 normal 天花板的场景，
因为它的实现方式是**删除整张阶梯表**，而不是把档位调高。

## 5. 本次遍历的写入与还原

- 写入：对 126 个索引依次 `echo <idx> > sconfig`，每次等待 1.2 秒后读取解密结果。
- 结尾自动执行 `echo 0` 然后 `echo -1`。
- 最终核对：`sconfig=-1`、`decrypt.txt` md5 `1a43c1202dab6045e4ee37e14263e823`、6762 字节、33 段、
  p0=2745600 —— **与开机基线完全一致**。
- 全程仅写 `sconfig` 这一个运行时节点，未修改任何文件。
