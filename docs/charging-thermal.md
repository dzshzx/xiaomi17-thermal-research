# 充电温控：机制与结论

> 本文是充电侧的结论汇总。

## 当前结论速览

本机live DT和驱动补验：快充策略的temp_para1、batt_para_atl在48°C及以上把允许最大电流设为0；温度检查可直接停止快充。热端回差与01:55骤降、45.9°C附近恢复的记录吻合。它与curr_max的JEITA投票、wired_thermal_remove撤销热投票是不同层次；首次事件缺少对应MCA退出日志，因果结论保留为强推断。

本地/global两张ATL表已分别用本机真实AArch64门控指令窗口回放10项，热端回差状态46.0°C仍拒绝、45.9°C允许；使用合成内存和显式外部调用模拟函数，不构成高温硬件验收。拒绝分支直接关闭CP并请求适配器退压，确认是快充策略的软件门控，而不是硬件OTP阈值证据。

后续只读采集已经补充CP电流/电压、快充路径、其他使能/暂停投票和默认已启用的MCA日志。USB current_now由buck电流接口提供；CP运行时不能仅用它计算总输入功率。阶段结论与证据见[module-runtime-observation.md](module-runtime-observation.md)。

## 1. 边界

研究范围不做 dtbo/内核镜像改动。

被否定的两条抬阈值路线：刷 dtbo 改阈值（刷错可能变砖，并与 OTA 冲突）；自制内核模块挂钩（要匹配源码与 modversions，崩溃即内核 panic；符号 CRC 问题见 [module-runtime-observation.md](module-runtime-observation.md)）。

高电量段提速不采用直接抬电压、强制保持FFC、覆盖终止判断、回退新电池循环档、清零循环数：现有证据不能证明它们对这块电池可接受。先定位smart_fv的写入者与FFC退出条件，发现非必要限制时，在保留原厂电压、温度、老化边界的前提下离线回放并写明失败恢复，再出候选。

## 2. 充电链路结构

链路全部由可加载内核模块组成（无 C 源码公开，行为以本机 `.ko` 反汇编为准）：

```
PD/PPS 协商 → 电荷泵(div2/div4) 或 buck(9V)
    ↑ mca_strategy_quickchg / mca_strategy_buckchg  策略层（stage、vstep、110s 监视窗口）
JEITA 层：mca_buckchg_jeita（buck 路径）+ quickchg 内部 jeita_fcc（快充路径）
热控档位层：mca_charger_thermal —— 15 档限流表
投票汇总：mca_voter → wired_ctrl_limit → charge_interface 取最严 → ichg_limit / iin_limit
辅助：mca_business_charger_comp（状态机 / debug_ctrl / 事件）、charger_partition（持久化层）
mi_thermald：经 cooling device（type=battery，编号每次开机变）参与投票
```

数据流（实测吻合）：`W_TL 跳档 → wired_ctrl_limit 变化 → ichg_limit 被压 → Vbus 从 17–18V 回落到 9V → 电荷泵退出 → 功率崩落`。灭屏静置约 30% 起充时，电池 41.4°C 附近 W_TL 0→14、Vbus 17.7→9.35V、电荷泵停用，输入功率从约 50W 崩落到约 4W（`data/charge_trace.csv`）。

`mca_strategy_func_set_config` 在 `mca_business_charger_comp` 里只有一个调用点：写 `/sys/class/power_supply/usb/input_current_limit`（该 psy 唯一可写的属性）进入 `usb_psy_set_prop`，以 id=0 调到 `mca_strategy_buckchg` 的 set_config。后者只对少数离散值（约 100/500/900mA 等）做状态通知与记录，不能用来调节限流；这条路不能在保留保护的前提下软调充电电流（反汇编，`references/disassembly/` 的 bc_comp、buckchg 副本）。快充（id=1）的 set_config 槽为空，见 [strategy-engineering.md](strategy-engineering.md)。

## 3. wired_thermal 限流表（15 级 × 10 列，mA）

原表见 `references/kernel-source/pudding-charger-common.dtsi` 的 `wired_thermal`（列名在其上一行注释）；设备 dump 与该表 150/150 值一致。

映射规则（5 个实测点验证）：`wired_ctrl_limit = ctrl` 时取**表行 = ctrl − 1**；`ctrl = 0` 表示温控不介入（直通，目标 10.3–18.4A，CP 峰值实测 12.3A）。

- 验证点：ctrl 5→7000mA（row4）、7→5000（row6）、11→2000（row10）、14→1000（row13）、0→无限制。
- 档位写入者：type=battery 的 cooling device 的 `cur_state` 与 `wired_ctrl_limit` 恒等（12/12、11/11 实测）→ 热框架经 cooling device 设档。
- 10 列与 10 个同名 votable 的对应见[charging-voter.md](charging-voter.md)。

## 4. 亮屏与限流（实测）

屏幕状态是档位的主导因素之一。

| 屏幕状态 | 档位 | 实际电流 | 备注 |
|---|---|---|---|
| Awake（亮屏使用） | 11–14 | 1~2.5A ≈ 8W | 档位随温度细分：36.5°C→11、38°C→12、≥39°C→14 |
| Dozing（灭屏放置） | 0 | 目标 10.3A，峰值 12.3A ≈ 50W | 41.5°C 附近灭屏仍会到档 14 |

结论：亮屏限流 1–2A 是**设计内的用户态策略**，不是故障；"充电慢"的感受来自亮屏使用。信号链：panel 事件 → smart_charge / buckchg / fg_comp / thermal_interface（各自 panel 回调）→ mi_thermald 综合（屏幕 + 温度）→ 写 cooling device。

快充目标电流可在 dmesg 的 `mca_quick_charge` 「ibat:」行读到（档 14 时 1000mA，档 0 时 10307mA）；屏幕状态读 `thermal_message/screen_state`（0 灭屏/doze，1 亮屏）。

本模块未装、第三方定制温控v6.2 danger模式在场时（原厂充电兜底），电池43°C起内核thermal客户在`curr_max`台账投4928mA，电池端功率约9–17W；模块接管时同温度档为17–45W。同温度档熄屏比亮屏多约2–7W。这两轮SOC在48–69%，不是严格A/B，不能外推到80%以上（数据与两轮条件见`data/charge-compare/20261007/`）。

## 5. JEITA 与电池规格余量

- JEITA 层同时存在本机表与 gbl 表；温度带含 23-35 / 35-40 / 40-48 / 48-55 / ≥55（gbl 版为 23-38 / 38-43 / 43-48）；**≥48°C 降档、≥55°C 停充**。
- 源码↔设备核对：`jeita_para` 结构一致、10 处差异（全部为 vterm 低 10mV）；`jeita_para_ffc` 4 处、gbl 版 9 处，差异方向一致 → 源码可作结构与语义参考，**数值以设备实测为准**。报告见 `references/SRC_vs_DEVICE*.txt`。
- 电池规格（明文 BAA 表）允许 40-48°C 档快充（17600 → 12400 → 12204 → 10170 → 8136 mA 阶梯），而实际 41°C 附近就被压流 → **存在可利用余量**。
- 余量的代价是电池寿命：40°C 以上大电流充电会加速析锂与容量衰减。
- 高电量收流（显示电量83–90%，电池约42°C）是快充末段的电压闭环：电池电压触到末行目标4490mV后，适配器请求每次退200mV，电流随之回落，电池端功率由约21W降到14.7W。没有生效的“到80%锁瓦数”规则：现场smart_charge/soc_limit未启用、smart_night=0、live DT `qc_taper_soc_thr=100`（没有采到79→80%跨界样本）。模块的18400mA force覆盖了JEITA的8136mA投票，收流与该投票无关。
- 末行目标是当前ROM的BAA循环档配置减smart_fv：本机BM6G/ATL/pack_vendor 3、377次循环落在301–800档，40–48°C下FFC末行4510mV、normal末行4450mV，各减smart_fv 20mV即现场的4490/4430mV。`/data/vendor/batteryantiaging/`下的`BAA_config_final.json`、`BAA_battSpec.csv`是旧缓存，比ROM高10mV，不是当前在用的表。
- 约91%时快充策略由FFC段换到normal段（stage 9→3，低端电流2644→339mA），随即stop_charging退出CP、转buck约7W。触发FFC退出的条件未查明，不能当成固定91%阈值。反汇编地址、live DT表值与BAA解码方法见`data/charge-soc/20261010/README.md`。

## 6. 两个"移除热控"开关（核心答复）

> 二者语义都是**移除 / 退出**有线充电热控策略，**不是提高阈值**。

| | A. 运行时开关 | B. 持久化开关 |
|---|---|---|
| 节点 | `/sys/class/xm_power/charger/charger_thermal/wired_thermal_remove` | `/sys/class/xm_power/charger/charger_common/debug_ctrl` |
| 写入 | `echo 1 > 该节点`（`%d`） | `echo "remove_temp_limit 1" > 该节点`（`%s %d` 空格分隔） |
| 持久化 | 无（`mca_charger_thermal.ko` 不依赖 charger_partition） | 有（写 charger 分区，重启仍生效） |
| 恢复 | 重启自动归零 | 需再写 0 |
| 建议 | **实验与日常使用首选** | 仅作了解，不建议实际使用 |

其他命令：`debug_ctrl` 接受 `double85` / `remove_temp_limit` / `soc_limit`（2 参）/ `memory_test`；`property` 节点才是 `name=value` 格式。

charger 分区 1MiB，只有头部有数据（magic `0x20240725`、version 2），字段全为 0：`debug_ctrl` 的持久化机制在本机没有用过。

**反汇编证据**（`mca_charger_thermal.ko`，`handle_limit` 两分支）：
- `remove_req == 0`（正常）：按 W_TL 行值逐路投票，`en = (值 ≠ 0)`；
- `remove_req != 0`：首次把全部 10 路投票置 `en = 0`（**撤销**）并置静态 latch，之后保持撤销直退。

残留保护不受影响：JEITA（≥48 降档 / ≥55 停充）、适配器与通道上限、其他投票者、硬件保护。

## 7. 三组受控实验的结论（原始数据与报告见 `experiments/`，方法见 `experiments.md`）

1. `remove = 1` 的语义在实验层面确证——**撤销**热控投票，而非抬阈值；系统 JEITA 与硬件保护仍在工作（实验 A：灭屏快充跨过 41.4°C 无降档，策略升档被撤销为 `en=0`）。
2. 常规快充（无负载）die 峰值 77°C，85°C 保险丝不会误触发；85°C ≈ 系统自身在高负载下的容限（实测约 84.5°C）。
3. `remove = 1` 同样覆盖亮屏档（实验 E 窗口内屏幕保持 Awake，充电维持 5–6A，无 1–2A 亮屏限流）。

## 8. 未解与遗留

1. JEITA `max_current`(=4000) 与 CP 路径实测 11A 电池电流的关系尚未查清（buck 与 CP 两套 JEITA 的分工）。
2. `"max current duration too long"` 与 110s 监视窗口对持续高功率的长期影响（策略降级 vs 温度降档）。
3. 运行时策略入口 `mca_strategy_func_set_config` 不能用来调节限流（见 §2 末段）；`/sys/class/xm_power/charger/strategy_pbb/*` 在充电时也不存在。
4. die 90°C 低 SOC 补充测试（可选）。
5. dtbo / 内核镜像路线（真正抬阈值）：BL 已解锁使其"可行但高风险"，未推进。
6. JEITA 节点带 `has-global-batt-para`，本机表与 gbl 表实际用哪套尚未查清。
7. 内核开了 `CONFIG_DYNAMIC_DEBUG_CORE`，可经 debugfs 打开 mca 驱动的动态日志（未试）。
8. smart_fv=20mV的写入者与FFC退出的实时触发条件未确认。要回答“是否在80%切一刀”，需另采同一充电会话75–85%的UISOC/RSOC、电池电压、阶段、投票与适配器请求。
9. debugfs 顶层 `thermal/config`（0600）读返回 I/O error，疑似写口，创建者未查。

## 9. 已知更正（避免重蹈）

1. "充电限流与 mi_thermald 无关" → 错：mi_thermald 通过 cooling device（battery）参与投票；"停服务后限制不变"不能证伪该路径（停止不会清除已写入状态）。
2. "wired_thermal 前几列是温度阈值" → 错：列是输入 / 充电电流 × CP 倍率，非温度。
3. "`debug_ctrl` 用 `=` 写入" → 错：是 `%s %d` 空格格式。
4. "BL 锁定" → 错：实际已解锁（`/proc/bootconfig` = orange）。
5. "改开关后重启一定恢复" → 仅对开关 A 成立；开关 B 会持久化。
6. `ro.boot.*` 显示 green/locked 是其他模块的属性伪装（resetprop 改不到 `/proc/bootconfig`），BL 与校验状态以 `/proc/bootconfig` 为准。
