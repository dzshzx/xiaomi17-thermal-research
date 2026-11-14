# 文档索引

模块、发布入口核对日期：2026-11-06；现场复核与知识收尾：2026-10-20（UTC+08:00）；其他研究结论沿用各专题原记录日期。项目交付状态见根README；候选验收见[safety-audit.md](safety-audit.md)，LMH机制见[lmh-mechanism.md](lmh-mechanism.md)。

## 阅读规则

- “当前结论速览”是现行入口。研究正文保留推理演进，历史段不能脱离日期当作当前行为。
- 状态与结论按代码、运行证据和测试范围裁决；离线回放与真实硬件验收分别记录。
- 工作区、正式Release、安装候选分别核验，不因版本名相同就合并状态。

## 主题目录

| 文档 | 状态 | 内容 |
|---|---|---|
| [module-v2.md](module-v2.md) | 当前实现 | 配置单位、运行/充电/GPU、配置层与芯片降频温度及桥接约定；标定说明（开发记录见archive） |
| [module-v2-webui.md](module-v2-webui.md) | 当前实现（module-v2分篇） | WebUI与ctl.sh的snapshot/apply/defaults读写约定、生效判定、页面分层与预设规则 |
| [safety-audit.md](safety-audit.md) | v3.0.0已发布，部分开放项 | 候选标识、验收矩阵和工程开放项的权威清单；2026-10-20现场复核新增第10项，v3.0.0发布验收见同名一节 |
| [safety-audit-issue1.md](safety-audit-issue1.md) | 历史整改记录（safety-audit分篇） | issue #1七轮复审（v2.0.11–v2.0.12）的逐项修复与回归；矩阵与开放项仍在safety-audit |
| [daemon-v3.md](daemon-v3.md) | v3.0.0已发布（2026-11-06） | 守护改 Go 静态二进制 xtcd：用户决定、进程模型、接口边界、相对 v2 的行为变化、对拍与构建发布、真机验收清单 |
| [daemon-overhead.md](daemon-overhead.md) | v2时期优化记录（v3.0.0起守护改Go） | 读取/校验优化、真实守护CPU与跨周期观察；2026-10-20复核剩余开销来自子进程，第二轮去掉每轮子进程并原地部署（守护CPU占用明显下降），能量收益仍待对照 |
| [nekobox-wakelock.md](nekobox-wakelock.md) | 2026-10-20复查选项已关闭 | 安装包/选定设置键/系统锁互证、重载条件和待机对照边界；连接可靠性未测 |
| [control-map.md](control-map.md) | 当前判读 | 区分模块请求、最终策略、固件上报与测频 |
| [module-runtime-observation.md](module-runtime-observation.md) | 日期化观察与控制路径 | MSM/SCMI及UI提示、GPU共享节点、48°C门控回放、真机跨越与接管可行性 |
| [community-research.md](community-research.md) | 社区原始项目对照 | 充电自定义门控目标、温控表/Perf/帧感知调度及跨机型边界；S11为用户提供的第三方温控模块静态分析 |
| [strategy-engineering.md](strategy-engineering.md) | 离线工程原型 | BAA有限许可边界、本机编解码、GPU/Perf最小配置候选与回归 |
| [release-flow.md](release-flow.md) | 当前流程 | 先验收和用户确认，再发布；本地脚本与CI的真实边界 |
| [repo-checks.md](repo-checks.md) | 检查说明 | 3项守卫与离线回归范围 |
| [lmh-mechanism.md](lmh-mechanism.md) | 研究进行中（速览与分篇索引） | PLM两路汇总、DVFS窗口及LEVEL_GET已分析；真机确认稳态温度随dynTj平移、上报之外的实际时钟降低、dynTj经mi_thermald传播、95–105°C放松收益、cpu-hw-trip保持方式、删段持有dynTj与-13来源；LLM硬件控制律待解 |
| [lmh-firmware-static.md](lmh-firmware-static.md) | LMH分篇：固件静态 | PDP/CPUCP侦察、dynTj到OL阈值路径、配置库、LLM -> PLM -> SCMI通知、TSENS映射与CL5时序、来源3分发表、LIMITS_SET运行时基线 |
| [lmh-plm-window.md](lmh-plm-window.md) | LMH分篇：PLM与窗口 | DVFS档位窗口与来源6状态机、上报限值R与直接执行目标T、LEVEL_GET读回及离线回放 |
| [lmh-device-trials.md](lmh-device-trials.md) | LMH分篇：2026-10-07真机 | 负载阶梯与固定频率、热阈值放松与dynTj传播、cpu-hw-trip保持、配置层持有dynTj与-13来源 |
| [lmh-hardware-limit.md](lmh-hardware-limit.md) | 历史分析 | 早期限频归因的证据与演进；当前机制见lmh-mechanism |
| [gpu-thermal.md](gpu-thermal.md) | 机制与样本 | 两类cdev、18档标定；模块含可选GPU曲线（默认关闭） |
| [charge-highload.md](charge-highload.md) | 历史问题与来源解耦 | tdie按来源解耦；详细真机验收见safety-audit |
| [power-limit.md](power-limit.md) | 负载样本 | 功耗/内部热点/限值共同变化；原因判定按证据层级 |
| [cp-thermal-limit.md](cp-thermal-limit.md) | 策略参数证据 | 策略die_temp_max=125°C；与芯片物理边界及用户阈值分开 |
| [daily-thermal.md](daily-thermal.md) | ROM策略验证 | 体感公式、SS查表与多QoS客户；固件部分另见LMH专题 |
| [daily-thermal-scenes.md](daily-thermal-scenes.md) | ROM策略验证（daily-thermal分篇） | 场景索引与映射表、sconfig手动切换场景、126个索引的实测天花板 |
| [source-analysis.md](source-analysis.md) | 源码证据 | 公开vendor/ACK源码与专有组件范围 |
| [mithermald-analysis.md](mithermald-analysis.md) | 二进制分析 | 趋势、预测、QoS等级及使用条件 |
| [qos-consumer.md](qos-consumer.md) | 样本结论 | 4个消费者；本机记录中phase1依赖缺失，QoS等级为0 |
| [charging-thermal.md](charging-thermal.md) | 实验与机制 | 充电层级、wired_thermal_remove与受控实验 |
| [charging-voter.md](charging-voter.md) | 投票机制 | 四种聚合类型、10路投票与动态台账路径 |
| [scenario-switching.md](scenario-switching.md) | 样本验证 | PowerKeeper经sconfig切换场景 |
| [scenario-ids.md](scenario-ids.md) | 部分未解 | 场景id/哨兵值；部分状态取值域待穷尽 |
| [scenario-matrix.md](scenario-matrix.md) | 离线复算 | 179条决策记录及可达场景分析 |
| [thermal-verify.md](thermal-verify.md) | ROM样本验证 | 17场景、1427样本的表到输出比对与迟滞 |
| [mca-events.md](mca-events.md) | 路由表 | 事件block/val与消费路径 |
| [cloud-control.md](cloud-control.md) | 部分未解 | 本机温控配置来自ROM，10-07温控云模块为空；Joyose明文云配置含按场景CPU上下限 |
| [scene-coexistence.md](scene-coexistence.md) | 历史取证与共存边界 | CPU请求会叠加；历史关闭/重启记录及boost残留 |
| [experiments.md](experiments.md) | 方法与历史 | A/D/E受控实验范围及原始证据 |

[archive/](archive/)保留早期计划、交接和侦察原文，用于查实验来源；它不是部署操作入口。

## 建议顺序

- 模块：README -> safety-audit -> module-v2 -> release-flow。
- 限频归因：control-map -> daily-thermal / gpu-thermal -> lmh-mechanism。
- 充电：charging-thermal -> charging-voter -> experiments。
- 研究证据：[data/README.md](../data/README.md)、[MANIFEST.md](../MANIFEST.md)。
- 工具与副作用：[scripts/README.md](../scripts/README.md)。

## 知识与清场

线上发布与部署身份见[v3.0.8凭证](../data/releases/v3.0.8/README.md)（v3.0.7见[v3.0.7凭证](../data/releases/v3.0.7/README.md)，v3.0.6见[v3.0.6凭证](../data/releases/v3.0.6/README.md)，v3.0.5见[v3.0.5凭证](../data/releases/v3.0.5/README.md)，v3.0.3见[v3.0.3凭证](../data/releases/v3.0.3/README.md)，v3.0.2见[v3.0.2凭证](../data/releases/v3.0.2/README.md)，v3.0.0见[v3.0.0凭证](../data/releases/v3.0.0/README.md)）；上一版v2.0.14的发布与原子部署见[v2.0.14凭证](../data/releases/v2.0.14/README.md)。本轮[2026-10-12知识收尾](../data/knowledge-closeout/20261012-v2.0.14/README.md)记录代码/运行/文档/规则/记忆/工作区状态，以及完整汇报后获批执行的两处副本清场结果。旧版发布与收尾是历史证据，不代替当前状态；原始研究输入和复核现场保留，采样是否运行需实时查证。
