# 文档索引

本目录是研究记录。这些文档按**会话顺序追加**写成（研究过程中的认知演进被完整保留），
因此**同一篇里可能既有早期结论也有后续更正**。

**多层文档**（同一篇里既有早期结论也有后续更正）顶部都有一段 **「当前结论速览」**，
那是唯一权威的入口；其后的正文是推理与原始证据，**保留不改**，以便追溯"当初为什么这么判断"。

哪些篇有多层：`qos-consumer`、`scenario-switching`、`scenario-ids`、`daily-thermal`、
`source-analysis`、`mithermald-analysis`、`charging-voter`、`cloud-control`、`thermal-verify`（共 9 篇）。

其余各篇为单层结构（结论一次成型），可直接从头读。

---

## 状态总览

| 文档 | 状态 | 一句话结论 |
|---|---|---|
| [charging-thermal.md](charging-thermal.md) | 已结案 | 充电限流是多层温控；`wired_thermal_remove=1` 撤销全部 10 路投票 |
| [charging-voter.md](charging-voter.md) | 已结案 | 投票聚合四种选举类型；`wired_thermal` 10 列 = 10 个 votable；**路径每次开机随机化** |
| [daily-thermal.md](daily-thermal.md) | 已结案 | 不存在固定上限；`min(FREQ_QOS_MAX)` 多持有者模型 |
| [source-analysis.md](source-analysis.md) | 已结案 | 开源边界；freq_qos 结构与冷却设备映射公式 |
| [mithermald-analysis.md](mithermald-analysis.md) | 已结案 | 趋势算法、QoS 决策链、`qos_level` 语义 = 限流强度 |
| [qos-consumer.md](qos-consumer.md) | 已结案 | 值被 4 个模块消费；等级恒 0 的根因是 phase1 依赖缺失节点 |
| [scenario-switching.md](scenario-switching.md) | 已结案 | 自动场景切换正常（此前判断有误）；通道是 `sconfig` |
| [scenario-ids.md](scenario-ids.md) | 部分未解 | id 空间与哨兵值已解；`TopActivity` 等取值域未穷尽 |
| [scenario-matrix.md](scenario-matrix.md) | 已结案 | 179 条决策空间全表；31 个 id 永不生效 |
| [thermal-verify.md](thermal-verify.md) | 已结案 | 全热控面 99.86% 吻合；`clr` 是迟滞阈值 |
| [mca-events.md](mca-events.md) | 已结案 | mca 事件总线 (block, val) 路由表 |
| [cloud-control.md](cloud-control.md) | 部分未解 | 云控位与端点已解；`CLOUD_DIRECT_CTRL_MODE` 未解 |
| [power-limit.md](power-limit.md) | 已结案 | 重载功耗 13.6W→6.3W 是**热饱和**：CPU 由 LMH 限、GPU 由 kgsl 自限，模块已把频率提到工厂 2.6~3 倍 |
| [cp-thermal-limit.md](cp-thermal-limit.md) | 已结案 | **充电泵 die 温度上限 = 125°C**（DT `die_temp_max`，代码默认同）；模块 `TDIE_FUSE` 上限 1250 |
| [control-map.md](control-map.md) | 索引文档 | **控制方关系图**：CPU 上限/充电电流/保险丝/场景/LMH 谁管什么，含判读口诀 |
| [charge-highload.md](charge-highload.md) | 待修 | 充电+满载时 CPU 掉到 1.3~1.7GHz：主因是模块 tdie 保险丝连带撤销 CPU 曲线 + re-arm 门槛在充电时不可达 |
| [lmh-hardware-limit.md](lmh-hardware-limit.md) | 已结案 | LMH 是**硬件功率护栏**（负载/电流驱动，非温度；无法软件关闭）；更正了 Scene 的错误归因 |
| [scene-coexistence.md](scene-coexistence.md) | 边界文档 | HP 档=动态：档位跟电源状态走（熄屏→powersave），负载下 p6 上限被反复收紧；模块 CPU 侧未参与 |
| [gpu-thermal.md](gpu-thermal.md) | 阶段 2 侦察 | GPU 上限=冷却设备档位；原厂 35C 起压到 826MHz；场景层可钉死 461MHz |
| [module-v2.md](module-v2.md) | 实现文档 | 模块设计、曲线语义（含 GPU 可选曲线）、标定表、重启须重新发现的编号 |
| [release-flow.md](release-flow.md) | 流程文档 | 发布流程、CI、产物策略 |
| [repo-checks.md](repo-checks.md) | 流程文档 | 仓库守卫检查项与判据 |
| [experiments.md](experiments.md) | 方法学 | 实验方法 + A/D/E 三组受控实验 |
| [archive/](archive/) | 原文 | 过程文档原文（仅 emoji 换为文字） |

---

## 建议阅读顺序

### 只想了解结论
`README.md`（仓库根）→ 本文件的「状态总览」。

### 想用/改模块
[module-v2.md](module-v2.md) → [release-flow.md](release-flow.md) → 仓库根的 `CHANGELOG.md`

### 想理解「为什么手机降频」
1. [daily-thermal.md](daily-thermal.md) — 现象与多持有者模型
2. [source-analysis.md](source-analysis.md) — 开源可反证的范围
3. [mithermald-analysis.md](mithermald-analysis.md) — 决策主体 mi_thermald
4. [thermal-verify.md](thermal-verify.md) — 端到端数值验证
5. [scenario-switching.md](scenario-switching.md) + [scenario-ids.md](scenario-ids.md) — 场景维度

### 想理解充电温控
1. [charging-thermal.md](charging-thermal.md) — 机制与开关语义
2. [charging-voter.md](charging-voter.md) — 投票聚合底层
3. [experiments.md](experiments.md) — 支撑的受控实验

### 想理解场景/云控
[scenario-switching.md](scenario-switching.md) → [scenario-ids.md](scenario-ids.md) →
[scenario-matrix.md](scenario-matrix.md) → [cloud-control.md](cloud-control.md)

---

## 专题速查

**「哪些节点重启后会变」** —— 这是踩过坑的地方，见 [module-v2.md](module-v2.md) §2c：

| 项目 | 变化方式 | 解析方式 |
|---|---|---|
| 冷却设备编号 | `32/33` → `30/31` → `31/33` … | 按 `type` = `cpu-cluster0/1` |
| 温度传感器 | `quiet_therm` = zone81 / zone82 … | 按 `type` 名称 |
| **充电投票台账路径** | `/dev/ksm_wnuw/ngn_fsjb` → `/dev/kziymrmw/nujxhwkc` → `/dev/xcdqacew/wdlbracn` | **glob `/dev/*/*/business-votable/curr_max`** |

**「各篇内容的演进」** —— 多层文档的中段可能含**已被顶部速览取代**的结论。
正文一律保留不改，以便追溯推理过程；判断当前结论只看速览。

两处影响较大的演进（细节见对应正文）：

- **场景切换通道**：`foreground_app_name` 只用于写日志，实际切换通道是 `sconfig`（见 `scenario-switching.md`）。
- **QoS 消费链**：等级被 4 个 mca 模块按温度消费；但计算环节依赖的 alpha 节点不存在，等级恒 0（见 `qos-consumer.md`）。
---

## 约定

- **不改写历史**：已发布的分析结论若被推翻，**追加更正段**而非删除原文——这样"当初为什么这么判断"仍有据可查。
- **顶部速览是唯一权威**：正文中较早的段落可能已被后续段落更正。
- 数据类内容放 `data/`，原始样本与配置快照不在此目录。
