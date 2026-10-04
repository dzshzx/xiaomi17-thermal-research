# 交接文档：Xiaomi 17 充电温控分析

- 生成时间：2026-10-04 19:00（设备本地时间）
- 分析方式：全程**只读**（本主题：未写入任何内核/充电开关；所有产物只写入 /data/local/tmp/thermal_work/）
- 结论一句话：**充电温控阈值本体在内核设备树里、运行时只读；内核提供两个「移除有线充电热控」的运行时开关（是 remove，不是 raise）；是否能让 50W 在高温段延续，尚待一次受控实验（未批准、未执行）。**

---

## 0. 给接手者的提示
本会话中多个早期结论被后续证据修正（见 §9 更正清单）。**引用前优先看本文档，不要沿用更早的中间结论。**
另一个背景：CPU 调频（2112MHz 上限）问题用户已明确不追究，与本主题无关。

## 1. 设备与环境
| 项 | 值 | 备注 |
|---|---|---|
| 机型 | Xiaomi 17（device=`pudding`，市场名 Xiaomi 17） | 同分支还覆盖 17 Pro / 17 Pro Max |
| SoC | SM8850（`canoe`） | |
| 系统 | Android 16（W），build `pudding:16/OS4.0.0.32.XPCCN:user` | |
| 内核 | 6.12.69-android16-6-4k SMP preempt modversions aarch64 | 充电链全部为可加载内核模块 |
| Root | KernelSU 4.2.0（LKM 模式），ksud 可用 | |
| BL 状态 | **实际已解锁**：/proc/bootconfig = `orange`/`unlocked` | `ro.boot.*` 的 green/locked 为模块伪装（resetprop 改不到 /proc/bootconfig） |
| 电池 | 设计 7000mAh / 当前满充 6580mAh，循环约 369 次 | 早前读数 |

## 2. 官方源码（已取得并与本机核对）
- **kernel_devicetree** @ 分支 `popsicle-w-oss`，commit `667482462e15458b602a2688a94efd47a5010141`
  - 关键文件：`qcom/pudding-charger-common.dtsi`（40,026B；sha256 `baf1954363fa1ada...`；git blob `365e61d4bd4273ea81c1e9c47a7b3e28cf8cdfa9`）
  - 副本：`refs/pudding-charger-common.dtsi`
- **Xiaomi_Kernel_OpenSource** @ `popsicle-w-oss`，commit `45705be1220b4cfa8100516ad86711656c0b634e`（含 `build.config.msm.pudding`）
- MiCode 组织**没有公开充电驱动 C 源码**（charger/battery/mca 仓库均无）→ 驱动行为以本机 `.ko` 反汇编为准。

## 3. 充电链路（当前最佳理解）
```
PD/PPS 协商 → 电荷泵(div2/div4) 或 buck(9V)
    ↑ 由 mca_strategy_quickchg / mca_strategy_buckchg 策略驱动（stage、vstep、110s 窗口）
JEITA 层：mca_buckchg_jeita（buck 路径）+ quickchg 内部 jeita_fcc（快充路径）
thermal 档位层：mca_charger_thermal ——15 档限流表；投票（mca_voter）→ wired_ctrl_limit
最终：charge_interface 汇总各投票者（eff_client）取最严 → ichg_limit / iin_limit
辅助：mca_business_charger_comp（状态机、debug_ctrl、事件）、charger_partition（持久化层）
mi_thermald：经 thermal cooling device（type=battery，cooling_device34）参与投票（见 §9-1）
```
数据流要点（实测吻合）：`W_TL 跳档 → wired_ctrl_limit 变化 → ichg_limit 被压 → Vbus 从 17–18V 回落到 9V → 电荷泵退出 → 功率崩落`。

## 4. 已验证事实（按证据等级）
**【实测】干净充电曲线**（息屏静置，约 30% 起充）：4.2W → **49.8W（41 秒）** → 维持 **50–53W 约 3 分钟** → 电池 41.4→41.5°C 时崩至 ~4W（Vbus 17.7→9.35V，CP 停）→ 41–43°C 区间 10–17W 缓慢恢复。数据：`charge_trace.csv`（98 行；注意其中"功率"为 CP 路径功率，不等于整机输入）。
**【实测】W_TL ↔ 限流 3/3 吻合**：W_TL=7→2600mA；11→2000mA；14→1000mA；W_TL=0 → buck 默认 3000mA。（对应 wired_thermal 表第 4 列，源码注释名 `9v_ichg`）
**【源码+实测】wired_thermal 表**：15 档 × 10 值 = `5v_in, 9v_in, 5v_ichg, 9v_ichg, div1_single, div1_multi, div2_single, div2_multi, div4_single, div4_multi`；第 5–10 列电流 13500→500mA 逐档递减。**与设备 150 值逐项一致。**
**【源码】JEITA（mca_buckchg_jeita）**：设备同时存在本机表与 gbl 表；温度带含 23-35 / 35-40 / 40-48 / 48-55 / ≥55（gbl 版为 23-38 / 38-43 / 43-48）；**≥48°C 降档、≥55°C 停充**；`has-global-batt-para` 存在（适用哪套未闭合）。
**【源码】快充策略参数**：`real_curr_max=17500`、`curr_monitor_current=17600`、`curr_monitor_time_s=110`、`buck_en_th=13000 2500`、`buck_dis_th=13000 3850`、`support_pps_100w=3`、`default_icl=50`、`ffc_temp_low/high=18/48`。
**【反汇编】mca_charger_thermal.ko**：注册名为 `battery` 的 cooling device（ops: get_max/get_cur/**set_cur_level**）；事件字符串 `"double85/memory_test remove thermal limit"`、`"wired thermal_removed"`、`"thermal software strategy exit"`；**不依赖 charger_partition → 无落盘路径**。
**【反汇编】mca_business_charger_comp.ko**：`debug_ctrl` 用 `"%s %d"`（**空格分隔**）解析，4 个键：`double85` / `remove_temp_limit` / `soc_limit`（2 参）/ `memory_test`；写入即调用 `charger_partition_write_*`（**持久化到 charger 分区**）。`property` 节点才是 `name=value` 格式。
**【实测】charger 分区**：1MiB，仅头部有数据（magic `0x20240725`、version 2），字段当前全 0 → 工厂/持久化机制**未被使用过**。

## 5. 两个「解除」开关（核心答复）
> 二者语义都是**移除/退出**有线充电热控策略，**不是提高阈值**。均**未在本会话实测写入**。

**A. 运行时开关（推荐用于任何实验）**
```
/sys/class/xm_power/charger/charger_thermal/wired_thermal_remove
查看：cat 该节点（当前=0）
写入：echo 1 > 该节点          # 解析格式 '%d'（推断，未实测）
语义：有线热控移除/软件策略退出；重启后自动恢复为 0（无分区写入）
```

**B. 持久化开关（不建议首用）**
```
/sys/class/xm_power/charger/charger_common/debug_ctrl
当前回显：double85 0 / remove_temp_limit 0 / soc_limit 0 0 / memory_test 0
写入：echo "remove_temp_limit 1" > 该节点   # 格式 "%s %d"（推断，未实测）
语义：同上"移除"；但会写 charger 分区 → 重启仍生效；复原需再写 0
```

## 6. 源码 ↔ 设备 核对结果（本次执行）
| 对象 | 结果 |
|---|---|
| `wired_thermal` | **150/150 完全一致** |
| `jeita_para`（本机表） | 结构一致；**10 处差异，全部为 vterm 低 10mV**（4530 vs 4540、4510 vs 4520、4500 vs 4510、4490 vs 4500 等） |
| `jeita_para_ffc` | 结构一致；4 处差异，同为 vterm −10mV（4560 vs 4570） |
| `jeita_para`（gbl 表） | 结构一致；9 处差异，同为 vterm −10mV |

结论：**源码可用于结构与语义参考；数值以设备实测为准**（差异极小、方向一致，疑为发布分支版本差）。
报告：`refs/SRC_vs_DEVICE.txt`、`refs/SRC_vs_DEVICE_diff_full.txt`

## 7. 未解问题（按优先级）
1. **[核心，待实验]** `wired_thermal_remove=1` 的真实效果：>41°C 时 50W 能否延续、能延续多久。
2. JEITA `max_current`(=4000) 与 CP 路径实测 11A 电池电流的关系未闭合（两套 JEITA 分工：buck vs CP）。
3. `mca_voter` 投票算法；wired_thermal 具体取哪列电流、在何电压条件下（buck 5V/9V、CP div*）。
4. `"max current duration too long"` 与 110s 监视窗口对持续高功率的影响（策略降级 vs 温度降档）。
5. 是否存在**运行时策略开口**：`mca_strategy_func_set_config`（business charger 已导入）、`/sys/class/xm_power/charger/strategy_pbb/*` 等未探索节点——可能在不去保护的前提下"温和调整"。
6. 屏幕状态相关性：trace 中两次功率骤降均伴随 `screen=1` 且一次仅 36°C —— 需 A/B 实验分离「亮屏因素」与「温度因素」。
7. dtbo/内核镜像路线（真正抬阈值）：BL 已解锁使其从"不可行"变为"可行但高风险"；需 AVB 处理与回滚设计，**未推进**。

## 8. 建议的下一步（均待批准）
**实验 A（首选，运行时、可回滚）**：电量 30–40%、灭屏静置、起始电池 ≤33°C → 记基线 5 分钟 → 写 `wired_thermal_remove=1` → 记录 10–15 分钟或至电池 45°C → `echo 0` 还原 → 对比 §4 基线。
- 安全红线（任一触发立即还原并停）：电池 ≥45°C / CP die ≥65°C / 接口 ≥48°C / 充电异常。
- 回滚：写 0；或重启（双保险）。验证：`cat` 节点 == 0。
- **不要**用 debug_ctrl 做首测（持久化）。

**分析 B（零写入）**：被动关联采样——mi_thermald cooling 状态 vs `wired_ctrl_limit`、屏幕状态、温度，全只读。
**分析 C（低风险）**：内核已开 `CONFIG_DYNAMIC_DEBUG_CORE`，可尝试挂 debugfs 开 mca 驱动动态日志（需一次挂载操作，待议）。

## 9. 更正清单（避免重蹈）
1. ❌"充电限流与 mi_thermald 完全无关" → 更正：mi_thermald 通过 cooling device（battery）参与投票；"停服务限制不变"的实验**不能**证伪该路径（停止不会清除已写入状态）。
2. ❌"wired_thermal 前几列是温度阈值(0.01°C)" → 更正：列名见源码注释（输入/充电电流×CP 倍率），非温度。
3. ❌"debug_ctrl 用 = 格式写入" → 更正：`%s %d` 空格格式；`name=value` 属于 `property` 节点。
4. ❌"BL 锁定" → 更正：已解锁（orange，见 §1）。
5. ❌"重启一定恢复" → 仅对开关 A 成立；开关 B（debug_ctrl）**持久化，重启不恢复**。

## 10. 状态与文件
- 当前开关：`wired_thermal_remove=0`、`wireless_thermal_remove=0`、`debug_ctrl` 全 0；`/data/vendor/thermal/config/` 空；`mi_thermald` running；USB 未接（放电中）。
- 产物目录 `/data/local/tmp/thermal_work/`：
  - `charge_trace.csv`（充电曲线）、`refs/`（源码 dtsi + 设备树 dump + 对比报告）、`scenes/`、`odm_out/`、`baa/`、`mod/`、`dyn/`、`*.analysis.ko`（6 个模块分析副本）、`PLAN.md`（已被本文档取代）
- 关键哈希（vendor 模块）：`mca_charger_thermal.ko 5db97c23…`、`mca_business_charger_comp.ko 83a2877f…`、`mca_strategy_buckchg.ko 7ce1fd7d…`、`charger_partition.ko 3e363ece…`
- 历史小事故（已复原，备查）：早期曾误写 `wifi_limit`/`torch_level` 两节点并随即还原为 0。

## 11. 风险提示
移除热控（无论 A/B）= 去掉电池的充电温度保护。收益是高温段可能维持更高功率；代价是更高的电池温度/老化加速与安全余量下降。任何实验需有人看护、可随时断电。修改 dtbo/内核=变砖/OTA 冲突风险，不在当前计划内。

## 12. 复现命令（只读）
```
cat /proc/device-tree/soc/mca_buckchg_jeita/jeita_para
cat /proc/device-tree/soc/mca_charger_thermal/wired_thermal | od -An -tx1 -v
cat /sys/class/xm_power/charger/charger_common/debug_ctrl
cat /sys/class/xm_power/charger/charger_thermal/wired_thermal_remove
# 源码：https://raw.githubusercontent.com/MiCode/kernel_devicetree/667482462e15458b602a2688a94efd47a5010141/qcom/pudding-charger-common.dtsi
```
