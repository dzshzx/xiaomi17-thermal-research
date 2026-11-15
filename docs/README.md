# 文档索引

当前模块版本见`module/v3/module.prop`；候选验收见[safety-audit.md](safety-audit.md)，LMH机制见[lmh-mechanism.md](lmh-mechanism.md)。

## 阅读规则

- “当前结论速览”是现行入口。研究正文保留推理演进，历史段不能脱离日期当作当前行为。
- 状态与结论按代码、运行证据和测试范围裁决；离线回放与真实硬件验收分别记录。
- 工作区、正式Release、安装候选分别核验，不因版本名相同就合并状态。

## 主题目录

| 文档 | 状态 | 内容 |
|---|---|---|
| [module-v2.md](module-v2.md) | 当前实现 | 配置单位、运行/充电/GPU、配置层与芯片降频温度及桥接约定 |
| [module-v2-webui.md](module-v2-webui.md) | 当前实现 | WebUI与ctl.sh的snapshot/apply/defaults读写约定、生效判定、页面结构与预设规则 |
| [safety-audit.md](safety-audit.md) | 部分开放项 | 工程开放项的唯一清单、发布验收的范围与真机事实 |
| [daemon-v3.md](daemon-v3.md) | 当前实现（方案与决定） | 守护 Go 二进制 xtcd 的用户决定、相对 v2 的行为变化与依据、非等价之处、真机验收清单 |
| [daemon-overhead.md](daemon-overhead.md) | 测量口径 | 守护开销的测量口径、电量对照前提与设备上的坑；v2 优化数字在 data/daemon-overhead/ |
| [nekobox-wakelock.md](nekobox-wakelock.md) | 2026-10-20复查选项已关闭 | 安装包/选定设置键/系统锁互证、重载条件和待机对照边界；连接可靠性未测 |
| [control-map.md](control-map.md) | 当前判读 | 区分模块请求、最终策略、固件上报与测频 |
| [module-runtime-observation.md](module-runtime-observation.md) | 日期化观察与控制路径 | MSM/SCMI及UI提示、GPU共享节点、48°C门控回放、真机跨越与接管可行性 |
| [community-research.md](community-research.md) | 社区原始项目对照 | 充电目标B边界、各社区项目的可复用点与本机边界；S11为用户提供的第三方温控模块 |
| [strategy-engineering.md](strategy-engineering.md) | 离线工程原型 | BAA有限许可边界、本机编解码、GPU/Perf最小配置候选与回归 |
| [release-flow.md](release-flow.md) | 当前流程 | 先验收和用户确认，再发布；本地脚本与CI的真实边界 |
| [repo-checks.md](repo-checks.md) | 检查说明 | 3项守卫与离线回归范围 |
| [lmh-mechanism.md](lmh-mechanism.md) | 研究进行中（速览与分篇索引） | LMH 上报链、执行链与触发条件的总览；LLM硬件控制律待解 |
| [lmh-firmware-static.md](lmh-firmware-static.md) | LMH分篇：固件静态 | PDP/CPUCP侦察、dynTj到OL阈值路径、配置库、LLM -> PLM -> SCMI通知、TSENS映射与CL5时序、来源3分发表、LIMITS_SET运行时基线 |
| [lmh-plm-window.md](lmh-plm-window.md) | LMH分篇：PLM与窗口 | DVFS档位窗口与来源6状态机、上报限值R与直接执行目标T、LEVEL_GET读回及离线回放 |
| [lmh-device-trials.md](lmh-device-trials.md) | LMH分篇：真机对照 | 负载阶梯与固定频率、热阈值放松与dynTj传播、cpu-hw-trip保持、配置层持有dynTj与-13来源 |
| [lmh-hardware-limit.md](lmh-hardware-limit.md) | 设备事实与边界 | lmh_stats 无关闭入口、kprobe 方法备忘、撞名警告；内核钩子路线不做 |
| [gpu-thermal.md](gpu-thermal.md) | 机制与样本 | 两类cdev、原厂与场景GPU上限、Debian不能当负载源；模块含可选GPU曲线（默认关闭） |
| [charge-highload.md](charge-highload.md) | 实测结论 | 充电加满载时的CPU上限：触发条件与工厂表、保险丝来源解耦的取舍 |
| [power-limit.md](power-limit.md) | 负载样本 | 功耗/内部热点/限值共同变化；原因判定按证据层级 |
| [cp-thermal-limit.md](cp-thermal-limit.md) | 策略参数证据 | 策略die_temp_max=125°C；与芯片物理边界及用户阈值分开 |
| [daily-thermal.md](daily-thermal.md) | ROM策略验证 | 体感公式、SS查表与多QoS客户；固件部分另见LMH专题 |
| [daily-thermal-scenes.md](daily-thermal-scenes.md) | ROM策略验证（daily-thermal分篇） | 场景索引与映射表、sconfig手动切换场景、126个索引的实测天花板 |
| [source-analysis.md](source-analysis.md) | 源码证据 | 公开vendor/ACK源码与专有组件范围 |
| [mithermald-analysis.md](mithermald-analysis.md) | 二进制分析 | 趋势、预测、QoS等级及使用条件 |
| [qos-consumer.md](qos-consumer.md) | 样本结论 | 4个消费者；本机记录中phase1依赖缺失，QoS等级为0 |
| [charging-thermal.md](charging-thermal.md) | 机制与结论 | 充电层级、wired_thermal_remove与debug_ctrl两个开关、亮屏限流 |
| [charging-voter.md](charging-voter.md) | 投票机制 | 四种聚合类型、10路投票与动态台账路径 |
| [scenario-switching.md](scenario-switching.md) | 样本验证 | PowerKeeper经sconfig切换场景 |
| [scenario-ids.md](scenario-ids.md) | 部分未解 | 场景id/哨兵值；部分状态取值域待穷尽 |
| [scenario-matrix.md](scenario-matrix.md) | 离线复算 | 179条决策记录及可达场景分析 |
| [thermal-verify.md](thermal-verify.md) | ROM样本验证 | 17场景、1427样本的表到输出比对与迟滞 |
| [mca-events.md](mca-events.md) | 路由表 | 事件block/val的发送者与订阅者 |
| [cloud-control.md](cloud-control.md) | 部分未解 | 本机温控配置来自ROM、不走云控；Joyose明文云配置含按场景CPU上下限 |
| [scene-coexistence.md](scene-coexistence.md) | 历史取证与共存边界 | CPU请求会叠加；历史关闭/重启记录及boost残留 |
| [experiments.md](experiments.md) | 实验结论 | A/D/E充电受控实验的结论、红线与回滚、数据位置 |

v1.0.0–v2.0.6 的更新日志见[archive/changelog-v1.0.0-v2.0.6.md](archive/changelog-v1.0.0-v2.0.6.md)。

## 建议顺序

- 模块：README -> safety-audit -> daemon-v3 -> module-v2 -> release-flow。
- 限频归因：control-map -> daily-thermal / gpu-thermal -> lmh-mechanism。
- 充电：charging-thermal -> charging-voter -> experiments。
- 研究证据：[data/README.md](../data/README.md)、[MANIFEST.md](../MANIFEST.md)。
- 工具与副作用：[scripts/README.md](../scripts/README.md)。

## 发布与收尾凭证

线上发布与部署身份见`data/releases/<线上版本>/`（当前版本见`module/v3/module.prop`）。旧版发布是历史证据，不代替当前状态；采样是否运行需实时查证。
