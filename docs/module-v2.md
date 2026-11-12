# 模块 v2.0：运行 + 充电双曲线温控（2026-10-05）

## 当前结论速览

线上v3.0.0（2026-11-06，守护改为Go静态二进制xtcd），配置项、单位、状态字段与配置层约定沿用本页；v3相对v2的行为变化见[daemon-v3.md](daemon-v3.md)「三处行为变化」与「真机验收后追加的五处变化」。本页提到的run.sh/run_core.sh/run_layer.sh是v2时期的实现位置，shell版源码已删除，对应Go包见module/v3/CLAUDE.md。各版本变化见[CHANGELOG](../CHANGELOG.md)；交付身份和验收统一见[safety-audit.md](safety-audit.md)。

2026-10-12已正式发布v2.0.14并以线上资产原子替换本机模块（[发布验收](../data/releases/v2.0.14/README.md)），运行逻辑与overhead-f6562e70候选一致：保持阈值、两秒等待、安全读回及状态字段不变，优化数字节点读取与同载荷常态批量校验；每次到期重新计算三组哈希，失败仍走逐文件恢复，所有权落盘与待重启补做保留。现场CPU与状态间隔、同值重载、验证范围及身份见[守护开销](daemon-overhead.md)。

| 项 | 当前行为 |
|---|---|
| CPU | 温度:性能核[/Prime]；单位kHz；Prime省略时同state跟随；显式单簇0不限制 |
| CPU回原厂 | 由独立RUNTIME_WITHDRAW控制；旧单值零档兼容仍待完善，当前解析器会跳过该项 |
| GPU | 温度:频率Hz；0映射state0；GPU_WITHDRAW用于回原厂；默认关闭 |
| 充电 | 原厂模式force=0/WTR=0；放行force=0/WTR=1（仅曲线无合法档位时）；限流force=1、value读回匹配/WTR=0 |
| 失败/关闭 | 充电关闭、总开关关闭、缺温度、台账/写入失败恢复原厂；恢复失败显示error |
| 重载 | 约2秒检测秒级mtime；GPU删项后重置默认；并发/同秒变更仍有局限 |
| 空值 | 值留空与缺项同义，均用load_conf内置默认；WebUI按同一默认表显示生效值 |
| CPU上限写入 | 两簇cur_state写入并读回一致后才写cpu_nolimit_temp；否则撤豁免、rt_desc=error、下一轮重试 |
| 芯片温度失读 | 芯片传感器无有效读数时不计冷却：保护中保持保护，否则tj_state=fault并回95000 |
| 撤下后恢复确认 | dynamic_tj读回95000与mi_thermald重启确认未完成时报layer=error:restore，30秒重试；阈值每次重试都回写，服务重启连续失败按机会退避（约30/60/120/240/300秒封顶）；部分撤下（error:revert）时已删文件立即重启服务，未确认的并入待恢复 |
| 待恢复落盘与重载 | 待恢复写入$DATA/layer.pending（dtj=、td=），确认后删除；新守护启动读回并按layer=error:restore补做，卸载也补做。接管/切换载荷后服务重启未确认同样记为待重启（state layer_reload=1，WebUI“待生效”），30秒复核按同一退避重试。已在待重启时新删文件不清零退避；本轮新放、目标原本不存在的文件被撤下不算需要重启 |
| 共享节点所有权 | 电池保险丝、退出清理、模块目录消失只在RT_ACTIVE=1时清零CPU冷却设备、GPU_ACTIVE=1时清零GPU冷却设备，交还未确认时只撤cpu_nolimit_temp；新守护以RT_REL=1起步，首轮只撤可能残留的豁免。ctl restart强杀后另撤force_active/WTR/豁免并按state.txt的layer回写95000 |
| 退出途中的待恢复 | 动服务已加载的温控文件前先把“需重启服务”写入layer.pending，只撤本轮新放的文件不算；cleanup退出时也保存待恢复。ctl restart强杀后不删守护锁，复查到已有别的守护时不恢复、不另起实例 |
| 启动失败 | 等不到WTR节点退出前先撤豁免并撤下配置层（layer_sync 0），再删锁退出 |
| 临时文件清理 | 本模块.xtc.*.tmp在接管、所有撤下/跳过路径与卸载时清理，他人隐藏文件不动 |
| 载荷复制 | 先写同目录隐藏临时名，核对哈希后改名；中途失败不留半文件 |
| 配置值空白 | 配置项名与值去掉首尾空格/制表符/CR，只剩空白等同缺项 |
| 交还原厂确认 | cpu_nolimit_temp读回0才记为已交还；否则rt_desc=release_error并每轮只重试该节点，冷却设备只在首次交还时归零 |
| 所有权记录 | 恢复清单确认写入后才放文件；写不进报layer=skip:record_failed，30秒重试 |
| 配置层撤下 | 撤下前先回95000；删不净报layer=error:revert并30秒重试；所有权=模块清单∪数据目录记录（保留仍在场的旧载荷条目） |
| 电池保险丝 | 恢复充电，芯片降频温度暂回95°C；默认（FUSE_CPU_KEEP=1）保留CPU/GPU曲线，=0时撤CPU/GPU；TRIPPED期间可从tdie来源升级为batt |
| CP die保险丝 | 恢复充电；CPU/GPU继续按体感曲线工作 |
| re-arm | tdie看CP阈值；batt看电池及可读CP阈值；同时要求低于对应上限（FUSE_TEMP/TDIE_FUSE），满足持续时间后恢复；WebUI要求上限高于恢复温度 |
| boost | 独立开关；启用时校核为1，关闭时为0；退出尝试恢复1 |
| 配置层 | TJ_LAYER=1：/odm/etc哈希一致才放置删DYNAMIC-TTJ段的载荷并重启mi_thermald；他人文件或其他温控模块在场则skip；撤下只删本模块哈希的文件 |
| 芯片降频温度 | 持有dynamic_tj=TJ_TARGET（80000..105000）；TJ_GUARD持续TJ_GUARD_HOLD秒退回95000，低于TJ_GUARD_REARM持续TJ_GUARD_COOL秒恢复；电池跳闸及退出回95000 |
| GPU场景限频 | GPU_STOCK_OFF=1用去专用GPU段载荷；电池保险丝且FUSE_CPU_KEEP=0时换回保留GPU段载荷 |
| 充电回差 | CHARGE_HYST（0.1°C，默认10，上限50）：升温立即进档，降温低于档阈值减回差才放松 |

完整默认曲线以守护的默认值（`module/v3/daemon/internal/conf`，`sh ctl.sh defaults` 输出）为实现源；示例：

```text
RUNTIME_CURVE=420:0/0 460:3187200/4262400 500:2745600/3859200 540:2227200/3129600 570:1900800/2880000
RUNTIME_WITHDRAW=570
GPU_ENABLE=0
CHARGE_CURVE=400:18400 450:8000 480:5000
FUSE_TEMP=480
TDIE_FUSE=850
```

运行值是请求上限，最终结果还受其他QoS/固件客户影响。内置标定表为freq_table.conf（CPU kHz）与gpu_freq_table.conf（GPU Hz）。thermal_zone温度为m°C，电池及CP温度为0.1°C。

WebUI桥接契约为`window.ksu.exec(command, optionsJsonString, callbackName)`，回调`(errno, stdout, stderr)`；调用时取桥接对象。界面验证和故障边界见验收台账。安装、升级和回滚执行[发布流程](release-flow.md)。

## 设计与标定说明

以下为设计与标定说明；带日期的实测是当时快照，现行默认值与故障语义以速览和验收台账为准。

v1.0 只做了一件事：开机置 `wired_thermal_remove=1` + 双保险丝回退。
v2.0 在此之上加了**两条可运行时调整的温控曲线**，把"是否放宽"从二值开关升级为分级策略。

## 1. 运行侧：替代式 CPU 频率曲线

### 为什么是"替代式"
`scaling_max_freq = min(所有 FREQ_QOS_MAX 请求)`。原厂 mi_thermald 通过 SS 表持有 2745600 的请求，
**模块无法在叠加语义下突破它**（只能更保守）。v2.0 的做法：

1. 写 `cpu_nolimit_temp = RUNTIME_TRIGGER`（默认 51000）→ mi_thermald 豁免 SS 表限频；
2. 模块自己通过 `cpu-cluster0` / `cpu-cluster1` 冷却设备的 `cur_state` 施加曲线，成为唯一下限来源。

代价：模块成为唯一限频者，因此必须自带保险丝（见 §3）。

### 曲线语义
`RUNTIME_CURVE` = `温度(0.1°C):性能核上限[/Prime核上限]`，空格分隔。每档温度是该档的**上界**（v3.0.3 起，与充电曲线相同）：按温度升序（同温度取最后书写的一条），体感温度 <= 某档温度即用该档，比首档凉按首档，高于末档仍按末档，直到 `RUNTIME_WITHDRAW`（`curve.UpperIndex`）。想让低温段不限制，首档写 `0/0`。
- 回差 `RUNTIME_HYST`（`curve.UpperHyst`）：升温越过档温立即进下一档；降温要降到更松那一档的温度减回差及以下才放宽。

- 两个簇**独立可选**：性能核 = `cpu-cluster0`（28 档），Prime 核 = `cpu-cluster1`（29 档）。
- Prime 核值**省略**时按与性能核**相同的 state 索引**跟随（例如 3187200 ↔ 4262400）；
  写成显式值则完全独立。实测两簇互不影响（只压其一，另一簇的 `scaling_max_freq` 不变）。
- 单簇值 `0` = 该簇不限制（保留 `cpu_nolimit_temp` 豁免，不设 cap）；两簇都写 0 的档 desc 与日志记为 `nolimit`。
- `RUNTIME_WITHDRAW` = 体感达到该温度后交还原厂（`cpu_nolimit_temp=0` + 两簇 cdev 归零）；`0` = 不交还。
  单独成项的原因：`cpu_nolimit_temp` 是**全局**节点，交还必然同时影响两簇，无法只作用于一个簇。

旧格式（单值）仍可解析；单值 0 条目（如旧末档 `570:0`）被跳过，不当作不限制，也不触发交还；过热交还只由 `RUNTIME_WITHDRAW`（默认 570）控制。

出厂默认：

```
RUNTIME_CURVE=420:0/0 460:3187200/4262400 500:2745600/3859200 540:2227200/3129600 570:1900800/2880000
RUNTIME_WITHDRAW=570
```

| 体感温度 | 结果（性能核 / Prime 核，kHz） |
|---|---|
| ≤ 42.0°C | 满频（首档 `0/0`，不设 cap） |
| 42.1–46.0°C | 3187200 / 4262400 |
| 46.1–50.0°C | 2745600（≈原厂）/ 3859200 |
| 50.1–54.0°C | 2227200 / 3129600 |
| 54.1–56.9°C | 1900800 / 2880000 |
| ≥ 57.0°C | 撤回原厂（由 `RUNTIME_WITHDRAW` 控制） |

### 冷却设备标定表（必读，不能公式推）
标定表存放于 `module/v3/freq_table.conf`，是该表的**唯一来源**：
`run.sh` 启动时读取它做「目标频率 → state」映射，`ctl.sh freqs` 把它输出给 WebUI 生成下拉选项。
因此新增/修正档位只需改这一个文件，守护与界面自动同步。

`state 0 = 最高频`，两张表都是降序，且**与 `scaling_available_frequencies` 不一致**：

| state | cpu-cluster0 (policy0) | cpu-cluster1 (policy6) |
|---|---|---|
| 0 | 3628800 | 4608000 |
| 1 | 3513600 | 4512000 |
| 2 | 3398400 | 4396800 |
| 4 | 3187200 | 4262400 |
| 7 | 2745600 | 3974400 |
| 14 | 1900800 | 2668800 |
| 27 | 384000 | 883200 |
| 28 | —（共 28 档） | 768000（共 **29** 档） |

- p6 表含 `4608000` / `4512000` 两档，**不在** `scaling_available_frequencies`（该表最大 4396800）。
  它们**是驱动原生的频率档位**，只是被驱动归类在 boost 频率表里，见下方「boost 频率」一节。
- `cpufreq-cpu0` / `cpufreq-cpu6` 这两个 cdev 与 cluster 系列作用于同一 policy，
  但实测逐档写入时 `cpufreq-cpu0` 的前 5 档读数自相矛盾（s0=3033600、s1–s4 卡在 3187200）。
  → **v2.0 只用 `cpu-cluster0` / `cpu-cluster1`**，单一通道，避免请求互相干扰。
- p6 与 p0 **按同一 state 索引同步降级**（不是按频率等价查表）：
  否则曲线值 3628800 在 p6 表里会被吸附到 3398400，性能核被多降一档（这是实测抓到的 bug）。

### 体感温度：模块自行合成
原厂限频目标是**握持体感温度**，不是芯片温度。体感值没有 sysfs 节点，v2.0 直接复现原厂公式。

**关键事实（实测）：`[VIRTUAL-SENSOR-FORMULA-*]` 全设备只在 `thermal-normal.conf` 里定义一次。**
写入 `sconfig=6/11/7` 后取回的 `decrypt.txt` 中，定义块数量均为 **0**（它们只是 `sensor VIRTUAL-SENSOR-FORMULA` 的引用方）。
→ 权重是**全局单例、与场景无关**，可以硬编码。

| 方位 | pa_therm1 | charger_therm | pa_therm2 | quiet_therm | wifi_therm | battery | cpu_therm | comp |
|---|---|---|---|---|---|---|---|---|
| FRONT | -182 | -80 | 80 | 1082 | -360 | 35 | 340 | 1704 |
| BACK | -115 | -138 | 124 | 775 | -265 | 209 | 373 | 212 |
| LEFT | -215 | -3 | 516 | 866 | -369 | -30 | 82 | 3779 |
| RIGHT | -130 | -99 | 48 | 1140 | -318 | 30 | 251 | 1191 |
| TOP | -195 | -13 | 350 | 1065 | -356 | -74 | 84 | 3290 |

算法：`每方位 = Σ(权重×传感器)/1000 + comp`，**体感 = 五者取最大**。
传感器与公式同在**毫摄氏度(m°C)**域；对外统一换算为 0.1°C 以匹配配置阈值。

> 单位陷阱：`thermal_zone*/temp` 是 m°C（`quiet_therm=36328` → 36.3°C），
> 而 `battery/temp` 是 0.1°C（`338` → 33.8°C）。早期v2.0开发曾实测发现单位混用：
> 未换算时体感算出 35986（=3598.6°C）直接命中"撤回"档。

7 个传感器全部按 `type` 名解析（编号跨重启不稳定），任一不可读时用 35000(35.0°C) 中性值兜底。

### 设定的是「上限」而非「定频」

曲线写入冷却设备 `cur_state` → 经 freq_qos 的 MAX 请求 → 限制 `scaling_max_freq`。
它只压低/抬高**上限**，不设定下限，因此 governor 仍可自由调频。

实测（上限设 3187200，观测 12 秒的 `stats/time_in_state` 增量）：

```
787200 678 | 883200 111 | 998400 52 | 1113600 35 | 1228800 24 | 1324800 24
1440000 14 | 1555200 30 | 1670400 12 | 1785600 6 | 1900800 11 | 1996800 6
2112000 44 | 2227200 10 | 2361600 10 | 2496000 48 | 2611200 3
2745600 17 | 2899200 4 | 3033600 5 | 3187200 55
```

共用到 21 个档位、最高正好卡在 3187200，且大部分时间停留在低频（787200 占 678 jiffies）。
`scaling_cur_freq` 亦在 787200 ~ 2112000 间浮动。
→ **省电行为完全保留**，模块只是削掉温度不允许的高频段。

> 本模块不提供「定频」（锁 min = max）。那会显著增加功耗与发热，且与原厂动态调频策略冲突。

### boost 频率：4608000 / 4512000 的来源（已查明）

policy6 目录里有一个独立的频率表节点 `scaling_boost_frequencies`：

| | policy0（CPU 0-5，性能核） | policy6（CPU 6-7，Prime 核） |
|---|---|---|
| `cpuinfo_max_freq` | 3628800 | **4608000** |
| `scaling_available_frequencies`（常规档） | 28 项，最大 3628800 | 27 项，最大 4396800 |
| `scaling_boost_frequencies`（boost 档） | 空 | **4512000 4608000** |
| 合计 | 28 档 | **29 档** ← 与冷却设备表一致 |

`/sys/devices/system/cpu/cpufreq/boost` = `1`（启用）。

**这两档是原生的，不是本模块添加的**：与 `scaling_available_frequencies` 并集后共 29 档，
数值连续无空洞，恰好等于 `cpu-cluster1` 冷却设备的 `max_state + 1`（29）。
驱动把它们单独放进 boost 表，因此不出现在常规 available 列表里。

**需 boost 启用才可使用**（实测）：把 `/sys/devices/system/cpu/cpufreq/boost` 写 0 后，
`cpuinfo_max_freq` 与 boost 列表数值都不变，但在不限制冷却设备的情况下
`scaling_max_freq` 最高只能到 4396800（而非 4608000）。写回 1 即恢复。

因此 `cpu-cluster1` 冷却设备的 29 档 = 27 个常规档 + 2 个 boost 档，
`cpuinfo_max_freq` 之所以是 4608000 而不是 4396800，也是因为把 boost 档算进去了。

**实测证实 4.6GHz 真实可达**（`stats/time_in_state` 累计停留）：

```
policy6: 4608000 -> 5775 jiffies
         4512000 ->  293 jiffies
         4396800 -> 1610 jiffies
```

即这些频率确实被使用过，不是纸面参数。

### 硬件规格对照

本机两簇 MIDR 不同（`0x512f0021` / `0x513f0021`），确认是两类核心：

| 簇 | 核心 | 可用核心 | 标称最高 | 硬件上限 |
|---|---|---|---|---|
| policy0 | Performance（Oryon） | CPU 0-5（6 核） | 2745600（原厂 SS 表） | 3628800 = 3.63 GHz |
| policy6 | Prime（Oryon） | CPU 6-7（2 核） | 2438400（原厂 SS 表） | 4608000 = 4.6 GHz |

与 SM8850（骁龙 8 Elite Gen 5）的公开规格一致：**2× Prime @ 4.6GHz + 6× Performance @ 3.63GHz**。

> 本模块**不做超频**。它只是解除厂商的*温度*限频，让设备在温度允许时用到
> 硬件本来就标定好的高频档（`cpuinfo_max_freq` 以内）。所有被写入的频率值
> 都来自驱动自己的频率表，没有超出 `cpuinfo_max_freq` 的任何取值。

## 2. 充电侧：分级电流上限

- 杠杆：votable `curr_max` 的 `force_val` + `force_active=1`。
  实测 `force_active=1` 后选举层被完全接管：`effective=DEBUG_FORCE_CLIENT type=Min v=<force_val>`，
  channel / adapter / jeita 三个投票者全部被忽略。
- 曲线语义：`温度(0.1°C):电流上限(mA)`，每档温度是该档的上界：按温度升序（同温度取最后书写的一条），
  电池温度 <= 某档温度即用该档（取第一个满足的），比首档还凉按首档，高于末档仍按末档，直到保险丝接手（`curve.ChargeBand`）。
  某档 `0` = 这一段回原厂（`force_active=0` + `wired_thermal_remove=0`）。
- 回差 `CHARGE_HYST`：升温超过某档温度立即进入下一档；降温要降到更松那一档的温度减回差及以下才放宽。
- **自动钳位**：写入前读 `adapter` 投票（`CHARGE_CLAMP=1`）：en=1 时取 min，避免超出适配器规格；en=1 且 v=0 时不强制、交给系统（档位记录保留，按回差恢复）；en=0 或找不到时不钳位。
- **与原厂温控投票的关系（用户决定，2026-10-08，issue #1 C1）**：限流期间 jeita / thermal 等投票不参与，曲线值高于它们时以曲线为准（例如电池 44–45°C 时 JEITA 实测约 8.1A，曲线可给更高电流）。这是有意保留的设计，电池过热保护（FUSE_TEMP）和固件 48°C 快充门控仍在。
- **首档以下的系统保护**：force 会让台账忽略 jeita 等投票，而曲线在首档以下也封顶，所以电池温度低于首档时，写入值再钳到 `jeita` 与 `sw_ocp` 投票（en=1 时取 min，v=0 时交给系统），保留低温段原有的电池温度保护；首档及以上按上一条决定，以曲线为准。
- 放行（`wired_thermal_remove=1` + `force_active=0`）只在曲线没有合法档位时出现；WebUI 与 `ctl` 都要求至少一档。

出厂默认：

```
CHARGE_CURVE=400:18400 450:8000 480:5000
```

| 电池温度 | 结果 |
|---|---|
| ≤ 40.0°C | 限 18400mA（再按充电器、电池温度保护与过流保护钳位） |
| 40.1–45.0°C | 钳位后限 8000mA |
| > 45.0°C | 钳位后限 5000mA，直到 FUSE_TEMP 保险丝交回原厂 |

### 停充档不用 `force_val=0`
标定实测（11:27–11:28，实时充电）：写 `force_val=0` 后 `effective=DEBUG_FORCE_CLIENT v=0`，
但设备**仍在充电**（`status=Charging`，-1.07A）。
该次 SOC=98–99%，处于恒压段，实际电流（1.0–1.5A）远低于所有测试值，
**无法区分"0 = 停充"还是"0 = 无限制"**。因此 v2.0 的"停充"一律用**回退原厂**实现（语义确定）。

> 待办：放电到 <85% 后重跑 `data/calibration/calib_forceval.sh`，确定 force_val 的单位与实际约束力。

## 2b. 省电开关：系统 boost（独立项，不属于曲线）

`BOOST_ENABLE`（默认 `1`）控制 `/sys/devices/system/cpu/cpufreq/boost`。
**刻意做成独立开关而非曲线的一部分**：它是全局节点，两簇都受影响，
塞进曲线会让按簇的语义变复杂；而且它对温度的边际作用远小于降频，
定位是「用户主动的省电选项」。

| BOOST_ENABLE | 内核节点 | Prime 核（CPU 6-7）可达上限 |
|---|---|---|
| `1` | 1 | 4608000 |
| `0` | 0 | **4396800** |

实测（强制要求最高档时观察 `scaling_max_freq`）：

```
boost=1            -> p6 scaling_max = 4608000
boost=0            -> p6 scaling_max = 4396800   （4.6G / 4.512G 被拦住）
再写回 boost=1      -> p6 scaling_max = 4608000
```

行为约定：

- 关闭后**不影响已设定的频率曲线**，曲线照常生效，只是 Prime 核的可选上限少两档。
- 与保险丝**不联动**：关闭 boost 本身更保守（峰值功耗更低），没有理由在过热时把它打开。
- 内核节点**重启归默认**，需要守护重写。守护在启动与每次循环检查（每轮固定等待2秒，再执行工作），
  被外部改动会自动写回（实测：手工改回 1 后 5 秒内被改回 0）。
- 退出（`kill`/`trap`）、配置改为启用、模块目录消失、`ENABLE=0` 时**均还原为 1**，不留残留。
- **`BOOST_ENABLE=1` 时也每轮校核**：读到非 1 即写回 1（有性能工具在 powersave 档写 `0` 且不恢复），
  按值去重记日志（`boost: corrected 0 -> 1 (外部改动且无人还原)`）。
  读到空值时不动作，避免读失败导致误写。

## 2d. GPU 上限曲线（独立项，默认关闭）

`GPU_ENABLE`（默认 `0`）控制 GPU 冷却设备的上限。**默认关闭**：GPU 侧的收益面比 CPU 窄
（日常负载只用 160-382MHz，见 `gpu-thermal.md`），只有游戏/图形密集应用会撞到上限，
所以定位是"可选增强"而非默认行为。

- 曲线：`GPU_CURVE=温度(0.1°C):频率(Hz)`，选档与回差同运行侧（每档温度是上界，比首档凉按首档、高于末档仍按末档，到 `GPU_WITHDRAW` 为止）；值 `0` = 不限（写 state0，desc 为 `nolimit`）。
- 施加对象：冷却设备 `type=gpu`（内核 `qti_devfreq_cdev`），缺失时退化到 `type=kgsl`（专有，语义等价）。
- `GPU_WITHDRAW`：体感达到该温度后交还原厂（默认 `0` = 不交还）；保险丝触发时**同步交还**。
- 频率档位来源 `gpu_freq_table.conf` 的 `G0=`（18 档降序，**state 就是下标**，
  与 CPU 侧不同：没有 boost 档、没有隐藏档）。`ctl.sh gpfreqs` 输出给 WebUI 做下拉。
- **必须每轮重写**：原厂 `MONITOR-GPU` 每 1 秒按体感与场景改写同一个 cdev，
  而场景切换会立即改写（`cgod` 等档位与温度无关），所以只写一次必被覆盖。
- 退出只对本模块仍持有的GPU冷却设备归零；CP过热或电池保险丝且FUSE_CPU_KEEP=1时保留GPU曲线。已经交还系统后不反复清零，具体判定以RT_ALLOW/GPU_ACTIVE为准。

## 2e. 温控配置层与芯片降频温度（v2.0.9）

mi_thermald 只在 dynTj 目标变化或自身重启时把 dynamic_tj 下发到 17 个 trip（CPU 两个 hw trip、gpuss-0..10 与 nsphmx-0..3 的 trip2），而目标值来自各场景配置里 `device=dynamic_ttj` 的 monitor 段（段名各异）。删除这些段后 mi_thermald 不再改写 dynamic_tj，模块写入的值在场景切换、进出相机与 mi_thermald 重启后都保持。机制证据见 [lmh-mechanism.md](lmh-mechanism.md)。

- **载荷**：`scripts/dyntj_strip_candidate.py` 离线解密 `/odm/etc` 原厂配置、删段、按原编码重新加密并校验往返；`--strip-gpu` 另删专用 GPU 段（复用 `gpu_profile_candidate.py` 的 `patch()` 规则），保留 BCL 等混合段。四套载荷（base/nogpu/nochg/nogpu-nochg）分别放进 ZIP 的 `thermal*/`，`manifest.txt` 记录每个文件的原厂与输出 SHA-256。
- **放置**：`layer_sync` 先核对 `/odm/etc` 哈希与 manifest，一致才复制到 `/data/vendor/thermal/config`、恢复 SELinux 上下文并重启 mi_thermald；目录内存在不属于任一载荷的文件、或检测到其他温控模块时记 `skip:*`，不覆盖。合并清单存 `$DATA/layer.manifest`，撤下（tj-off、总开关关、模块禁用/卸载）只删除哈希属于本模块载荷的文件。期望状态变化或配置重载触发复核；正常状态按LAYER_AGE每轮加2、到300复核，约每150轮，指定失败或待重启改为阈值30、约15轮。实际墙钟间隔还包含每轮工作耗时，不保证精确300/30秒。
- **降频点核对**（v2.0.10 起）：持有期间逐个读回 cpu-hw-trip-* 的 trip_point_0_temp 与 gpuss-*/nsphmx-* 的 trip_point_2_temp；dynamic_tj 已是期望值而某个 trip 不同，持续 6 秒后由模块直写，直写失败按 6→60 秒退避。原因是固件偶发拒绝 mi_thermald 的下发（-13），见 [lmh-device-trials.md](lmh-device-trials.md)“配置层持有dynTj与-13来源”。state.txt 增加 `trip_bad`、`trip_fixes`。
- **持有与保护**：`tj_step` 每轮评估。保护传感器为 cpu-0-*/cpu-1-*/cpullc-*/gpuss-*/nsphmx-* 最高值；持续时长基于`/proc/uptime`计算，但实际检测和动作仍需等到下一次循环评估；不能据此宣称响应不受阻塞影响。CPU 固件拒绝高于 105000 的值（ret=-34），GPU/NPU trip 无此上限。
- **状态字段**：layer、layer_set、gpu_stock_off、tj_layer、tj_target、tj_state（armed/guard/fuse/off/fault）、tj_max、tj_guard、dyntj、hwtrip、gpu_trip、nolimit_bind、ch_band。
- **ROM 绑定**：载荷由 OS4.0.0.32.XPCCNXM 的 `/odm/etc` 生成并入库，运行时只比对 `/odm/etc` 哈希。2026-10-20 系统已升级到 OS4.0.4.0，`/odm/etc` 105 个文件未变，载荷仍被接受；`/odm/etc` 变化后会跳过，需要重新生成、替换 `module/v3/thermal*/` 后发新包。生成工具固定 mi_thermald ELF 的 SHA-256，OS4.0.4.0 的 ELF 已不同、工具会拒绝运行，处理规则见 `scripts/xiaomi_thermal_codec.py` 固定值处注释与 safety-audit 第 10 项。

## 2c. 重启后必须重新发现的三类编号

重启验证（2026-10-05，boot_index 352→353）实测：**三类编号每次开机都会变**，
全部写死会导致重启后静默失效。模块一律按**名称/类型**动态解析：

| 项目 | 重启前 | 重启后 | 解析方式 |
|---|---|---|---|
| 冷却设备 | `cooling_device32/33` | `cooling_device30/31` | 按 `type` = `cpu-cluster0/1` |
| 温度传感器 | `quiet_therm` = zone81 | zone82 | 按 `type` 名称 |
| **充电投票台账** | `/dev/ksm_wnuw/ngn_fsjb/` | `/dev/kziymrmw/nujxhwkc/` | **glob `/dev/*/*/business-votable/curr_max`** |

> 第三项是最隐蔽的：votable 是挂在 `/dev` 下的 debugfs，
> **两段目录名都随机化**。写死路径时 `charge_limit()` 会因 `[ -e $VOTE/force_val ]` 为假
> 而直接返回，**充电限流完全没生效却仍在写日志**——
> 表现为"日志正常、曲线却无效"，退化成纯放行。
> 模块运行时发现；votable 未就绪时每轮重试（debugfs 可能晚于守护挂载），
> 期间充电交给系统：「charge: votable 不可用，恢复原厂」只记一次，但处在限流档时每轮还会记「charge: limit failed; restoring original」。
> 2026-10-20 现场：本次开机前 50.5 小时 glob 一直无匹配，debugfs 挂载点与 scene-daemon 启动同秒出现，挂载方未确认；这期间配置层仍按 CHG_STOCK_OFF 删除原厂充电段，充电只剩 JEITA 与电池保险丝。见 safety-audit 第 10 项。

## 3. 保险丝（最高优先级）
电池 `FUSE_TEMP`（默认 480 = 48.0°C）+ CP die `TDIE_FUSE`（默认 850 = 85.0°C）。
任一触发即恢复充电原厂并换回原厂充电段；电池来源另把芯片阈值回 95°C，`FUSE_CPU_KEEP=0` 时还撤 CPU/GPU 曲线。回落后按 `REARM_TEMP`/`REARM_HOLD`（tdie 按 `TDIE_REARM`）重新启用。
保险丝检查排在曲线之前；充电曲线只在 `state=ARMED` 时施加，CPU/GPU 曲线按 `RT_ALLOW` 判断，不会互相打架。

## 3b. 充电段配置层与电池保险丝范围（v2.0.13）

2026-10-08 实测：mi_thermald 另有一层按**机身温度**压充电的规则，`wired_thermal_remove` 对它无效：

| 段 | 作用 | normal 场景阈值 |
|---|---|---|
| `MONITOR-BAT`（monitor，device=battery） | 设 cooling_device `battery` 档位 = `wired_ctrl_limit`，驱动 15 档各通路电流表 | 机身 34–45°C 对应 5–15 档 |
| `SIC-BAT`（sic，device=thermal_fcc_override） | PID 输出写 `wired_chg_curr`（电池充电电流上限），clamp 到表的 min/max | 机身 45.5/46.0/46.5°C 起上限 1000/500/300 mA |

机身 46°C 以上电池电流被压到 1A 以下，快充芯片（电荷泵）无法工作，只剩 9V 普通充电约 5–8W。电池 48.0°C 系统 JEITA 停充，<46°C 恢复，与此无关。

`CHG_STOCK_OFF=1`（默认）时配置层改用去掉这两类段的载荷集（`nochg` / `nogpu-nochg`，共删 148 段，102 个无线充电段保留）。载荷集由 `GPU_STOCK_OFF` 与 `CHG_STOCK_OFF` 共同决定：

| 状态 | 载荷集 |
|---|---|
| 两项都关 | base |
| 只开 GPU | nogpu |
| 只开充电 | nochg |
| 都开（默认） | nogpu-nochg |
| 任一保险丝触发期间 | 充电段换回（nochg 位清零）；电池保险丝且 `FUSE_CPU_KEEP=0` 时 GPU 段也换回 |

去掉后充电热量只由模块电池温度曲线、`FUSE_TEMP`/`TDIE_FUSE` 保险丝和驱动 48°C 快充门控约束，机身温度不再是充电限制条件。

`FUSE_CPU_KEEP=1`（默认）：电池保险丝走与 tdie 相同的「只交还充电」路径，`RT_ALLOW` 保持、冷却设备不清零、GPU 曲线保留；`TJ_STATE=fuse`（芯片阈值暂回 95000）不变。`FUSE_CPU_KEEP=0`：电池保险丝撤 CPU/GPU 曲线（RT_ALLOW=0、冷却设备清零、GPU 段换回原厂）并恢复充电。

### 3c. 芯片温度曲线（实验项，默认空）

`TJ_CURVE`（格式同 `RUNTIME_CURVE`，阈值为 m°C；选档仍是“到达阈值起生效、低于首档不限”，未随 v3.0.3 改为上界）按 CPU 核心传感器（cpu-0-*/cpu-1-*）最高温度算出每簇档位，与机身曲线每簇取较严；`TJ_CURVE_HYST`（默认 3000）回差语义同充电曲线。state 增加 `tj_cpu`、`tjc_th`。2026-10-08 两轮满负载对照（基线与 `100000:3628800/3859200 103000:3302400/3513600`）：性能核 107–108°C、超大核 104–105°C，固件 LMH 介入 100%，超大核实测 2.84→2.39 vs 3.14→2.41GHz，电池 43→48.5°C 均约 130 秒。固件 105°C 温度闭环已是实际上限，模块叠任何上限都无益；只有散热能提高持续性能。功能保留供轻负载试验，不建议设置。

### 3d. 刷新率温控阈值（system.prop）

MIUI 刷新率策略（system_server，miui-services.jar `com.miui.server.mirim.policy.RefreshRatePolicy`）由 libmiui_service.so 读 `board_sensor_temp` 经 JNI 通知，机身温度 > `persist.sys.smartpower.display_thermal_temp_threshold`（默认 46）即拦截所有交互触发的 120Hz 升频（日志 `[Intercept] reason=thermalWarning`），基础渲染率由内容检测决定（空闲 60、交互 90）。它不经 mi_thermald，配置层与冷却设备无效。模块 `system.prop` 设该属性为 52，KernelSU 开机 resetprop 加载，重启后生效；`uninstall.sh` 删除该属性。证据：手机 thermal_work/refresh-rate-20261008（反编译摘录）。

## 4. WebUI（KernelSU 内置，不开端口）

本节全文移至[WebUI 读写约定与页面结构](module-v2-webui.md)：四条 ctl.sh 命令（snapshot/apply/defaults/log）、生效判定、页面分层与预设规则、离线验证边界。

## 7. 文件
- `module/v3/xtcd` — 守护进程（运行曲线 + GPU 曲线 + 充电曲线 + 保险丝 + 热重载 + 退出还原），Go 源在 `module/v3/daemon/`，包划分见 module/v3/CLAUDE.md
- `module/v3/gpu_freq_table.conf` — GPU 档位标定表（`state` -> 频率 的单一来源）
- `module/v3/ctl.sh` — 调参/查询入口，转发给 `xtcd ctl`（status / list / set / rt-curve / ch-curve / fuse / restart …）
- `module/v3/webroot/` — KernelSU WebUI 面板（读写约定见 [module-v2-webui.md](module-v2-webui.md)）
- `module/v3/thermal/`、`thermal-nogpu/`、`thermal-nochg/`、`thermal-nogpu-nochg/` — 四套配置层载荷与 manifest.json（由 `dyntj_strip_candidate.py` 生成，绑定当前 ROM 的 `/odm/etc`；打包时转为 ZIP 内 `manifest.txt`）
- `data/calibration/cdev_map.txt` — 冷却设备 state↔频率 权威标定原始输出
- `data/calibration/calib_forceval.log` — `force_val` 标定原始记录
