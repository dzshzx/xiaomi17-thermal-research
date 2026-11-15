# Scene 性能调节页与模块的分工边界

第三方调优 App Scene（9.3.8）写哪些节点、在本机是否有效，以及与模块（温控）的分工。取证来自本机实测与 APK 布局/资源/dex 字符串；Scene 配置原文与采样在 `data/scene-probe/`。CPU最终策略与固件上报的判读见[control-map.md](control-map.md)及[lmh-mechanism.md](lmh-mechanism.md)。

## 当前结论速览

- 分工：温控归模块，Scene 只管调度（governor、`target_loads`、`hispeed_freq`、`walt/*`、`core_ctl`、`cpuset`、FAS）。Scene 的动态档位（`global.xml` 的 `dynamic_control`）保持关闭；它开着时 CPU 上限由 Scene 档位决定，模块 CPU 曲线体现不出来。排查“模块曲线不生效”时先看 Scene 动态档位与“卓越性能”是否被打开。
- 充电限流的归属未定：votable `curr_max`（模块）与 Scene 的 `charge_limit_ma` 同样只能一个作者。
- **GPU：Scene 的 GPU 旋钮在本机是空旋钮**（kgsl-3d0 下没有 devfreq 节点，`profile.json` 的 `gpu_max_khz` 别名也从未被引用），Scene 也不碰冷却设备，GPU 归模块无争抢。
- **CPU：Scene 直接写 `scaling_max_freq`/`scaling_min_freq`**，模块经冷却设备施加 freq_qos MAX，两者在同一终值上取 min，同一节点只能有一个作者。
- Scene 档位跟电源状态走（熄屏切 powersave），不跟负载走；FAS 会临时抬高 p6 上限；切档分步写入，单次快照会误判当前档。
- `powercfg.sh` 是一次性脚本、没有清理分支：关掉 `dynamic_control` 不重启无效，必须重启节点才归零。
- “卓越性能”开关把 `dynamic_tj` 写成 1105105，关闭后留下只读的 1095095；CPU trip 下发失败，15 个 GPU/NPU trip 被推高，日常降频失效。要避免。
- Scene 自带的温控替换（`files/miui-thermal/`）与定制温控/配置层写同一目录（`/data/vendor/thermal/config`），要避免。
- 负载下 `p0max/p6max` 掉到 2745600/2880000/3129600 等档位是 LMH，不是 Scene（冻结 Scene 后同一负载照样出现）。Scene 与 LMH 的数值来自同一频率表，光比数值无法区分，必须做隔离实验。

## 页面与节点

那个独立一级页面是 `activity_cpu_control`（菜单名 `menu_core_control` = "Cpu Control"）：Cpuset、每簇 CPU 频率、GPU（Min/Max Freq）、Core Online，底部 CPUCTL/STUNE/SCHED 入口，顶部“重启后保持”开关。页面与 `profile.json` 的 4 档 scheme 写 `scaling_min_freq`/`scaling_max_freq`，外加 `target_loads`、`hispeed_freq`、`core_ctl`、`cpuset`、`sched_boost`。页面上 `perf_helpinfo` 与 `perf_warn` 自己承认温控会限制拉频率、手动设定会被“自动挡”随时覆盖。

GPU 无效的证据：`profile.json` 只定义了 `"gpu_max_khz": "/sys/class/kgsl/kgsl-3d0/devfreq/max_freq"`；dex 里 GPU 候选路径为 `/sys/class/kgsl/kgsl-3d0/devfreq`、`/sys/class/devfreq/gpufreq`、`/sys/class/devfreq/mtk-dvfsrc-devfreq/cur_freq`。本机前两者不存在，`/sys/class/devfreq/3d00000.qcom,kgsl-3d0/` 只有 `device/power/subsystem/uevent`，没有 `min_freq`/`max_freq`/`cur_freq`。模块控制 GPU 走冷却设备（`type=gpu`/`type=kgsl`），Scene 完全不碰这条路径。

| 写入方 | 手段 | 最终落点 |
|---|---|---|
| 原厂 mi_thermald | SS 表 → `cpu_limits` → freq_qos MAX | `scaling_max_freq` |
| 模块 | `cpu_nolimit_temp` 豁免原厂表 + 自持冷却设备 `cur_state` | `scaling_max_freq` |
| Scene | 页面/档位直接写 `scaling_max_freq`、`scaling_min_freq`（别名 `cpu_max_6`/`cpu_min_6` → `policy6/scaling_*_freq`） | 同一个节点 |

Scene 各档的 `@cpu_freqs_max`（p0 / p6）是按应用/档位给的静态值，与温度无关，可用来认出频率撞值的来源：

| 档 | 应用（`profile.json` / `_Apps.json`） | 游戏（`_Games.json`） |
|---|---|---|
| powersave | 2112000 / 2112000（并把 `cpufreq/boost` 写 0） | 1996800 / 2438400 |
| balance | 2496000 / 2880000 | 2496000 / 2880000 |
| performance | 2496000 / 3129600 | 2496000 / 3648000 |
| fast | 2899200 / 3648000 | 2745600 / 4089600 |

动态档位开启时普通应用默认的 balance 档（2496000/2880000）比模块曲线更保守，min 永远取它。Scene 写 `scaling_min_freq` 而模块从不写，所以 min 值变化可用来判断 Scene 是否在写。动态档位随电源状态切换、不随负载切换：熄屏（Dozing）后由 balance 切到 powersave（p0min 降到 537600），保持亮屏时满载 60 秒仍是 balance（两组 0.5 秒采样见 `data/scene-probe/dynamic/`）。

`profile.json` 是跨机型模板，本机不存在的节点（写不进、静默无效）：`/sys/module/perfmgr/parameters/perfmgr_enable`、`/sys/module/migt/parameters/glk_disable`、`/proc/game_opt/disable_cpufreq_limit`。所以 Scene 的 `limiter_off`/`limiter_on`、`common_app` 的 perfmgr 部分在本机是空动作，不要把 Scene 面板显示的参数当成已生效。`/proc/sys/walt/sched_boost` 存在。

## 跨工具残留与争用

- `cpu_nolimit_temp`：Scene `powercfg.sh` 里 `hide_value $t_message/cpu_nolimit_temp 49500` 也写这个节点，模块写 51000 并按轮次盖住它，mi_thermald 偶尔读到 49500。这是实测到的两家争用同一节点。
- `boost`：`profile.json` 的 `schemes.powersave.call` 把 `/sys/devices/system/cpu/cpufreq/boost` 写 0，其他档不恢复；留下 0 时 Prime 最高两档不可达。模块启用 boost 时每轮校核写回 1（module-v2.md 2b 节）。
- 动态档位开启、模块未到接手温度时，负载下 p6 上限会被反复压到 2668800、偶尔 2438400（约每 2 秒变一次），静置时不变。这两个值不在 Scene 任何配置文件里，2668800 恰等于原厂 SS-CPU6 表最凉档天花板。写入者是 mi_thermald 回压（因 `cpu_nolimit_temp` 被争用）还是 Scene FAS（`manifest.json` 声明 `"fas": true`）未区分，需要改变状态的实验。
- 关闭动态档位并重启后，两簇 `scaling_max_freq` 回到硬件上限 3628800/4608000、boost 回 1、`sched_boost` 回 0，模块独占 CPU 上限的决定权。
- 重启前后若有余热，电池保险丝可能触发，re-arm 要等电池降到 `REARM_TEMP` 以下并持续 `REARM_HOLD`，重载后需要几分钟，期间整机跑在原厂限制下。

## 定制温控danger与Scene HP/EP共存

证据见[data/peer-module-live/20261007](../data/peer-module-live/20261007/README.md)。当时本项目模块未安装，第三方定制温控v6.2处于danger模式（见[community-research.md](community-research.md) S11）。

**分层**：定制温控只替换`/data/vendor/thermal/config`；Scene HP/EP作用于调度与CPU上下限（`scaling_min/max_freq`、WALT、core_ctl、cpuset），并在`powercfg.sh`中：

- 把`thermal_message/cpu_limits`写为各核`cpuinfo_max_freq`后改为444；
- 以tmpfs bind覆盖`temp_state`(0)、`market_download_limit`(0)、`cpu_nolimit_temp`(49500)、msm_performance的`cpu_max_freq`/`cpu_min_freq`，后两者另加`chattr +i`；
- 锁定migt/metis一组参数，`am force-stop com.xiaomi.joyose`。

这些都不触及温控配置目录或trip。HP与EP的这部分脚本相同；差异在profile的CPU上限：一般应用fast档大核HP为3648000、EP为4070400，EP另有pedestal档（4396800/3033600），游戏pedestal可到4396800/3302400。

**“卓越性能”开关**（APK只读：执行daemon命令`extreme-perf`，状态读`/sys/kernel/thermal/ttj`或`dynamic_tj`；本机前者不存在）：

| 时点 | dynamic_tj | cpu-hw-trip-0/1 | 15个gpuss/nsphmx trip2 |
|---|---|---|---|
| 开启前（danger） | 0 | 105000 | gpuss-0..10与nsphmx-0为95000；nsphmx-1..3为105000（其trip1为95000） |
| 开启后 | 1105105，只读 | 下发失败`ret=-34`，仍105000 | 1105105 |
| 关闭后 | 1095095，只读 | 下发失败，仍105000 | 1095095 |

gpuss-0与nsphmx-0的trip2绑定kgsl与cdsp_sw_hmx的step_wise降频（其余区域的绑定未逐一核对）。开启前danger下GPU降频点仍是95000：danger删除的是mi_thermald的MONITOR-GPU段，内核step_wise这一层保持开机值；该开关之后才只剩trip1（105000，绑定未核对）、125°C hot与135°C几档。danger已把CPU闸门放到105°C，该开关对CPU无增益。何者写入1095095、重启能否恢复尚未取证。

负载对照（同一danger配置）：仅danger时双核sha稳态大核约4.06–4.11GHz，主约束是LMH；加Scene HP时被Scene 3648000封顶；加Scene EP时Scene 4070400与LMH同时贴近。真实负载（cpuburn-gpugflops，EP，8.4分钟）下GPU 1200MHz持续、108–112.1°C，GPU与CPU冷却设备全程state 0；CPU+GPU同载时大核上限被LMH降到2.0–3.1GHz。Scene只随前台应用改CPU上限，未改trip或温控配置。

**结论**：CPU侧可以共存，Scene负责上限与调度，LMH在105°C闸门处兜底。真实负载中GPU持续108–112°C且kgsl无动作，发生在“卓越性能”遗留1095095之后，不能归因于danger本身；danger单独时GPU内核降频点为95000，其实际降频效果未测。danger删除了按电池温度限制CPU/GPU的段；充电电流另由内核mca_thermal兜底限制。
