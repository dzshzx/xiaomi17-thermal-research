# Xiaomi 17（pudding）温控研究

在 Xiaomi 17 上对 **充电温控** 与 **日常 CPU/GPU 降频** 两条链路的侦察记录、受控实验与可回滚工具。

| 项 | 值 |
|---|---|
| 设备 | Xiaomi 17（device `pudding`，SoC SM8850 `canoe`） |
| 系统 | Android 16，build `pudding:16/OS4.0.0.32.XPCCN:user` |
| 内核 | 6.12.69-android16-6-4k（GKI，充电链路全部为可加载模块） |
| Root | KernelSU（LKM 模式）；BL 实际已解锁（`/proc/bootconfig` = orange） |
| 记录时间 | 2026-10-03 ~ 2026-10-05（设备本地时间） |
| 交付物 | `module/v2/` — KernelSU 模块 **v2.0.7**，已装机运行；见 [Releases](../../releases/latest) |

**从这里开始**：[`docs/README.md`](docs/README.md) 是文档索引，标注了每篇的状态（已结案 / 部分未解）与建议阅读顺序。

---

## 模块能力（v2.0.7）

| 能力 | 说明 |
|---|---|
| **运行侧频率曲线** | 体感温度 → CPU 上限。采用**替代式**：写 `cpu_nolimit_temp` 豁免原厂 SS 表，再由模块自施曲线 |
| **双簇独立可选** | 性能核（CPU 0-5，28 档）与 Prime 核（CPU 6-7，29 档）各自设定；Prime 可选「跟随性能核同档位」 |
| **充电侧电流曲线** | 电池温度 → 电流上限。用 votable `force_val` 覆盖选举，自动钳位到适配器能力 |
| **独立 boost 开关** | 关闭后 Prime 核最高两档（4.6G / 4.512G）不可用，上限降至 4.3968G；**不属于曲线** |
| **双软件保险丝** | 电池 48.0°C / CP die 85.0°C，触发即同时撤销曲线并恢复充电原厂；自动重新武装 |
| **KernelSU WebUI** | 状态查看、曲线编辑、开关；**不开端口**，仅本机可用 |
| 配置热重载 | 改 `config.conf` 后 2 秒内生效，无需重启 |

> 设的是**上限**不是**定频**：CPU 仍在该值以下自动调频，空闲照常降频省电。
> 本模块**不做超频**——只解除厂商的*温度*限频，所有写入值均来自驱动自身的频率表。

---

## 结论摘要

### 充电侧（已完成，实验实证）

1. 充电功率被压低不是故障，而是设计内的多层温控：JEITA 分档（本机 38/43/48/55°C）+ `mca_charger_thermal` 的 15 档限流表（经 cooling device 投票）+ 亮屏策略档。
2. 厂商在内核暴露了官方产线测试开关 `wired_thermal_remove`：置 1 = **撤销**该驱动全部 10 路热控投票（不是提高阈值），无落盘路径、重启归零。
3. 实验 A：置位后充电在 40.0→45.1°C 全程维持满功率（-7.3→-9.6A），平稳跨过基线崩落点 41.4°C。实验 D/E：重负载下 CP die 是上升最快的约束（63.5→85.0°C / 32 秒）。
4. **投票聚合机制**：debugfs 台账 `/dev/<随机>/<随机>/business-votable/`，四种选举类型（Min×36 / Max×3 / Set_Or×6 / Set_And×3），`en=0` 完全排除。
   `wired_thermal` 的 10 列 = 10 个同名 votable，不需"选列"。
   ⚠️ **路径每次开机随机化**，必须动态发现（见 `docs/charging-voter.md`）。

### 日常侧（已完成，机制全解）

1. **不存在隐藏的固定上限**：`scaling_max_freq` 是 `min(FREQ_QOS_MAX)` 聚合下的动态结果。策略本体是明文：`/data/vendor/thermal/decrypt.txt`（当前场景的解密策略表），源头是加密的 `/odm/etc/thermal-*.conf`。
2. 因果链已闭合：物理传感器 → 五方位体感（取最大）→ SS 表查表 → `cpu_limits` → `min(FREQ_QOS_MAX)` → `scaling_max_freq`。
   持有者至少四类：mi_thermald（主动）/ PERFLOCKSD / 冷却设备 / Scene。
3. **性能台阶主要来自「场景」而非温度**：同一 CPU 在 normal 下天花板 2745600，navigation 1900800，class0 1670400。
   场景由 `sconfig` 控制（写入 1 秒内生效）；126 个索引中仅 22 个有效，normal 已是常规场景里最高者，唯一突破者是 `nolimits`。
4. 全热控面端到端验证：17 场景表 + 1.1MB `thermal.dump`，1427 样本，无状态查表 96.99%，`clr` 作迟滞阈值时 99.86%；GPU 链路 98.4~100%。
5. **`clr` 是迟滞阈值**（trig 升档门槛 / clr 跌回门槛）。`algo_type=ss` 的 target 是频率，`monitor` 的是冷却设备档位。
6. 由 2 + 3 定稿模块的**替代式**运行曲线，实测 **p0 3628800 / p6 4608000**（原厂 2745600 / 2438400）。

### 硬件规格

| 簇 | 核心 | 可用核心 | 标称最高 | 硬件上限 |
|---|---|---|---|---|
| policy0 | Performance | CPU 0-5（6 核） | — | 3628800（3.63 GHz） |
| policy6 | Prime | CPU 6-7（2 核） | — | **4608000（4.6 GHz）** |

Prime 核的 `4608000` / `4512000` 是**驱动原生档位**，只是被归类在 `scaling_boost_frequencies`，
故不出现在常规 available 列表；需 boost 开关启用才可使用。

---

## 目录

```
README.md                本文件：总览、模块能力、结论摘要
CHANGELOG.md             模块版本更新日志（面向发布）
MANIFEST.md              归档清单：文件映射、排除项、环境记录
docs/
  README.md              ★ 文档索引：状态标注 + 建议阅读顺序
  charging-thermal.md    充电温控机制、数值表、开关语义、基线曲线
  charging-voter.md      充电侧投票聚合 + wired_thermal 10 列映射
  daily-thermal.md       日常降频：机制、启动采集、多持有者模型
  source-analysis.md     开源源码可反证范围、freq_qos 结构、冷却设备映射
  mithermald-analysis.md mi_thermald 二进制：符号恢复、趋势算法、QoS 决策链
  qos-consumer.md        QoS 值广播与消费链；等级恒 0 的根因（phase1 依赖缺失节点）
  scenario-switching.md  场景切换链路运行时验证（含一处重要更正）
  scenario-ids.md        场景 id 空间、processors 编号、监听器哨兵值语义
  scenario-matrix.md     179 条场景决策空间全表 + 31 个永不生效的场景
  thermal-verify.md      全热控面端到端验证（17 场景 × 1427 样本）
  mca-events.md          mca 事件总线路由表（block/val）
  cloud-control.md       Xiaomi 云控机制：云控位、端点、场景决策表
  module-v2.md           ★ 模块 v2 设计与实现（含重启后发现的三类编号）
  release-flow.md        发布流程与 CI
  experiments.md         实验方法学 + A/D/E 三组受控实验汇总
  archive/               过程文档原文（PLAN / HANDOFF / 侦察笔记 / MT 会话）
module/
  v2/                    ★ 当前模块源码（守护 run.sh / 调参 ctl.sh / WebUI / 标定表）
  *.sh, module.prop …    v1.0.0 源码（历史，功能已由 v2 完全取代）
experiments/
  expA/ expD/ expE/      各实验的 CSV 采样、日志、投票快照、结果报告
ci/
  release.yml            GitHub Actions 自动发布（模板；同内容见 .github/workflows/）
scripts/                 采集 / 实验 / 监视 / 发布 / 打包脚本
data/                    原始样本：基线曲线、启动采集、热控配置、场景表、云控数据
  boot-verify/           开机自启验证证据（两次重启，含发现的缺陷）
db/                      PowerKeeper 相关 sqlite 副本（云控查证期间取回）
references/
  kernel-source/         官方设备树源码副本（pudding-charger-common.dtsi）
  disassembly/           vendor 内核模块与 mi_thermald 的分析副本
  baa/ scene-config/     电池规格与场景配置
```

> 构建产物（模块 zip）**不入库**，以 [GitHub Releases](../../releases) 为唯一分发源。
> 重新生成用 `python3 scripts/build_module_zip.py`。

---

## 复现要点（只读）

```
cat /proc/device-tree/soc/mca_buckchg_jeita/jeita_para
cat /proc/device-tree/soc/mca_charger_thermal/wired_thermal | od -An -tx1 -v
cat /sys/class/xm_power/charger/charger_common/debug_ctrl
cat /sys/class/xm_power/charger/charger_thermal/wired_thermal_remove
# 运行时开关（可回滚）：echo 1 > .../wired_thermal_remove   → 重启自动归零
# 持久化开关（写 charger 分区，慎用）：echo "remove_temp_limit 1" > .../charger_common/debug_ctrl
```

源码参考：`MiCode/kernel_devicetree` @ `popsicle-w-oss` commit `667482462e15458b602a2688a94efd47a5010141`，
文件 `qcom/pudding-charger-common.dtsi`（副本见 `references/kernel-source/`）。

---

## 安全声明

移除充电温控 = **去掉电池的充电温度保护**，属于用电池寿命换充电速度。本仓库的开关与模块都设计为可回滚（运行时写 0 / 重启 / 卸载），但软件保险丝是兜底而非安全保证。任何复现都应在可看护、可随时断电的场景中进行；`debug_ctrl` 路径会持久化到 charger 分区，不建议作为首次测试手段。

模块涉及的三个内核节点（`cpu_nolimit_temp`、`wired_thermal_remove`、`cpufreq/boost`）**重启后都会归零**，
由守护重新置位；卸载时 `uninstall.sh` 会主动还原。

---

## 模块发布

- 最新版本与刷入包见 [Releases](../../releases/latest)；更新日志见 `CHANGELOG.md`。
- 发布流程见 `docs/release-flow.md`，一键脚本 `scripts/release.sh`（幂等，与 CI 等价）。
- 模块源码 `module/v2/`（守护 `run.sh` + 调参 `ctl.sh` + KernelSU WebUI `webroot/index.html` + 标定表 `freq_table.conf`）。
- **纪律**：改动先在设备上验证 → 经用户确认 → 才升版本号发版。多个小改动攒成一次发版。
