# 模块 v2.0：运行 + 充电双曲线温控（2026-10-05）

## 当前结论速览

2026-10-07：v2.0.9/2009在v2.0.8基础上加入温控配置层、芯片降频温度与独立过热保护、GPU场景限频开关和充电回差，WebUI重做（见第2e、4节）；v2.0.10/2010增加17个降频点读回与改正。交付身份和每项验收状态统一见[safety-audit.md](safety-audit.md)，以下是当前实现合同。

| 项 | 当前行为 |
|---|---|
| CPU | 温度:性能核[/Prime]；单位kHz；Prime省略时同state跟随；显式单簇0不限制 |
| CPU回原厂 | 由独立RUNTIME_WITHDRAW控制；旧单值零档兼容仍待完善，当前解析器会跳过该项 |
| GPU | 温度:频率Hz；0映射state0；GPU_WITHDRAW用于回原厂；默认关闭 |
| 充电 | 原厂模式force=0/WTR=0；放行force=0/WTR=1；限流force=1、value读回匹配/WTR=0 |
| 失败/关闭 | 充电关闭、总开关关闭、缺温度、台账/写入失败恢复原厂；恢复失败显示error |
| 重载 | 约2秒检测秒级mtime；GPU删键后重置默认；并发/同秒变更仍有局限 |
| 空值（issue #1候选） | 值留空与缺键同义，均用load_conf内置默认；WebUI按同一默认表显示生效值 |
| CPU上限写入（issue #1候选） | 两簇cur_state写入并读回一致后才写cpu_nolimit_temp；否则撤豁免、rt_desc=error、下一轮重试 |
| 芯片温度失读（issue #1候选） | 芯片传感器无有效读数时不计冷却：保护中保持保护，否则tj_state=fault并回95000 |
| 撤下后恢复确认（issue #1 N8/N9、M1/M2） | dynamic_tj读回95000与mi_thermald重启确认未完成时报layer=error:restore，30秒重试；阈值每次重试都回写，服务重启连续失败按机会退避（约30/60/120/240/300秒封顶）；部分撤下（error:revert）时已删文件立即重启服务，未确认的并入待恢复 |
| 待恢复落盘与重载（issue #1 第五轮 L1–L3） | 待恢复写入$DATA/layer.pending（dtj=、td=），确认后删除；新守护启动读回并按layer=error:restore补做，卸载也补做。接管/切换载荷后服务重启未确认同样记为待重启（state layer_reload=1，WebUI“待生效”），30秒复核按同一退避重试。已在待重启时新删文件不清零退避；本轮新放、目标原本不存在的文件被撤下不算需要重启 |
| 共享节点所有权（issue #1 第五轮 M-2/M-3） | 电池保险丝、退出清理、模块目录消失只在RT_ACTIVE=1时清零CPU冷却设备、GPU_ACTIVE=1时清零GPU冷却设备，交还未确认时只撤cpu_nolimit_temp；新守护以RT_REL=1起步，首轮只撤可能残留的豁免。ctl restart强杀后另撤force_active/WTR/豁免并按state.txt的layer回写95000 |
| 退出途中的待恢复（issue #1 第六轮 R6-3/R6-4） | 动服务已加载的温控文件前先把“需重启服务”写入layer.pending，只撤本轮新放的文件不算；cleanup退出时也保存待恢复。ctl restart强杀后不删守护锁，复查到已有别的守护时不恢复、不另起实例 |
| 启动失败（issue #1 第五轮 L4） | 等不到WTR节点退出前先撤豁免并撤下配置层（layer_sync 0），再删锁退出 |
| 临时文件清理（issue #1 M4） | 本模块.xtc.*.tmp在接管、所有撤下/跳过路径与卸载时清理，他人隐藏文件不动 |
| 载荷复制（issue #1 N7） | 先写同目录隐藏临时名，核对哈希后改名；中途失败不留半文件 |
| 配置值空白（issue #1 R2） | 键与值去掉首尾空格/制表符/CR，只剩空白等同缺键 |
| 交还原厂确认（issue #1 R4/N1） | cpu_nolimit_temp读回0才记为已交还；否则rt_desc=release_error并每轮只重试该节点，冷却设备只在首次交还时归零 |
| 所有权记录（issue #1 R3） | 恢复清单确认写入后才放文件；写不进报layer=skip:record_failed，30秒重试 |
| 配置层撤下（issue #1候选） | 撤下前先回95000；删不净报layer=error:revert并30秒重试；所有权=模块清单∪数据目录记录（保留仍在场的旧载荷条目） |
| 电池保险丝 | 撤CPU/GPU并恢复充电；TRIPPED期间可从tdie来源升级为batt |
| CP die保险丝 | 恢复充电；CPU/GPU继续按体感曲线工作 |
| re-arm | tdie看CP阈值；batt看电池及可读CP阈值；同时要求低于对应上限（FUSE_TEMP/TDIE_FUSE），满足持续时间后恢复；WebUI要求上限高于恢复温度 |
| boost | 独立开关；启用时校核为1，关闭时为0；退出尝试恢复1 |
| 配置层 | TJ_LAYER=1：/odm/etc哈希一致才放置删DYNAMIC-TTJ段的载荷并重启mi_thermald；他人文件或其他温控模块在场则skip；撤下只删本模块哈希的文件 |
| 芯片降频温度 | 持有dynamic_tj=TJ_TARGET（80000..105000）；TJ_GUARD持续TJ_GUARD_HOLD秒退回95000，低于TJ_GUARD_REARM持续TJ_GUARD_COOL秒恢复；电池跳闸及退出回95000 |
| GPU场景限频 | GPU_STOCK_OFF=1用去专用GPU段载荷；电池跳闸期间换回保留GPU段载荷 |
| 充电回差 | CHARGE_HYST（0.1°C，默认10，上限50）：升温立即进档，降温低于档阈值减回差才放松 |

完整默认曲线以run.sh/load_conf为实现源；示例：

```text
RUNTIME_CURVE=420:3187200/4262400 460:2745600/3859200 500:2227200/3129600 540:1900800/2880000
RUNTIME_WITHDRAW=570
GPU_ENABLE=0
CHARGE_CURVE=400:8000 450:5000 480:0
FUSE_TEMP=480
TDIE_FUSE=850
```

运行值是请求上限，最终结果还受其他QoS/固件客户影响。内置标定表为freq_table.conf（CPU kHz）与gpu_freq_table.conf（GPU Hz）。thermal_zone温度为m°C，电池及CP温度为0.1°C。

WebUI桥接契约为`window.ksu.exec(command, optionsJsonString, callbackName)`，回调`(errno, stdout, stderr)`；调用时取桥接对象。界面验证和故障边界见验收台账。安装、升级和回滚执行[发布流程](release-flow.md)。

## 设计、标定与开发期记录

以下保留早期设计、实测和迁移过程。当前默认值、部署状态及故障语义以本页速览和验收台账为准。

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
`RUNTIME_CURVE` = `温度(0.1°C):性能核上限[/Prime核上限]`，空格分隔，**升序**；取温度满足的**最后一个**档位。

- 两个簇**独立可选**：性能核 = `cpu-cluster0`（28 档），Prime 核 = `cpu-cluster1`（29 档）。
- Prime 核值**省略**时按与性能核**相同的 state 索引**跟随（例如 3187200 ↔ 4262400）；
  写成显式值则完全独立。实测两簇互不影响（只压其一，另一簇的 `scaling_max_freq` 不变）。
- 单簇值 `0` = 该簇不限制（保留 `cpu_nolimit_temp` 豁免，不设 cap）。
- `RUNTIME_WITHDRAW` = 体感达到该温度后交还原厂（`cpu_nolimit_temp=0` + 两簇 cdev 归零）；`0` = 不交还。
  单独成项的原因：`cpu_nolimit_temp` 是**全局**节点，交还必然同时影响两簇，无法只作用于一个簇。

向后兼容：旧格式（单值）仍可解析；旧末档 `570:0` 会被识别为「交还原厂」并按 `RUNTIME_WITHDRAW` 处理，
**不会**被当成"不限制"（否则过热时反而全速，语义相反）。

出厂默认：

```
RUNTIME_CURVE=420:3187200 460:2745600 500:2227200 540:1900800 570:0
```

| 体感温度 | 结果 |
|---|---|
| < 42.0°C | 满频（不设 cap） |
| 42.0–46.0°C | 3187200 |
| 46.0–50.0°C | 2745600（≈原厂） |
| 50.0–54.0°C | 2227200 |
| 54.0–57.0°C | 1900800 |
| ≥ 57.0°C | 撤回原厂 |

### 冷却设备标定表（必读，不能公式推）
标定表存放于 `module/v2/freq_table.conf`，是该表的**唯一来源**：
`run.sh` 启动时读取它做「目标频率 → state」映射，`ctl.sh freqs` 把它输出给 WebUI 生成下拉选项。
因此新增/修正档位只需改这一个文件，守护与界面自动同步。

（历史上该表硬编码在 `run.sh` 内，WebUI 无法复用，只能让用户手输频率——
这既容易写成 `3187`（回写 3187000Hz 而非真实的 3187200Hz，导致多降一档），
用户也无从知道有哪些合法档位。）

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
> 而 `battery/temp` 是 0.1°C（`338` → 33.8°C）。**两套单位混用是 v2.0 开发中唯一被实测抓到的真 bug**：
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
- 曲线语义：`温度(0.1°C):电流上限(mA)`，升序，取最后一个命中档。
  末档 `0` = 回原厂（`force_active=0` + `wired_thermal_remove=0`）。
- **自动钳位**：写入前读 `adapter` 投票（`CHARGE_CLAMP=1`）：en=1 时取 min，避免超出适配器规格；en=1 且 v=0 时不强制、交给系统（档位记录保留，按回差恢复）；en=0 或找不到时不钳位。
- **与原厂温控投票的关系（用户决定，2026-10-08，issue #1 C1）**：限流期间 jeita / thermal 等投票不参与，曲线值高于它们时以曲线为准（例如电池 44–45°C 时 JEITA 实测约 8.1A，曲线可给更高电流）。这是有意保留的设计，电池过热保护（FUSE_TEMP）和固件 48°C 快充门控仍在。
- 未过热（低于首档阈值）= `wired_thermal_remove=1` + `force_active=0`（放行，即 v1.0 行为）。

出厂默认：

```
CHARGE_CURVE=400:8000 450:5000 480:0
```

| 电池温度 | 结果 |
|---|---|
| < 40.0°C | 放行（撤销全部热控投票） |
| 40.0–45.0°C | 钳位后限 8000mA |
| 45.0–48.0°C | 钳位后限 5000mA |
| ≥ 48.0°C | 回原厂保护 |

### 停充档不用 `force_val=0`
标定实测（11:27–11:28，实时充电）：写 `force_val=0` 后 `effective=DEBUG_FORCE_CLIENT v=0`，
但设备**仍在充电**（`status=Charging`，-1.07A）。
该次 SOC=98–99%，处于恒压段，实际电流（1.0–1.5A）远低于所有测试值，
**无法区分"0 = 停充"还是"0 = 无限制"**。因此 v2.0 的"停充"一律用**回退原厂**实现（语义确定）。

> 待办：放电到 <85% 后重跑 `data/calibration/calib_forceval.sh`，钉死 force_val 的单位与实际约束力。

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
- 内核节点**重启归默认**，需要守护重写。守护在启动与每次循环（2 秒）检查，
  被外部改动会自动写回（实测：手工改回 1 后 5 秒内被改回 0）。
- 退出（`kill`/`trap`）、配置改为启用、模块目录消失、`ENABLE=0` 时**均还原为 1**，不留残留。
- **`BOOST_ENABLE=1` 时也主动校核**（2026-10-05 新增）：早先语义是"信任系统默认、不碰该节点"，
  但实测有性能工具只在 powersave 档写 `boost=0`、**没有任何档位恢复它**，
  于是"系统默认"被改成 0 后模块不会纠正 → Prime 最高两档静默不可达。
  现在读到非 1 即写回 1，并按值去重记日志（`boost: corrected 0 -> 1 (外部改动且无人还原)`）。
  读到空值时不动作，避免读失败导致误写。

## 2d. GPU 上限曲线（独立项，默认关闭）

`GPU_ENABLE`（默认 `0`）控制 GPU 冷却设备的上限。**默认关闭**：GPU 侧的收益面比 CPU 窄
（日常负载只用 160-382MHz，见 `gpu-thermal.md`），只有游戏/图形密集应用会撞到上限，
所以定位是"可选增强"而非默认行为。

- 曲线：`GPU_CURVE=温度(0.1°C):频率(Hz)`，语义与运行侧一致（取满足的最后一个档位）。
- 施加对象：冷却设备 `type=gpu`（内核 `qti_devfreq_cdev`），缺失时退化到 `type=kgsl`（专有，语义等价）。
- `GPU_WITHDRAW`：体感达到该温度后交还原厂（默认 `0` = 不交还）；保险丝触发时**同步交还**。
- 频率档位来源 `gpu_freq_table.conf` 的 `G0=`（18 档降序，**state 就是下标**，
  与 CPU 侧不同：没有 boost 档、没有隐藏档）。`ctl.sh gpfreqs` 输出给 WebUI 做下拉。
- **必须每轮重写**：原厂 `MONITOR-GPU` 每 1 秒按体感与场景改写同一个 cdev，
  而场景切换会立即改写（`cgod` 等档位与温度无关），所以只写一次必被覆盖。
- 退出与保险丝都会写回 0，不留残留。

## 2e. 温控配置层与芯片降频温度（v2.0.9）

mi_thermald 只在 dynTj 目标变化或自身重启时把 dynamic_tj 下发到 17 个 trip（CPU 两个 hw trip、gpuss-0..10 与 nsphmx-0..3 的 trip2），而目标值来自各场景配置里 `device=dynamic_ttj` 的 monitor 段（段名各异）。删除这些段后 mi_thermald 不再改写 dynamic_tj，模块写入的值在场景切换、进出相机与 mi_thermald 重启后都保持。机制证据见 [lmh-mechanism.md](lmh-mechanism.md)。

- **载荷**：`scripts/dyntj_strip_candidate.py` 离线解密 `/odm/etc` 原厂配置、删段、按原编码重新加密并校验往返；`--strip-gpu` 另删专用 GPU 段（复用 `gpu_profile_candidate.py` 的 `patch()` 规则），保留 BCL 等混合段。两套载荷分别放进 ZIP 的 `thermal/` 与 `thermal-nogpu/`，`manifest.txt` 记录每个文件的原厂与输出 SHA-256。
- **放置**：`layer_sync` 先核对 `/odm/etc` 哈希与 manifest，一致才复制到 `/data/vendor/thermal/config`、恢复 SELinux 上下文并重启 mi_thermald；目录内存在不属于任一载荷的文件、或检测到其他温控模块时记 `skip:*`，不覆盖。合并清单存 `$DATA/layer.manifest`，撤下（tj-off、总开关关、模块禁用/卸载）只删除哈希属于本模块载荷的文件。期望状态变化、配置重载或每 300 秒复核一次。
- **降频点核对**（v2.0.9 之后的候选）：持有期间逐个读回 cpu-hw-trip-* 的 trip_point_0_temp 与 gpuss-*/nsphmx-* 的 trip_point_2_temp；dynamic_tj 已是期望值而某个 trip 不同，持续 6 秒后由模块直写，直写失败按 6→60 秒退避。原因是固件偶发拒绝 mi_thermald 的下发（-13），见 [lmh-mechanism.md](lmh-mechanism.md)“配置层持有dynTj与-13来源”。state.txt 增加 `trip_bad`、`trip_fixes`。
- **持有与保护**：`tj_step` 每轮评估。保护传感器为 cpu-0-*/cpu-1-*/cpullc-*/gpuss-*/nsphmx-* 最高值；计时基于 `/proc/uptime`，不受循环周期影响。CPU 固件拒绝高于 105000 的值（ret=-34），GPU/NPU trip 无此上限。
- **状态键**：layer、layer_set、gpu_stock_off、tj_layer、tj_target、tj_state（armed/guard/fuse/off）、tj_max、tj_guard、dyntj、hwtrip、gpu_trip、nolimit_bind、ch_band。
- **ROM 绑定**：载荷来自本机当前 ROM（OS4.0.0.32.XPCCNXM）并入库；ROM 升级后哈希不符即跳过，需要重新生成、替换 `module/v2/thermal*/` 后发新包。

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
> 现已改为运行时发现，且在 votable 未就绪时每轮重试（debugfs 可能晚于守护挂载），
> 并会明确记录一条「votable 不可用，限流无法施加」而不是静默失败。

## 3. 保险丝（最高优先级，沿用 v1.0）
电池 `FUSE_TEMP`（默认 480 = 48.0°C）+ CP die `TDIE_FUSE`（默认 850 = 85.0°C）。
任一触发即**同时**撤销运行曲线 + 恢复充电原厂；温度回落后按 `REARM_TEMP`/`REARM_HOLD` 自动重新武装。
保险丝检查排在曲线之前，且曲线动作被 `state=ARMED` 门控，不会互相打架。

## 3b. 充电段配置层与电池保险丝范围（v2.0.13）

2026-10-08 实测：mi_thermald 另有一层按**机身温度**压充电的规则，模块此前没有触及，`wired_thermal_remove` 对它无效：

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

`FUSE_CPU_KEEP=1`（默认）：电池保险丝走与 tdie 相同的「只交还充电」路径，`RT_ALLOW` 保持、冷却设备不清零、GPU 曲线保留；`TJ_STATE=fuse`（芯片阈值暂回 95000）不变。`FUSE_CPU_KEEP=0` 为 v2.0.12 的整机退让。

### 3c. 芯片温度曲线（实验项，默认空）

`TJ_CURVE`（格式同 `RUNTIME_CURVE`，阈值为 m°C）按 CPU 核心传感器（cpu-0-*/cpu-1-*）最高温度算出每簇档位，与机身曲线每簇取较严；`TJ_CURVE_HYST`（默认 3000）回差语义同充电曲线。state 增加 `tj_cpu`、`tjc_th`。2026-10-08 两轮满负载对照（基线与 `100000:3628800/3859200 103000:3302400/3513600`）：性能核 107–108°C、超大核 104–105°C，固件 LMH 介入 100%，超大核实测 2.84→2.39 vs 3.14→2.41GHz，电池 43→48.5°C 均约 130 秒。固件 105°C 温度闭环已是实际上限，模块叠任何上限都无益；只有散热能提高持续性能。功能保留供轻负载试验，不建议设置。

### 3d. 刷新率温控阈值（system.prop）

MIUI 刷新率策略（system_server，miui-services.jar `com.miui.server.mirim.policy.RefreshRatePolicy`）由 libmiui_service.so 读 `board_sensor_temp` 经 JNI 通知，机身温度 > `persist.sys.smartpower.display_thermal_temp_threshold`（默认 46）即拦截所有交互触发的 120Hz 升频（日志 `[Intercept] reason=thermalWarning`），基础渲染率由内容检测决定（空闲 60、交互 90）。它不经 mi_thermald，配置层与冷却设备无效。模块 `system.prop` 设该属性为 52，KernelSU 开机 resetprop 加载，重启后生效；`uninstall.sh` 删除该属性。证据：手机 thermal_work/refresh-rate-20261008（反编译摘录）。

## 4. WebUI（KernelSU 内置，不开端口）
`webroot/index.html` 通过 `window.ksu.exec()` 调用 `ctl.sh`，**不监听任何端口**，天然仅本机可用。
v2.0.9 起为四页：总览、芯片、性能、充电。页面跟随 `prefers-color-scheme`，用 `--window-inset-*` 预留安全区；曲线编辑先存草稿，底部保存条统一提交。

v2.0.13 起页面与 `ctl.sh` 之间只有四条命令，构成读写合同：

| 命令 | 作用 | 说明 |
|---|---|---|
| `snapshot` | 一次返回全部：`meta.*`（存活、PID、版本、当前时间、配置文件哈希）、`st.*`（state.txt 全部键）、`cf.*`（27 个配置键的生效值，规则同 `get`）、`fq.*`（四张频率表） | 状态、配置与两个哈希来自同一时刻，页面不再需要并发计数器 |
| `apply 'KEY=VALUE' ...` | 多键原子写入：全部校验通过后一次改写文件、读回确认；任一项非法整批不写，并打印 `ctl.sh` 的拒绝原因 | 校验规则（`conf_check`）与各单项命令一致；键必须在 `CONF_KEYS` 内 |
| `defaults` | 打印内置默认（`conf_default`，与 `run.sh load_conf` 逐键一致，`test_safety.py` 与 `test_webui_units.js` 各核对一次） | 页面启动时读取，不再在页面里维护默认表 |
| `log N` | 日志尾部 | 不变 |

守护把已加载配置的哈希写进 `state.txt`（`conf_sha`）。页面比较 `meta.conf_sha` 与 `st.conf_sha`：相同为「已生效」，不同为「已保存，等待守护读取」；旧守护没有该键时不提示。保存结果只有三种文案：`已生效`、`已保存，等待守护读取`、`保存失败：<ctl.sh 原话>`。

`state.txt` 同时增加充电测量：`usb_uv`、`usb_ua`、`bat_ua`、`cp_vbus`、`cp_ibus`、`wtr`、`wctrl`（系统充电温控档位）。充电卡片按「模块 / 系统 / 测量」三行并排显示，不由页面推断因果；快充芯片未工作时只写「原因页面现有信息不能判断」。

页面结构分四层：桥接（`run`、`apply`，同一时刻只有一个 `apply`）、状态（最近快照 `S`、曲线草稿 `D`）、推导（`// ==== pure:begin ====` 到 `// ==== pure:end ====`，纯函数，输入快照输出视图模型，`test_webui_units.js` 只执行这一段）、渲染（`render()` 填 DOM，不做判断）。文案分四类不混用：模块动作（"模块已…"）、系统动作（"系统…"）、测量值、未知；全页只用五个动作词：放行、封顶、交给系统、接管、保护，不再使用「限流」（它既指模块封顶也指系统限流）。

- 版本号**不在页面里写死**：来自 `snapshot` 的 `meta.version`（读 `module.prop`）。
  `scripts/check.sh` 第 9 项会机械拦住"页面里出现 `vX.Y.Z` 字面量"的回退。
- 配置改动由守护**每 2 秒检测 mtime 自动热重载**，无需重启。

注意：WebUI 依赖 KernelSU 注入的 `window.ksu`，**无法在普通浏览器端到端验证**；
离线只能验 JS 语法与推导层（`scripts/test_webui_units.js`）；`scripts/webui_mock_test.py` 生成带模拟桥接、可切换场景的页面（含 `applyfail`、`lag`、`stale`、`dead` 等故障场景），用于离屏浏览器查看与操作。
**凡动 WebUI 的改动，必须由用户在真实模块页面验收通过才允许发版。**

## 5. 开发期验证记录
| 项目 | 结果 |
|---|---|
| 干跑（隔离 DATA 目录） | discover 7 传感器 + 2 cdev 全命中，missing=0 |
| 曲线降档路径 | `100:2745600 200:1900800` → 写入 state=14，`p0_max` 随之下降 通过 |
| 配置热重载 | 改 config 后 2 秒内切换曲线并生效 通过 |
| trap 退出 | kill 后 `cpu_nolimit_temp` 归 0、cdev 归零、进程真正退出 通过 |
| 上线实测 | `body=355`(35.5°C) → nolimit 档：**p0_max 3628800 / p6_max 4608000**（原厂 2745600 / 2438400）通过 |
| v1.0 兼容 | 保险丝参数从旧 config 迁移保留 通过 |
| 隔离测试（15 项） | 曲线 / GPU 曲线 / 保险丝 / boost（含外部改动校核）/ 单实例锁 / 陈旧锁 全通过 |
| GPU 曲线线上实测 | `GPU_CURVE=300:578000000` -> cdev=8、`max_gpuclk=578000000` 稳定持有；外部改回 0 后 6 秒内被重写；关闭后 cdev=0 还原 |
| boost 校核线上实测 | 手工写 `boost=0` 后 **1 秒内**被写回 1，日志 `boost: corrected 0 -> 1` |

## 5b. 开发期修复记录

以下改动已在设备上验证，**尚未发版**（线上 `module.prop` 仍标 `v2.0.7`）。

| 项 | 内容 | 验证 |
|---|---|---|
| **曲线格式校验漏改（严重）** | `ctl.sh` 的 `rt-curve` 校验只允许 `数字/冒号/空格`，把双簇分隔符 `/` 判为非法 → **WebUI「保存运行曲线」对任何带 `/` 的曲线都返回退出码 1**。该缺陷自 v2.0.6 引入双簇格式起就存在，**活了 v2.0.6、v2.0.7 两个版本** | 设备实测：双簇可存（退出码 0）、单簇兼容、垃圾与注入仍被拒；新增测试第 10 节 |
| boost 外部改动校核 | `BOOST_ENABLE=1` 时主动校核 `boost` 节点，被外部改成 0 时写回 1（旧语义"信任系统默认"在该默认被改后不纠正） | 测试 5b + 线上实测 1 秒内纠正 |
| WebUI 版本运行时取 | 页头不再写死版本，改由 `ctl.sh version` 读 `module.prop`；`check.sh` 第 9 项机械拦回退 | 负例测试（塞回字面量即失败） |
| GPU 上限曲线 | `GPU_ENABLE`（默认 0）/`GPU_CURVE`/`GPU_WITHDRAW` + `gpu_freq_table.conf` + WebUI 卡片 | 测试第 9 节 + 线上实测 |

**教训（值得记住）**：

1. 第 1 项是"参数校验与格式演进"漏改造成的 —— **离线测试完全没覆盖 `ctl.sh` 的参数校验分支**，
   所以两个版本都没发现。凡改数据格式（如新增分隔符），必须同步检查**所有校验点**，
   并给校验本身补测试。
2. **测试脚本可以直接改到用户真实配置**：`ctl.sh` 的 `DATA` 默认指向真实数据目录，
   与 `run.sh` 不同（后者靠 `XTC_DATA` 隔离）。测试里直接 `sh "$CTL" ...` 时若漏传
   `XTC_DATA`，`set_kv` 就会写进真实 `config.conf`。
   实测因此冲掉了用户的三条曲线（运行/充电/GPU），已逐条恢复。
   修复：测试内统一用 `ctl(){ XTC_DATA="$T/data" sh "$CTL" "$@"; }`，
   并加一条兜底自检断言"写入确实落在隔离配置上"。
   **规律：凡在测试里调用模块脚本，都要显式传隔离数据目录。**
3. **共享节点不能断言具体值**：GPU 冷却设备由原厂 `mi_thermald` 持续按体感改写，
   模块退出后它会在数秒内接管（实测 4 秒内被写成 4）。
   断言"退出时 cdev == 0"必然偶发失败 —— 那是**测量问题，不是缺陷**。
   正确断言是"模块不再把它写回我们设的值"（连续采样均不回到目标 state）。

## 6. 开发期问题记录（当前开放项见验收台账）
1. **`force_val` 单位与停充语义未钉死**（高 SOC 无法区分），需低 SOC 复测。
2. 标定过程中曾观察到 `cpu_nolimit_temp=51000` 时 p0 上限仅 3033600（还原瞬间 3513600）——
   这两个值正是 PERFLOCKSD 写过的值。稳定运行后为 3628800，故判定为**过渡态**；但 PERFLOCKSD 仍是
   一个可能与本模块竞争 min 的未解参与者（只会让结果更保守，不影响安全性）。
3. GPU 已纳入为**可选曲线**（`GPU_ENABLE`，默认关闭），见 `docs/gpu-thermal.md` 与 2d 节。
   **阶段 2 侦察结论**：
   结论：上限就是冷却设备档位（`type=gpu` / `type=kgsl` 取较严者），写 `cur_state` 即可放宽且不会被回写；
   **此处原判断「官方 nolimits 同样不放 GPU」已证伪** —— nolimits 的 `trig 51000` 永不触发，
   实测 `cur_state` 停在 0（=1200MHz 满频）。真正压住 GPU 的是场景层（cgame 461MHz 等）与温度层（35°C 起 826MHz）。
4. 频繁跨档时的抖动未做迟滞（原厂 SS 表有 trig/clr 双阈值），当前每 2 秒采样一次，
   温度在阈值附近时可能来回切换。观察中，必要时加回差。

## 7. 文件
- `module/v2/run.sh` — 守护进程（运行曲线 + GPU 曲线 + 充电曲线 + 保险丝 + 热重载 + trap 还原）
- `module/v2/gpu_freq_table.conf` — GPU 档位标定表（`state` -> 频率 的单一来源）
- `module/v2/ctl.sh` — 调参/查询（status / list / set / rt-curve / ch-curve / fuse / restart …）
- `module/v2/webroot/index.html` — KernelSU WebUI 面板
- `module/v2/thermal/`、`module/v2/thermal-nogpu/` — 配置层载荷与 manifest.json（由 `dyntj_strip_candidate.py` 生成，绑定当前 ROM 的 `/odm/etc`；打包时转为 ZIP 内 `manifest.txt`）
- `data/calibration/cdev_map.txt` — 冷却设备 state↔频率 权威标定原始输出
- `data/calibration/calib_forceval.log` — `force_val` 标定原始记录

## 8. 早期安装与升级过程（现行操作见发布流程）

### 安装包
从 [GitHub Releases](../../releases/latest) 取（**构建产物不入库**）：
`gh release download <tag>`，或用 `uv run --locked --script scripts/build_module_zip.py` 本地重新生成
（自动读取 `module.prop` 的版本号命名，输出到已 gitignore 的 `module/release/`）。

zip 根目录结构（KernelSU / Magisk 通用模块格式，无需 META-INF，共 11 个文件）：

```
module.prop  service.sh  action.sh  uninstall.sh  customize.sh
run.sh  ctl.sh  clean.sh  config.default.conf  freq_table.conf
webroot/index.html
```

### 刷入方式
KernelSU 管理器 → 模块 → **从存储安装** → 选择该 zip → 重启生效。
首次开机后由 `service.sh`（late_start service）拉起守护。

`customize.sh` 在安装阶段执行：创建 `/data/adb/xiaomi_charge_thermal`；
**若已有 config.conf 则保留不动**，仅在缺失时写入 `config.default.conf`。因此重复刷入不会丢配置。

### 2026-10-05早期原地升级快照
本机是**原地升级**而来，不是通过刷 zip：v1.0 已装在
`/data/adb/modules/xiaomi17_charge_thermal`，2026-10-05 11:35 直接替换文件并热切换守护。
KernelSU 已正确识别（`ksud module list` 中 `id=xiaomi17_charge_thermal` / `versionCode=2000`）。
v1.0 完整备份在 `/data/local/tmp/thermal_work/v2/backup_v1`。

### 回滚
```sh
# 方式一：恢复 v1.0（停守护后覆盖回备份）
sh /data/adb/modules/xiaomi17_charge_thermal/ctl.sh restart   # 或先 kill engine.pid
cp -a /data/local/tmp/thermal_work/v2/backup_v1/. /data/adb/modules/xiaomi17_charge_thermal/

# 方式二：在 KernelSU 管理器里卸载模块（uninstall.sh 会自动撤销曲线并恢复原厂保护）

# 方式三：临时关掉，不卸载
sh /data/adb/modules/xiaomi17_charge_thermal/ctl.sh enable 0
```
任意情况下，`cpu_nolimit_temp` 与 `wired_thermal_remove` 都会在重启后归零回到原厂行为。
