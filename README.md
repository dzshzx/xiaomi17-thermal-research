# Xiaomi 17（pudding）温控研究

在 Xiaomi 17 上对 **充电温控** 与 **日常 CPU/GPU 降频** 两条链路的侦察记录、受控实验与可回滚工具。

| 项 | 值 |
|---|---|
| 设备 | Xiaomi 17（device `pudding`，SoC SM8850 `canoe`） |
| 系统 | Android 16，build `pudding:16/OS4.0.0.32.XPCCN:user` |
| 内核 | 6.12.69-android16-6-4k（GKI，充电链路全部为可加载模块） |
| Root | KernelSU（LKM 模式）；BL 实际已解锁（`/proc/bootconfig` = orange） |
| 记录时间 | 2026-10-03 ~ 2026-10-05（设备本地时间） |
| 交付物 | `module/v2/` — KernelSU 模块 **v2.0.0**（运行 + 充电双曲线温控 + WebUI + 双软件保险丝），已装机运行；见 [Releases](../../releases/latest) |

## 结论摘要

### 充电侧（已完成，实验实证）

1. 充电功率被压低不是故障，而是设计内的多层温控：JEITA 分档（本机 38/43/48/55°C）+ `mca_charger_thermal` 的 15 档限流表（经 cooling device 34 投票）+ 亮屏策略档。
2. 厂商在内核暴露了官方产线测试开关 `wired_thermal_remove`：置 1 = **撤销**该驱动全部 10 路热控投票（不是提高阈值），无落盘路径、重启归零。
3. 实验 A：置位后充电在 40.0→45.1°C 全程维持满功率（-7.3→-9.6A），平稳跨过基线崩落点 41.4°C，热策略两次升档请求被完全撤销；45.1°C 红线自动还原。
4. 实验 D/E：重负载下 CP die 是上升最快的约束（63.5→85.0°C / 32 秒）；85°C ≈ 系统自身容限（实测系统也会瞬触 84.5°C 后压流）。常规充电 die 峰值 77°C，不会误触。
5. 由此定稿模块 v1.0.0：开机置位 + 双保险丝（电池 48.0°C、CP die 85.0°C）+ 自动重新武装 + 卸载还原。

### 日常侧（已完成，机制全解）

1. **不存在隐藏的固定上限**——所谓「2112 源头」是移动靶。策略本体是明文：`/data/vendor/thermal/decrypt.txt`
   即当前场景的解密策略表，源头是加密的 `/odm/etc/thermal-*.conf`。详见 `docs/daily-thermal.md`。
2. 因果链已闭合、表→实测 9/9 逐点命中：物理传感器 → 五方位体感（取最大）→ SS 表查表 → `cpu_limits` → freq_qos MAX → `scaling_max_freq`。
   `scaling_max_freq = min(所有 FREQ_QOS_MAX 请求)`，持有者至少四类（mi_thermald 主动 / PERFLOCKSD / 冷却设备 / Scene）。
3. **性能台阶主要来自「场景」而非温度**：同一 CPU 在 normal 下天花板 2745600，navigation 1900800，class0 1670400。
   场景由 `sconfig` 控制，实测写入 1 秒内生效；126 个索引中仅 22 个有效，normal 已是常规场景里天花板最高者，唯一突破者是 `nolimits`。
4. 全热控面端到端验证：17 场景表 + 1.1MB `thermal.dump`，1427 样本，无状态查表 96.99%，`
   `clr` 为迟滞阈值时 99.86%；GPU 链路 98.4~100%。
5. 由此定稿模块 v2.0.0 的**替代式**运行曲线：写 `cpu_nolimit_temp` 豁免原厂 SS 表，
   再由模块通过 `cpu-cluster0`/`cpu-cluster1` 自施曲线，实测 p0 3628800 / p6 4608000（原厂 2745600 / 2438400）。

## 目录

```
README.md                总览与结论
MANIFEST.md              归档清单：文件映射、排除项、环境版本
docs/
  charging-thermal.md    充电温控机制、数值表、开关语义、基线曲线
  daily-thermal.md       日常 CPU/GPU 降频侦察（进行中）
  experiments.md         实验方法学 + A/D/E 三组受控实验汇总
  source-analysis.md     开源源码可反证范围、冷却设备映射、2112 约束溯源（2026-10-05）
  mithermald-analysis.md mi_thermald 二进制分析：符号恢复、趋势/预测算法、QoS 决策链
  cloud-control.md       Xiaomi 云控机制：云控位、下发/上报端点、场景决策表、与本机状态
  scenario-switching.md  场景切换链路运行时验证（含一处重要更正）+ 组号语义
  scenario-ids.md        场景 id 空间、processors 编号、监听器哨兵值语义
  thermal-verify.md      全热控面端到端验证（17 场景 × 1427 样本，99.86%）
  qos-consumer.md        QoS 等级的消费者追踪（结论：广播但无订阅者）
  charging-voter.md      充电侧投票聚合（Min/Max/Set_Or/Set_And）+ W_TL 10列=votable
  scenario-matrix.md     179 条场景决策空间全表 + 31 个永不生效的场景
  archive/               过程文档原文（PLAN / HANDOFF / C1 侦察笔记 / 日常侦察 / MT 会话）
module/                  KernelSU 模块 v1.0.0 源码、构建脚本、发行 zip
experiments/
  expA/ expD/ expE/      各实验的 CSV 采样、日志、投票快照、结果报告
scripts/                 采集/实验/监视脚本（boot/ 下另有开机采集脚本与装机配置快照）
data/                    基线充电曲线、过夜监视日志等原始样本
references/
  kernel-source/         官方设备树源码副本（pudding-charger-common.dtsi）
  *.txt / *.hex          源码↔设备逐项核对报告、JEITA 参数、wired_thermal 设备 dump
  disassembly/           vendor 内核模块与 mi_thermald 的分析副本
  baa/ scene-config/     电池规格与场景配置（BAA JSON、明文场景表）
```

## 复现要点（只读）

```
cat /proc/device-tree/soc/mca_buckchg_jeita/jeita_para
cat /proc/device-tree/soc/mca_charger_thermal/wired_thermal | od -An -tx1 -v
cat /sys/class/xm_power/charger/charger_common/debug_ctrl
cat /sys/class/xm_power/charger/charger_thermal/wired_thermal_remove
# 运行时开关（可回滚）：echo 1 > .../wired_thermal_remove   → 重启自动归零
# 持久化开关（写 charger 分区，慎用）：echo "remove_temp_limit 1" > .../charger_common/debug_ctrl
```

源码参考：`MiCode/kernel_devicetree` @ `popsicle-w-oss` commit `667482462e15458b602a2688a94efd47a5010141`，文件 `qcom/pudding-charger-common.dtsi`（副本见 `references/kernel-source/`）。

## 安全声明

移除充电温控 = **去掉电池的充电温度保护**，属于用电池寿命换充电速度。本仓库的开关与模块都设计为可回滚（运行时写 0 / 重启 / 卸载），但软件保险丝是兜底而非安全保证。任何复现都应在可看护、可随时断电的场景中进行；`debug_ctrl` 路径会持久化到 charger 分区，不建议作为首次测试手段。

## 模块发布

- 最新版本与刷入包见 [Releases](../../releases/latest)；更新日志见 `CHANGELOG.md`。
- 发布流程见 `docs/release-flow.md`，一键脚本 `scripts/release.sh`。
- 模块源码 `module/v2/`（守护 `run.sh` + 调参 `ctl.sh` + KernelSU WebUI `webroot/index.html`）。
