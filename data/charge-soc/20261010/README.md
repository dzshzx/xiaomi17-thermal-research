# 高电量充电收流：设备树、同源驱动与实机（2026-10-10）

## 结论

本机高电量时仍会收流，当前温控模块并未接管电压阶段与快充退出逻辑。此次直接观察到显示电量83–90%时，快充末段电压闭环将电池端净充电功率从约21W逐渐压到约14.7W；并未发现当前生效的“达到80%统一锁定某瓦数/停止充电”规则。

本轮没有79%→80%跨界样本，不能断言整个系统绝无其他80%策略，也不能把本次91%退出CP推广为固定91%阈值。

## 身份与范围

- 时区Asia/Shanghai。内核环形日志实际覆盖20:24:02.041–20:31:38.685，包含376条电池日志和534条快充调节日志；另外27组顺序sysfs读数。
- 现役模块v2.0.13/2013，守护pid4714；ARMED，layer=active/nogpu-nochg，当前充电请求limit:18400。
- 配置SHA256 `d1137378f6a3a25391be3349d6ac95754c724b044a5e4c3b4dffff18a3a29ba4`，采集前后未变。没有改配置、充电开关、sysfs控制参数，没有施加负载。
- 安装驱动 `/vendor/lib/modules/mca_strategy_quickchg.ko` 与仓库 `references/disassembly/mca_strategy_quickchg.analysis.ko` SHA256完全一致：`5a6ecc2235540296c1adf1f2356e075f4797ca2f960d1ca1714a703e12911a18`。
- 开工git fetch后本地HEAD=774ce7f、origin/main=56060c0，落后5提交、无分叉、原工作树干净。已读取远端AGENTS及相关差异；运行逻辑相关差异为注释，不合并/改写对方提交。本轮只新增本证据目录，未commit/push。
- 采集第一次异步任务因timeout_ms=10000提前终止，保留2组样本；第二次采用180000ms期限，25组采集完整结束。统计未把计划采样量当实得量。原始date -Ins时间戳含小数逗号，导出CSV归一化为小数点；未修改原始文件。

## 实测

下表来自去重内核 `fg_update_status`。功率为 `-CURRENT×VOLTAGE`，是电池端净充入功率，不是插座/充电器输出功率。91%行包含CP退出前后两种路径，不能当成固定SOC功率档位。

| 显示电量 | 样本数 | 电流中位数(A，充入) | 电池端功率中位数(W) | 电池温度范围(°C) |
|---|---:|---:|---:|---|
| 83% | 30 | 4.686 | 20.95 | 41.1–42.1 |
| 84% | 37 | 4.684 | 21.00 | 41.8–42.1 |
| 85% | 41 | 4.325 | 19.35 | 41.8–42.1 |
| 86% | 42 | 4.113 | 18.41 | 41.7–42.1 |
| 87% | 47 | 3.820 | 17.10 | 41.6–42.5 |
| 88% | 49 | 3.622 | 16.20 | 42.1–42.5 |
| 89% | 51 | 3.430 | 15.29 | 41.8–42.1 |
| 90% | 56 | 3.276 | 14.68 | 41.8–42.3 |
| 91%（含换路径） | 23 | 1.676 | 7.41 | 41.8–42.3 |

电池温度大体稳定在42°C，并非跨48°C热端门控或48.5°C模块保险丝导致。直接sysfs样本中wired_ctrl_limit始终0，curr_max force_active=1/force_val=18400；快充电流台账JEITA原投票8136mA，但effective被DEBUG_FORCE_CLIENT覆盖为18400。因而不能把当前收流解释为该JEITA电流投票成为最小值。

## 电压闭环的直接证据

快充调节日志持续显示 `cur_stage[9]`、`vbat:4490/实际值`，ibat目标仍18400mA。

- 20:25:33.169：目标4490mV，实测4491mV，电流4691mA，`final_vstep:-200`。
- 20:25:33.915：适配器请求由19020降至18820mV，电池4469mV/4058mA。
- 20:27:26.227：目标4490mV，实测4490mV，`final_vstep:-200`；下一条适配器请求18920→18720mV。
- 20:30:32.328同样出现4490/4490与-200mV退压。

这构成“触电压目标→退适配器电压→电流回落”的直接闭环证据，不只是SOC与功率相关。

同源反汇编位置：

- `mca_quick_charge_select_stage` 0x6150–0x61ec：读取电压/电流三元组，比较电池电压与curr_min；形成2×行索引及奇偶阶段。末行电压会扣减D+680。
- `mca_quick_charge_regulation` 0x7040–0x709c：用stage/2取当前行，末行目标减D+680，计算电压余量。
- 0x729c–0x7304：奇数stage走电压目标比较；电压触线进入0x739c后的负vstep路径，未触线且余量不足也不再持续升压。
- `strategy_quickchg_smartchg_delta_fv_callback` 0xab54–0xaba8，0xab90将投票值保存至D+680。现场smart_fv及smartchg_delta_fv有效值均20mV，证明另一条电压修正仍参与；不是电流force能覆盖的控制。

当前4490mV不能直接用DT末行4555mV减smart_fv=20mV复算出来。20:40后的[提速可行性跟进](tail-optimization.md)已解码当前ROM BAA配置并精确回加密核验：本机BM6G/vendor3、377次循环对应301–800档，FFC末行4510−20=4490mV，normal末行4450−20=4430mV，低端电流2644/339也同时匹配。形成源配置、身份、回调和运行日志的强互证；尚未直接读取RAM表，smart_fv=20的具体写入者和FFC退出的实时触发条件仍开放。

## 91%时另一次路径切换

20:30:36.167，电池仍约41.9°C，日志从stage9/目标4490/低端电流2644变为stage3/目标4430/低端电流339；随后：

1. 20:30:36.346：`mca_quick_charge_stop_charging:574 stop charge`。
2. 20:30:36.683：buck解除input_suspend，输入限流1000mA。
3. 20:30:42.309：buck输入限流1600mA。
4. 20:30:42.320：buck读回VBUS=8.770V、IBUS=0.987A；后续继续Charging，电池端约7W量级。

模块配置和18400mA强制上限未变。确认是快充策略换阶段后退出CP、转buck继续充电；换表/FFC状态切换的上游触发尚未查明，不能直接归为固定91%规则、恒压收流自然结束或温度退出。

## “80%限制”与此前材料的关系

- 现场smart_charge/soc_limit=0；soc_limit投票effective=none/v101；chg_enable的soc_limit未启用，quick_chg_disable的soc_limit投票值0，未禁止快充。smart_night=0。当前不是SOC上限保护正在停充。
- live DT `qc_taper_soc_thr=100`，不是80。这只证明该具体QC参数的数值，不代表穷尽全部用户态策略；现场协议为PD_PPS。
- 模块 `module/v2/run.sh` 的充电曲线基于电池温度，现场为400:18400 440:18400 475:2000，无80%分档。它覆盖curr_max投票并移除选定系统机身充电温控段，不改快充策略的电压行与退出逻辑。
- live DT `ffc_para_40_48`三元组（mV/mA/mA）：4285/18400/12400；4345/12400/12204；4395/12204/10170；4495/10170/8136；4555/8136/2644。说明原始快充方案按电压分阶段，并不是一条80%固定瓦数表。受运行时表更新、smart_fv与当前force覆盖影响，不能把这些静态电流值当成本轮实际限值。
- [`docs/charging-thermal.md`](../../../docs/charging-thermal.md) 已区分热投票、策略层与CP/buck；[`docs/strategy-engineering.md`](../../../docs/strategy-engineering.md) 说明正常/FFC电压表可被BAA更新；[`docs/charge-integration-matrix.md`](../../../docs/charge-integration-matrix.md) 登记stage/regulation读者。
- 历史 [`data/charge-compare/20261007`](../../charge-compare/20261007/README.md) 两轮实际SOC仅48–63%和49–69%，不能用其中30–45W级结果推论80%以上也应持续同功率；两轮本就不是严格A/B。

## 边界与复核

本轮是自然充电中的只读观察，未控制屏幕/整机负载；电池端净功率也受整机用电影响。但电压触线退压日志直接证明电压环在限制输出，并不依赖把功率差全归SOC。

如需精确回答是否“就在80%切一刀”，需另采同一充电会话75–85%的UISOC/RSOC、电池电压、阶段、投票与适配器请求；本轮没有该跨界，不能补造。

外网搜索/打开工具未返回可用正文或来源，本结论不依赖外网检索，以上来源均为既有项目原始材料、同源驱动和本机只读记录。

## 证据文件

- `summary.json`、`fg.csv`、`regulation.csv`、`samples.csv`：统计和归一化数据。
- `charge-kernel.log`：两轮环形日志去重合并，包含可追溯的原始日志行。
- `details.log`、`state.start/end`、`config.start`、`config.end.sha256`、`identity.final.txt`：台账与身份。
- `transition-full.log`：20:30:30–42路径切换附近日志。
- `capture.sh`、`summarize.py`：本轮固定路径、有界只读采集及整理脚本；未登记为通用工具。
- 原始目录：Android `/data/local/tmp/thermal_work/charge-soc-20261010-2027` 与 `...-2030`。前者含同源驱动反汇编；两目录均保留，无清场。
