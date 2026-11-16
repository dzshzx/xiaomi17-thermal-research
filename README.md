# Xiaomi 17（pudding）温控研究

Xiaomi 17 的充电、CPU/GPU 温控机制研究，以及可配置、可回退的 KernelSU 模块。
设备：SM8850/canoe，内核 6.12.69；系统 OS4.0.6.0.XPCCNXM（2026-11-06 核对；2026-10-20 核对时为 Android 17/SDK37、OS4.0.4.0）。

## 当前版本

模块版本与正式分发都以 GitHub Releases 为准（仓库里 `module/v3/module.prop` 是开发占位值）；各版的资产身份、与已验收候选的关系和未验项在 `data/releases/<版本>/README.md`。候选验收与开放项以 [safety-audit.md](docs/safety-audit.md) 为准。

## 模块能力

各项行为与默认值见 [module-v2.md](docs/module-v2.md)「当前结论速览」，默认值以 `module/v3/config.default.conf` 与守护的 `internal/conf` 为准；WebUI 见 [module-v2-webui.md](docs/module-v2-webui.md)。

设定的是上限，最终策略还受其他QoS客户、固件及硬件约束。硬件原生最高档为CPU 3.6288/4.608GHz、GPU 1200MHz。

## 研究入口

- [守护开销](docs/daemon-overhead.md)：见该文「当前结论」；shell 版 v2 去掉每轮子进程那一轮的数字在 [data/daemon-overhead/20261020](data/daemon-overhead/20261020/README.md)；电量A/B须先解决系统无法挂起。
- [2026-10-20现场复核](data/field-review/20261020/README.md)：整机挂起失败、守护开销构成、充电台账可用性、保险丝轮次间隔与生成工具身份。
- [NekoBox唤醒诊断](docs/nekobox-wakelock.md)：持续持锁来自“获取唤醒锁”选项，该选项已关闭；连接可靠性与待机收益未测。
- [控制方关系图](docs/control-map.md)：如何区分模块请求、最终策略、固件上报与实测频率。
- [模块运行观察](docs/module-runtime-observation.md)：MSM/SCMI、UI性能提示、GPU共享节点、48°C快充门控指令回放与真机跨越、接管可行性的日期化证据；记录存在不代表采样任务仍在运行。
- [模块实现](docs/module-v2.md)：配置、单位、冷却设备标定、桥接和状态机；守护 v3 的方案与决定见 [daemon-v3.md](docs/daemon-v3.md)。
- [日常温控](docs/daily-thermal.md)、[场景](docs/scenario-switching.md)、[充电投票](docs/charging-voter.md)：ROM策略及其数据依据。
- [LMH机制](docs/lmh-mechanism.md)：PDP/SCMI、PLM上报与直接目标、DVFS窗口、dynTj 传播与 cpu-hw-trip 保持。
- [社区研究对照](docs/community-research.md)：自定义快充温度许可目标、10个原始项目的可复用方法与本机移植边界；S11为用户提供的第三方温控模块静态分析。
- [云控机制](docs/cloud-control.md)：温控配置来自ROM；Joyose游戏加速明文云配置的CPU上下限命令。
- [策略工程原型](docs/strategy-engineering.md)：BAA许可回放、本机配置编解码、GPU与UI性能配置离线候选及回归。
- [文档索引](docs/README.md)：当前说明与历史实验的完整导航。

模块工程与LMH探索分别记录；模块交付依据实现约定和验收台账，机制研究依据专题证据与开放项推进。

## 使用与开发

- 源码：`module/v3/`（Go守护源码在`module/v3/daemon/`）。
- 设备目录与用户配置路径、读状态命令见 [CLAUDE.md](CLAUDE.md)「设备事实」。
- 安装/升级由用户在KernelSU管理器刷ZIP；发布流程见 [release-flow.md](docs/release-flow.md)。
- 本地`module/release/`为忽略的构建输出。候选包由文件名和SHA-256区分。

门禁：`bash scripts/check.sh`。单项检查、研究回放及设备实验入口见 [scripts/README.md](scripts/README.md)。文档整理不触发设备实验或发布。

## 约束与风险

`wired_thermal_remove=1`撤销相关驱动的10路投票；`force_active=1`覆盖`curr_max`选举，适配器钳位只是模块的一项保护，软件保险丝也不构成安全保证。所有保护层的效果必须分别验证。
运行时节点重启后回到内核默认，模块启用时会按保留配置再次应用。卸载/回滚与异常处理见发布流程；历史实验中的写入命令不是日常使用建议。

目录说明：[MANIFEST.md](MANIFEST.md)、[data/README.md](data/README.md)；三组充电受控实验的报告与数据在 `experiments/`，结论见 [experiments.md](docs/experiments.md)。
