# Scene 性能调节页与模块的分工边界

> 目的：查清 Scene 的 **CPU/GPU 性能调节页**是什么、写哪些节点、在本机是否真的有效，
> 并据此划出与模块（温控）的分工。
> 取证：本机实测（Debian 共享挂载 + MT 管理器 MCP + shell）+ APK 布局/资源/dex 字符串。

## 当前结论速览

2026-10-05已有关闭Scene动态档位并重启的历史证据（data/scene-probe/）；其后候选已具备boost启用校核和GPU曲线。本文侧重当时版本的节点与配置取证，不能据旧频率撞值认定新的限制来源。CPU最终策略与固件上报的判读见[control-map.md](control-map.md)及[lmh-mechanism.md](lmh-mechanism.md)。

2026-10-07：Scene 9.3.8的“卓越性能”开关会把`dynamic_tj`写成1105105，关闭后留下1095095；CPU trip下发失败，15个GPU/NPU trip被推高，日常降频失效。HP/EP的`powercfg.sh`会bind覆盖`temp_state`、`cpu_nolimit_temp`(49500)、`market_download_limit`与msm_performance上下限，并停止Joyose。与定制温控danger共存的实测见文末一节。


- 那个独立一级页面是 **`activity_cpu_control`**（菜单名 `menu_core_control` = "Cpu Control"）。
  页面分区：`Cpuset` / 每簇 CPU 频率 / **`GPU`（Min Freq、Max Freq）** / `Core Online` /
  底部 `CPUCTL`·`STUNE`·`SCHED` 入口；顶部一个"重启后保持"开关。
- **CPU 侧**：页面与 `profile.json` 的 4 档 scheme 写的是
  **`scaling_min_freq` / `scaling_max_freq`**，外加 `target_loads`、`hispeed_freq`、
  `core_ctl`、`cpuset`、`sched_boost`。
- **GPU 侧：这个页面在本机是空旋钮。** 全份 `profile.json` 只有一个 GPU 别名
  `gpu_max_khz`，dex 里 GPU 节点候选只有三个，**本机三个都不存在**（详见下）。
  Scene 也从不碰冷却设备（`type=gpu` / `type=kgsl`）——**GPU 想交给它也无处可交**。
- **CPU 侧会与模块互相覆盖**：模块经冷却设备把上限施加到 `scaling_max_freq`，
  Scene 直接写 `scaling_max_freq`。两者是同一个终值的两个作者，必须选一个。
  Scene 自己在页面上也提示了这件事（`perf_warn` / `perf_helpinfo`）。

## 页面结构（`res/layout/activity_cpu_control.xml`，逐节点核对）

| 区块 | 内容 | 依据 |
|---|---|---|
| 页头 | `help`（"Help"）+ `perf_helpinfo` 说明 | `@7F1202BA`、`@7F120531` |
| 开关 | `perf_auto_start` = "Keep the modification after restart"，及自启说明 | `@7F12051B/@7F12051C` |
| Cpuset | Background / System Background / Foreground / Top App 四行 | `@7F120525`–`@7F120528` |
| （动态） | 每簇 CPU 频率控制 | `fragment_cpu_cluster`、`list_item_cpu_freq` |
| **GPU** | **Min Freq**（`perf_min_freq`）、**Max Freq**（`perf_max_freq`）、Governor（`visibility=gone`） | `@7F120534`、`@7F120532`、`@7F12052E` |
| Core Online | 每核开关网格 | `GridLayout @7F0A01C4` |
| 底部入口 | CPUCTL / STUNE / SCHED | `@7F0A01C5/@7F0A01D7/@7F0A01D2` |

页面上两句自白很关键：

- `perf_helpinfo`：**"…in addition to temperature control that will limit you from cranking up
  the CPU frequency."**（有些机器有动态参数会快速覆盖你的设定，**另外温控会限制你把 CPU 频率拉高**）
- `perf_warn`：**"You manually modify the CPU, GPU frequency will be overwritten at any time."**
  （手动改的 CPU/GPU 频率会被"自动挡"随时覆盖）

即：**Scene 明确承认温控与它的频率设定是两回事**，这正是模块要占的那一层。

## GPU：为什么这个页面在本机无效

**节点来源**：`profile.json` 的 `alias` 只定义了一个 GPU 别名

```
"gpu_max_khz": "/sys/class/kgsl/kgsl-3d0/devfreq/max_freq"
```

dex 里（类 `a/tl0`、`a/ol0`）GPU 相关候选路径共三组：

```
/sys/class/kgsl/kgsl-3d0/devfreq        （高通 KGSL）
/sys/class/devfreq/gpufreq              （通用）
/sys/class/devfreq/mtk-dvfsrc-devfreq/cur_freq   （联发科）
```

**本机实测（逐条）**：

| 路径 | 结果 |
|---|---|
| `/sys/class/kgsl/kgsl-3d0/devfreq` | **不存在**（该目录整个没有） |
| `/sys/class/devfreq/gpufreq` | **不存在** |
| `/sys/class/devfreq/3d00000.qcom,kgsl-3d0/` | 存在，但只有 `device/power/subsystem/uevent`，**没有 `min_freq`/`max_freq`/`cur_freq`** |

结论：**本机没有 KGSL 的 devfreq 接口**（kgsl-3d0 下不注册 devfreq 节点），
所以 Scene 的 GPU Min/Max Freq **读不到也写不进**，是空旋钮。
而且 `gpu_max_khz` 这个别名**在 `presets`/`schemes` 里一次都没被引用** ——
即便换台有 devfreq 接口的机器，Scene 的"自动挡"也不会碰 GPU。

**对比模块**：模块控制 GPU 走的是**冷却设备**（`type=gpu` / `type=kgsl`，
`state -> freq_table[state] -> DEV_PM_QOS_MAX_FREQUENCY`，见 `gpu-thermal.md`）。
Scene 完全不碰这条路径。→ **GPU 归模块，不存在与 Scene 争抢的问题。**

## CPU：重叠点与必须选边的地方

### 谁写哪个节点

| 写入方 | 手段 | 最终落点 |
|---|---|---|
| 原厂 mi_thermald | SS 表 → `cpu_limits` → freq_qos MAX | `scaling_max_freq` |
| **模块** | `cpu_nolimit_temp` 豁免原厂表 + 自持冷却设备 `cur_state` | `scaling_max_freq` |
| **Scene** | 页面/档位直接写 `scaling_max_freq`、`scaling_min_freq`（别名 `cpu_max_6`/`cpu_min_6` → `policy6/scaling_*_freq`） | 同一个节点 |

**内核节点只有一个值、后写者赢** → 模块与 Scene 的"自动挡"是**互斥的**。
这不是"配置冲突"，是同一终值的两个作者。

### Scene 侧的几个档位（`profile.json` 的 `schemes`，app 场景）

| 档 | `@cpu_freqs_max`（p0 / p6） | 备注 |
|---|---|---|
| powersave | 2112000 / 2112000 | 并把 `/sys/devices/system/cpu/cpufreq/boost` 写 0 |
| balance | 2496000 / 2880000 | |
| performance | 2496000 / 3129600 | |
| fast | 2899200 / 3648000 | |

游戏场景另有一套（`_Games.json`）：powersave 1996800/2438400、balance 2496000/2880000、
performance 2496000/3648000、fast **2745600/4089600**。

注意这些"上限"是**应用/档位驱动、与温度无关**的静态值 ——
与模块"按体感动态给上限"是两种哲学。**两者同时开，就是互相覆盖。**

### 本机已有部分空转（scene 的 profile 是跨机型通用模板）

`profile.json` 里引用但**本机不存在**的节点（写不进、静默无效）：

```
/sys/module/perfmgr/parameters/perfmgr_enable      （perfmgr_enable / common_app / limiter_off）
/sys/module/migt/parameters/glk_disable            （limiter_off）
/proc/game_opt/disable_cpufreq_limit               （limiter_on/off，那是 OPPO 的）
```
`/proc/sys/walt/sched_boost` 存在（当前 0）。

所以 Scene 的 `limiter_off`/`limiter_on`、`common_app` 的 perfmgr 部分在本机是**空动作**。
这也是"别把 Scene 面板显示的参数当成真的生效了"的一个具体理由。

## 建议的分工（待确认）

核心原则：**同一个内核节点只能有一个作者**。按层切，而不是按"功能名"切。

| 层 | 归谁 | 具体节点 | 理由 |
|---|---|---|---|
| **温控**（何时允许多少频率） | **模块** | `cpu_nolimit_temp`、冷却设备 `cpu-cluster0/1`、`type=gpu`/`kgsl`、电池/die 保险丝 | 这是原厂表的替代层；Scene 自己也承认"温控会限制你拉频率" |
| **调度**（怎么用这些频率） | **Scene** | governor、`target_loads`、`hispeed_freq`、`walt/*`、`core_ctl`、`cpuset`、FAS | 与温度无关，交给它不冲突 |
| **GPU 上限** | **模块** | 冷却设备 `type=gpu`/`kgsl` | Scene 的 GPU 旋钮在本机不存在，它也无候选路径 |
| **充电限流** | 待定 | votable `curr_max`（模块）vs `charge_limit_ma`（Scene） | 同样只能一个作者 |
| **`scaling_max_freq` / `scaling_min_freq`** | **只能一个作者** | `policy{0,6}/scaling_*_freq` | 模块经 cdev 施加、Scene 直接写，二者互斥 |

两个可选的落地方式：

1. **模块占上限，Scene 关掉上限**：Scene 的 4 档里不设 `@cpu_freqs_max`（或改用 `balance`
   且不写 max），只让它管 governor/target_loads/cpuset。风险最低。
2. **Scene 占上限，模块只做豁免**：模块放弃自持 CPU 冷却设备曲线，只保留
   `cpu_nolimit_temp` 豁免原厂表，把"给多少"整体让给 Scene 的档位。
   代价是失去按体感动态调节的能力，且 Scene 的档位与温度无关。

**未做验证的部分（诚实标注）**：

- 没有实测"Scene 写 `scaling_max_freq` 后模块的 cdev 施加值谁赢" ——
  但内核语义上 `scaling_max_freq` 是 `min(所有 FREQ_QOS_MAX)` 的落点，
  两个作者都会反映在同一个节点上，**必须实测谁最后生效、以及是否抖动**。
- ~~未验证：打开自动挡后与模块 cdev 谁赢~~ —— **已实测，见下一节。**

## 另一层：Scene 的温控配置（与本节是两件事）

除性能调节页外，Scene 还有一套**温控配置替换**（`files/miui-thermal/`），
这部分与模块正面冲突且更根本（整表替换 + 写 `cpu_nolimit_temp`）。
当前**未启用**。取证与细节见 `data/scene-probe/` 与本节历史版本；
如需并入分工方案，须先决定"温控归谁"。

## 实测：打开动态档位（`dynamic_control`）之后

用户在 15:56 把 Scene 的动态档位打开（`global.xml` 的 `dynamic_control` 由 `false` 变 `true`），
配置源 `CLOUD_PROFILE_VERSION=20260815` / `branch=normal` / `SOURCE_SCENE_ONLINE`。
前台为普通应用（非游戏），`powercfg.xml` 里 `"*"` 映射 **`balance`**。实测结果：

### 指纹验证（5 组独立指标全部命中 `balance` 档）

| 节点 | 实测值 | `profile.json` 对应项 |
|---|---|---|
| `policy0/scaling_max_freq` | 2496000 | `@cpu_freqs_max "#2496000"`（`schemes.balance.app`） |
| `policy6/scaling_max_freq` | 2880000 | 同上第二参数 |
| `policy0/scaling_min_freq` | 883200 | `@cpu_freqs_min "#883200"`（`balance_active`） |
| `policy6/scaling_min_freq` | 768000 | 同上第二参数 |
| `cpu0/walt/hispeed_freq` | 1113600 | `@hispeed_freq "1113600"` |
| `cpu6/walt/hispeed_freq` | 1267200 | 同上第二参数 |
| `/proc/sys/walt/sched_boost` | 1 | `$sched_boost "1"` |
| `cpu6/core_ctl` min/max | 2 / 2 | `preset cpu6_on` |

20 秒内完全稳定不变。另有旁证：`scaling_min_freq` 基线（打开前）是
`p0=787200 / p6=883200`，打开后变为 `p0=883200 / p6=768000` ——
**而模块从不写 `scaling_min_freq`**，所以这两处只能来自 Scene。

**未命中的两项（如实记录）**：`cpu0/walt/target_loads` 实测是负值格式
（`-3 885770:-9 …`，与配置里的正值写法不同）；
`policy0` 的 `up/down_rate_limit_us` 实测 `1000/0`，而配置里 `common_app` 写的是 `0/1000`（相反）。
→ 这两项不按配置文件字面落地，作者未定。

### 与模块的关系：Scene 赢，且模块曲线被完全压制

| 层级 | 本次实测值（体感 46.7°C） |
|---|---|
| 原厂 SS 表 | 被模块 `cpu_nolimit_temp=51000` 豁免，**不施加** |
| 模块运行曲线 | 冷却设备 `cpu-cluster0/1` 均 `cur=0`（46.7°C 未到你配置的首档 48°C） |
| **Scene `balance` 档** | **`p0=2496000 / p6=2880000`** ← 实际生效值 |

关键结论：Scene 写的是 `scaling_max_freq`，模块写的是冷却设备（经 freq_qos MAX），
两者叠加取 `min`。而 **Scene 的档位与温度无关、且比模块的曲线更保守**：

- Scene `balance`（app）：p0 2496000 / p6 2880000 = 满频的 69% / 62%
- 模块（你的配置）：48°C 档就给 3302400 / 4339200，更凉则更宽

也就是说 —— **只要 Scene 停在 `balance` 档，模块的 CPU 曲线就不可能体现出来**
（Scene 的上限永远更低，`min` 永远取它）。实测数据：`data/scene-probe/live-dynamic-control-ON.txt`。

### GPU：不受影响

`type=gpu` 冷却设备 `cur=13`（342MHz，体感 46.7°C 对应的原厂档），模块没纳 GPU、
Scene 也没有可用节点（见上文"GPU：为什么这个页面在本机无效"）。
**GPU 仍然只在原厂温控手里。**

## 追加实测：档位切到 `fast` 之后（16:01）

`powercfg.xml` 变成 `"*" -> balance`、**`"io.github.mangi.eta" -> fast`**（按前台应用分档）。
前台为普通应用时实测并命中 `fast` 档：`max 2899200/3648000`、
`min 1113600/1382400`、`hispeed 1555200/1747200`、`sched_boost 1`（4/4 命中）。

### 与模块曲线的交叉点

| 档位 | p0 由 Scene 让给模块 | p6 由 Scene 让给模块 |
|---|---|---|
| **fast**（2899200 / 3648000） | **50~51°C** | **54~55°C** |
| balance（2496000 / 2880000） | 53~54°C | 55~57°C |

即：**档位越宽，模块的温控曲线越早接手**。选 `fast` 时，50°C 以上基本就是模块在管。

### 两个新观察（都与模块无关，但会影响判读）

1. **Scene 的 FAS 会写同一个 max 节点**：40 秒采样里 `p6` 上限有 3 次从 3648000 跳到
   **3859200** 再回落，而 3859200 正是 `_Games.json` 里 `fast` 档 `fas.freq` 的第一个值。
   → 档位上限并非恒定，Scene 内部还有一层会把它临时抬高。
2. **切档是分步写入的**：切换瞬间出现过 `p0 2496000 / p6 3129600` + `min 883200/768000`
   这种**混合值**（performance 的 max 配 balance 的 min），随后 `p0min` 还变过 384000。
   → 抓单次快照判断"当前是哪个档"会误判，必须多采样几次。

### 这个状态下"温控归模块"到底占到多少

| 温度带 | 实际决定者 |
|---|---|
| <48°C（模块曲线首档之前） | **Scene 档位**（fast: 2899200/3648000） |
| 50~60°C | **模块曲线**（p0 从 50~51°C、p6 从 54~55°C 起） |
| ≥60°C | 原厂（`RUNTIME_WITHDRAW=600` 交还） |
| 原厂 SS 表全程 | 被模块 `cpu_nolimit_temp=51000` 豁免 —— **"消除原厂随温度的剧烈台阶"这半句成立** |
| **GPU** | **全程仍是原厂**（`type=gpu` 冷却设备 cur=13 = 342MHz） |

## 追加实测：档位到底"动态"到什么程度（HP 20260815）

质疑点：前面看到的 `balance = 2496000/2880000` 可能只是某一瞬间的快照，HP 档是动态的。
于是做了两组 0.5s 采样对照实验（数据在 `data/scene-probe/dynamic/`）：
一组不保屏（中途熄屏），一组每 8s 唤醒保屏（分离变量）。

### 结论一：档位跟**电源状态**走，不跟负载走

| 组 | 静置 | 满载 60s | 卸载 |
|---|---|---|---|
| 不保屏 | balance 2496000/2880000 | balance，**中途熄屏后切 powersave 2112000/2112000** | powersave，p0min 降到 537600 |
| **保屏常亮** | balance | **全程 balance（p0max 162/164 样本 = 2496000）** | balance |

所以"满载会不会把 balance 动态调宽/调窄"的答案是：**档位本身不会因负载改变**；
之前看到的那次 balance→powersave 是**熄屏**引起的（实测当时 `mWakefulness=Dozing`、亮度 0，
且 `p0min=537600` 正是 `_Games.json` powersave 的 min）。

### 结论二：但 Prime 上限确实被动态收紧，且只在负载下出现

保屏组里 `p6max` 的分布：

- 静置 40 样本：**2880000 恒定（100%）**
- 满载 101 样本：**2880000（50）↔ 2668800（47）↔ 2438400（4）**，70 秒内变化 **37 次**（约每 2s 一次）

即：**负载下 p6 上限会被反复压低到 2668800（-2.1%），偶尔 2438400（-15%）**。
`p0min` 的松紧则在静置与满载下都跳（`883200 ↔ 384000`），与负载无关。

### 结论三：模块在 CPU 侧全程没有参与

两次实验里 `cpu-cluster0/1` 冷却设备 `cur_state` 恒为 0、`cpu_limits` 为空。
模块曲线首档是 48°C，而实验体感一直在 45.6–47.3°C —— **还没到模块的接手温度**。

### 一个实测到的真实冲突

mi_thermald 的 `thermal.dump`（16:10:12）里记录的是 **`cpu_nolimit_temp 49500`**，
而 49500 正是 Scene `powercfg.sh` 里 `hide_value $t_message/cpu_nolimit_temp 49500` 的值
（模块写的是 51000）。我自己的 0.5s 采样 161/161 次读到的都是 51000 ——
说明 **Scene 也在写这个节点，只是被模块 2s 周期的写入盖住**，mi_thermald 偶尔读到 49500。
这是目前唯一实测到的、两家争用同一节点的情况。

### 更正（后续查清）

本节曾把负载下 `p0max/p6max` 掉到 2745600/2880000/3129600… 归因为 Scene 的档位在动态调整。
**该归因已被证伪**：冻结 Scene 后重跑同一负载（`scene` 在场 0/120），同一批值照样出现。
真凶是硬件 **LMH**，见 `lmh-hardware-limit.md`。
Scene 与 LMH 的数值撞车（同源频率表），光比数值无法区分 —— 必须做隔离实验。

### 未解

收紧 `p6max` 的 `2668800`/`2438400` **不在 Scene 任何配置文件里**（已逐一 grep），
而 `2668800` 恰等于**原厂 SS-CPU6 表最凉档天花板**。两个候选写入者未区分：
mi_thermald 回压（因 `cpu_nolimit_temp` 被争用）或 Scene 的 FAS（`manifest.json` 声明 `"fas": true`）。
区分需要**改变状态**的实验（临时停 Scene daemon 或停模块），未做。

## 追加：16:18 状态与一处新发现的残留（boost）

当前状态（16:18，屏幕 Awake，前台普通应用）：

| 项 | 值 | 说明 |
|---|---|---|
| `powercfg.xml` | **`"*" -> fast`** | 用户把全局默认从 balance 改为 fast（原先那条按应用覆盖已移除） |
| Scene 实际上限 | **p0 2899200 / p6 3648000** | 与前次 `fast` 档指纹一致 |
| 模块 | `cdev0=cdev1=0`；`body=47.9°C` | 未到曲线首档 48°C，**待命中** |
| 模块（48°C 时） | `cdev0=cdev1=3` → 3302400 / 4339200 | 16:17:05 实测抓到，与曲线首档 `480:3302400/4339200` **完全一致** → 模块本身工作正常 |
| `cpu_nolimit_temp` | 51000（模块） / 49500（Scene 的 powercfg.sh） | 争用仍在 |
| GPU | `type=gpu` cdev=13 → 342MHz | 仍由原厂 mi_thermald 管理 |

交叉点（模块曲线 vs Scene `fast`）：

| 温度 | p0 生效者 | p6 生效者 |
|---|---|---|
| 48°C | Scene（2899200 < 3302400） | Scene（3648000 < 4339200） |
| 51°C | **模块**（2745600 < 2899200） | Scene |
| 54°C | 模块 | 打平（都是 3648000） |
| 57°C | 模块 | 模块 |

即选 `fast` 后，**p0 约 50~51°C、p6 约 54°C 才轮到模块接手**。

### 新发现：`boost` 被 Scene 留下为 0（跨模块残留）

- 实测 `/sys/devices/system/cpu/cpufreq/boost` = **0**，而模块 `state.txt` 里 `boost_enable=1`（含义是
  "保持系统默认"，即期望 1）。
- 来源：`profile.json` 的 **`schemes.powersave.call = [["/sys/devices/system/cpu/cpufreq/boost", "0"]]`**
  —— **只有 powersave 档会写 boost=0，`fast` 档没有 `call`、不会恢复**。
  之前熄屏切到 powersave 时写了 0，此后一直没被还原。
- 后果：**Prime 最高两档（4608000 / 4512000）不可达**（boost=0 时上限止于 4396800，
  见 `docs/gpu-thermal.md` 同源实测与 `module-v2.md` 的 BOOST 说明）。
- 与模块的关系：模块的 `BOOST_ENABLE=1` 是"不动这个节点、信任系统默认"。
  但**系统默认已被 Scene 改成 0**，该前提失效 —— 于是模块即便在"不限制"的温度区，
  也无法给出 4608000。

这是继 `cpu_nolimit_temp` 之后**第二处实测到的跨工具残留**，且这次是**单向污染**
（Scene 写、无人恢复）。

## 收口：关闭 Scene 动态档位并重启后，目标达成

用户决定关掉 Scene 的动态档位功能。执行与验证结果（证据 `data/scene-probe/`）：

### 关开关**但不重启**：无效

`dynamic_control` 已变 `false`（16:34），但：

- `sched_boost` 从 1 释放为 0（这一项释放了）；
- **`p0` 仍被钉在 1113600/2899200、`p6` 钉在 1382400/3648000**（fast 档的值），
  且 30 秒内 `p6max` 还 2 次跳到 3398400 —— daemon 仍在写。

原因：这些都是**内核节点的实时值，没有任何一方负责还原**
（`powercfg.sh` 是一次性脚本、无清理分支；`manifest.json` 的 `reboot:false` 只表示"不配置开机自启"）。
**必须重启才能归零。**

### 重启后：达标

`boot_index=355`。两项自愈（`boost` 回 1）与上限放开的实测对照：

| 项 | Scene 开启时 | 重启后 | 硬件上限 |
|---|---|---|---|
| `p0 scaling_max_freq` | 2899200 | **3628800** | 3628800 |
| `p6 scaling_max_freq` | 3648000 | **4608000** | 4608000 |
| `boost` | 0 | **1** | 1 |
| `sched_boost` | 1 | 0 | 0 |
| `cpu_nolimit_temp` | 51000（模块） | 51000（模块） | - |
| GPU `type=gpu` cdev | - | 8（342~578MHz） | 仍原厂 |

30 秒采样：`p0max` 恒 3628800；`p6max` 偶发掉到 4070400 再回 4608000。

**即：两个簇都到了硬件上限，模块独占 CPU 上限的决定权，Scene 退出。**
这正是"温控归模块、Scene 只管调度"想要的形态 —— 但注意代价见下。

### 一个必须记住的副作用：模块保险丝会跳，且回归需要数分钟

重启过程中实测到一次完整事故与自愈：

- `16:41:45` **`fuse trip: batt 481>=480`** —— 电池 48.1°C 越过 `FUSE_TEMP=480`。
  开机热积累加上此前连续压力测试的余热所致。
  → `mode=TRIPPED`、`nolimit=0`、交还原厂：**CPU 一度被钉到 1555200/1132800**
  （此时是原厂表 + 电池冷却设备在管，随降温逐步放松到 2227200）。
- `16:49:08` **`re-arm: batt=399 tdie=0 held 120s`** —— 自动恢复。
  判据是 `batt <= REARM_TEMP=430` 且持续 `REARM_HOLD=120s`。

结论：保险丝与自愈逻辑本身工作正常；但 **`REARM_TEMP=430`（电池 43.0°C）在重载后
需要几分钟才满足**，这段时间整机跑在原厂限制下，体感会明显变慢。

到此，"Scene 退出 CPU 上限、模块接管"的验证闭环完成。

## 定制温控danger与Scene HP/EP共存（2026-10-07）

证据见[data/peer-module-live/20261007](../data/peer-module-live/20261007/README.md)。当时本项目模块未安装，第三方定制温控v6.2处于danger模式（见[community-research.md](community-research.md) S11）；全部采集只读，开关与模板由用户在Scene内切换。

**分层**：定制温控只替换`/data/vendor/thermal/config`；Scene HP/EP作用于调度与CPU上下限（`scaling_min/max_freq`、WALT、core_ctl、cpuset），并在`powercfg.sh`中：

- 把`thermal_message/cpu_limits`写为各核`cpuinfo_max_freq`后改为444；
- 以tmpfs bind覆盖`temp_state`(0)、`market_download_limit`(0)、`cpu_nolimit_temp`(49500)、msm_performance的`cpu_max_freq`/`cpu_min_freq`，后两者另加`chattr +i`；
- 锁定migt/metis一组参数，`am force-stop com.xiaomi.joyose`。

这些都不触及温控配置目录或trip。HP与EP的这部分脚本相同；差异在profile的CPU上限：一般应用fast档大核HP为3648000、EP为4070400，EP另有pedestal档（4396800/3033600），游戏pedestal可到4396800/3302400。

**“卓越性能”开关**（APK只读：执行daemon命令`extreme-perf`，状态读`/sys/kernel/thermal/ttj`或`dynamic_tj`；本机前者不存在）：

| 时点 | dynamic_tj | cpu-hw-trip-0/1 | 15个gpuss/nsphmx trip2 |
|---|---|---|---|
| 开启前（danger，11:5x读取） | 0 | 105000 | gpuss-0..10与nsphmx-0为95000；nsphmx-1..3为105000（其trip1为95000） |
| 开启后 | 1105105，只读 | 下发失败`ret=-34`，仍105000 | 1105105 |
| 关闭后 | 1095095，只读 | 下发失败，仍105000 | 1095095 |

gpuss-0与nsphmx-0的trip2绑定kgsl与cdsp_sw_hmx的step_wise降频（其余区域的绑定未逐一核对）。开启前danger下GPU降频点仍是95000：danger删除的是mi_thermald的MONITOR-GPU段，内核step_wise这一层保持开机值；该开关之后才只剩trip1（105000，绑定未核对）、125°C hot与135°C几档。danger已把CPU闸门放到105°C，该开关对CPU无增益。何者写入1095095、重启能否恢复尚未取证。

**负载对照**（同一danger配置，单核spin / 双核sha稳态）：

| 条件 | 单核主核稳态 | 双核sha稳态 | sha时大核PMU | 主约束 |
|---|---|---|---|---|
| 仅danger | 101.9–102.3°C | 100.8°C | 4.06–4.11GHz | LMH |
| +Scene HP | 102.7–103.1°C | 78–83°C | 3.65GHz | sha被Scene 3648000封顶 |
| +Scene EP | 102.3–102.7°C | 101.1°C | 3.95–3.97GHz | Scene 4070400与LMH同时贴近 |

三轮电池温度依次升高（31–33、35.5–38.5、38.4–40.6°C），频率只比较量级。

**真实负载**（cpuburn-gpugflops，EP，8.4分钟）：GPU 1200MHz/99%持续，108–112.1°C，GPU与CPU冷却设备全程state 0；CPU+GPU同载时大核上限被LMH降到2.0–3.1GHz；纯CPU段小核有6个样本达105–105.8°C；电池37.2→52.7°C，quiet_therm 54.9°C。Scene只随前台应用改CPU上限，未改trip或温控配置。

**结论**：CPU侧可以共存，Scene负责上限与调度，LMH在105°C闸门处兜底。需要避免的是“卓越性能”开关（遗留只读`dynamic_tj`并推高GPU/NPU trip）和Scene自带的温控替换（`files/miui-thermal`，与定制温控写同一目录）。真实负载中GPU持续108–112°C且kgsl无动作，发生在“卓越性能”遗留1095095之后，不能归因于danger本身；danger单独时GPU内核降频点为95000，其实际降频效果未测。danger删除了按电池温度限制CPU/GPU的段；充电电流另由内核mca_thermal兜底限制（见充电观察）。
