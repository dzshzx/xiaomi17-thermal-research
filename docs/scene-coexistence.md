# Scene 性能调节页与模块的分工边界

> 目的：查清 Scene 的 **CPU/GPU 性能调节页**是什么、写哪些节点、在本机是否真的有效，
> 并据此划出与模块（温控）的分工。
> 取证：本机实测（Debian 共享挂载 + MT 管理器 MCP + shell）+ APK 布局/资源/dex 字符串。

## 当前结论速览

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
- Scene 的"自动挡"当前**未在写上限**，判据两条：
  1. `shared_prefs/global.xml` 里 **`dynamic_control=false`**（自动调节总开关关闭）、
     各 `monitor_*` 也是 `false`；
  2. 实测 `p0_max=3628800`、`p6_max=4262400`，而 Scene 的 `balance` 档会写
     2496000/2880000 —— 若在生效就不是这个值。
  **仍未实测**的是"打开自动挡后与模块的 cdev 施加值谁赢、是否抖动"。

## 另一层：Scene 的温控配置（与本节是两件事）

除性能调节页外，Scene 还有一套**温控配置替换**（`files/miui-thermal/`），
这部分与模块正面冲突且更根本（整表替换 + 写 `cpu_nolimit_temp`）。
当前**未启用**。取证与细节见 `data/scene-probe/` 与本节历史版本；
如需并入分工方案，须先决定"温控归谁"。
