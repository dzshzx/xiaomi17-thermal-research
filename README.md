# Xiaomi 17（pudding）温控研究

Xiaomi 17 的充电、CPU/GPU 温控机制研究，以及可配置、可回退的 KernelSU 模块。
设备：SM8850/canoe，内核 6.12.69；系统属性于2026-10-12报告Android 17/SDK37。现役部署核对日期为 **2026-10-12（UTC+08:00）**，各历史验收沿用其原记录日期。

## 当前交付状态

2026-10-12已发布v2.0.14/2014，GitHub构建成功后使用线上资产完成本机整目录原子替换及运行验收；配置内容保持不变，无需重启手机。发布/资产/备份身份见[data/releases/v2.0.14](data/releases/v2.0.14/README.md)。

| 层次 | 已核实状态 |
|---|---|
| GitHub 正式分发 | v2.0.14 / 2014（降低守护读取与正常周期校验开销），标签提交5f5e7e4，CI38210434746成功；线上资产SHA256 20bf52fa…；正式包包含四套配置层载荷 |
| Git与工程归档 | 标签v2.0.8→`1538b60`、v2.0.9→`846e63d`、v2.0.10→`b2133fb`、v2.0.11→`cc3c08f`、v2.0.12→`17e858b`、v2.0.13→见 data/releases/v2.0.13、v2.0.14→5f5e7e4；提交身份以Git记录为准 |
| 手机安装 | 2026-10-12 14:03以RENAME_EXCHANGE原子切换至v2.0.14线上构建资产，436运行文件一致；仅重启守护，PID28612；原候选完整目录保留，见data/releases/v2.0.14 |
| 运行态 | 守护ARMED、active/nogpu-nochg、芯片降频温度105°C；用户配置SHA256为1a419f35…，部署及同值重载前后字节不变（TJ_GUARD=110000、FUSE_TEMP=485、CHARGE_HYST=20） |
| 验收 | 配置层放置/撤下、GPU场景限频切换、芯片过热保护触发与恢复、ROM哈希不符退出、电池保险丝换载荷、降频点改正及v2.0.9四页WebUI已真机验收；v2.0.13页面已核对snapshot/apply与页面打开，逐项交互未验收；逐项版本与证据见验收台账 |
| 尚待验收 | WebUI完整编辑场景、自然高温下的保险丝触发（已做人为触发）、台账运行中失效、强制限流中退出等 |

部署身份、逐项验收与工程待办以 [safety-audit.md](docs/safety-audit.md) 为准。 当前v2.0.14线上构建与原子部署身份见[data/releases/v2.0.14](data/releases/v2.0.14/README.md)。v2.0.13发布与安装身份见[data/releases/v2.0.13](data/releases/v2.0.13/README.md)；最近一次知识收尾凭证为[data/knowledge-closeout/20261007-v2.0.10](data/knowledge-closeout/20261007-v2.0.10/README.md)（覆盖到v2.0.10）。
发布阶段证据见`data/releases/v2.0.13/`、`data/releases/v2.0.12/`、`data/releases/v2.0.11/`、`data/releases/v2.0.9/`与`data/releases/v2.0.8/`；2026-10-07上午、10-06、10-05的历史收尾保留在`data/knowledge-closeout/`。

## 模块能力（v2.0.14）

| 能力 | 行为 |
|---|---|
| CPU双簇曲线 | 合成体感温度决定两簇上限；Prime可独立设置或跟随性能核同state；CPU值单位kHz |
| GPU可选曲线 | 默认关闭；温度映射到标定state；单位Hz；曲线零值写state0，独立GPU_WITHDRAW控制交还 |
| 充电曲线 | 温度决定放行、强制限流或原厂模式；零值档恢复原厂选举；降温回差默认1°C |
| 保险丝 | 电池触发恢复充电、芯片阈值暂回95°C，CPU/GPU曲线默认保留（FUSE_CPU_KEEP=0时撤）；CP die触发仅恢复充电；按来源判定重新武装 |
| 芯片降频温度 | 温控配置层删DYNAMIC-TTJ段后持有dynamic_tj（默认105°C，CPU固件上限）；独立过热保护107°C持续4秒退回95°C，冷却后恢复；/odm/etc哈希不符或有其他温控模块时跳过 |
| GPU场景限频 | 可选移除系统专用GPU限频段（默认开），保留BCL等混合保护段；电池保险丝且FUSE_CPU_KEEP=0时自动换回 |
| 充电段配置层 | 默认移除按机身温度压充电的段（CHG_STOCK_OFF=1），任一保险丝期间换回 |
| 降频点核对 | 持有期间读回17个降频点，固件拒绝下发（-13）导致停在旧值时6秒后直写改正 |
| boost | 独立开关；关闭时Prime最高两档不可用，启用时进行外部改动校核 |
| WebUI | 跟随系统深浅色；总览/芯片/性能/充电四页，阶梯图编辑曲线，草稿统一保存，白话文案 |
| 热重载 | 每轮约2秒检查配置mtime；秒级mtime及并发写入限制仍待完善 |

设定的是上限，最终策略还受其他QoS客户、固件及硬件约束。硬件原生最高档为CPU 3.6288/4.608GHz、GPU 1200MHz。源码默认值与用户现场配置分别记录，安装会保留现有配置。

## 研究入口

- [守护开销探索](docs/daemon-overhead.md)：低开销优化已随v2.0.14正式发布并部署GitHub线上资产；同逻辑候选的CPU/跨周期观察、正式包运行验证与边界见专题，情境匹配电量和NekoBox唤醒继续研究。

- [控制方关系图](docs/control-map.md)：如何区分模块请求、最终策略、固件上报与实测频率。
- [模块运行观察](docs/module-runtime-observation.md)：MSM/SCMI、UI性能提示、GPU共享节点、48°C快充门控指令回放与真机跨越、接管可行性；持续只读采集。
- [模块实现](docs/module-v2.md)：配置、单位、冷却设备标定、桥接和状态机。
- [日常温控](docs/daily-thermal.md)、[场景](docs/scenario-switching.md)、[充电投票](docs/charging-voter.md)：ROM策略及其数据依据。
- [LMH机制](docs/lmh-mechanism.md)：PDP/SCMI、PLM上报与直接目标、DVFS窗口。固定镜像离线回放为140项PLM及21项窗口用例；2026-10-07真机确认Prime稳态温度随dynTj平移，约90°C后PMU实测时钟低于请求与LMH上报；dynTj由mi_thermald传播到17个trip，CPU阈值放宽到105°C单核可持续时钟约高10–12%，直写cpu-hw-trip加退避重写可保持。运行时赢家及LLM控制律继续研究。
- [社区研究对照](docs/community-research.md)：自定义快充温度许可目标、10个原始项目的可复用方法与本机移植边界；S11为用户提供的第三方温控模块静态分析。
- [云控机制](docs/cloud-control.md)：温控配置来自ROM；Joyose游戏加速明文云配置的CPU上下限命令。
- [策略工程原型](docs/strategy-engineering.md)：BAA许可回放、本机配置编解码、GPU与UI性能配置离线候选及回归。
- [充电有限许可](docs/charge-permission-lease.md)：可失败复现、期限/故障规范模型、真实指令组合与内核接入缺口；尚无内核适配器。
- [充电影子表生命周期](docs/charge-shadow-lifetime.md)：真实持久别名/status读链、工作项映射与协作回收规范；未接入真实驱动。
- [接入覆盖矩阵](docs/charge-integration-matrix.md)：固定驱动别名槽访问穷举、BAA可达路径与remove行为逐行绑定模型义务；每行适配状态均未实现。
- [文档索引](docs/README.md)：现役说明与历史实验的完整导航。

模块工程与LMH探索分别记录；模块交付依据实现合同和验收台账，机制研究依据专题证据与开放项推进。

## 使用与开发

- 源码：`module/v2/`；`module/`顶层为v1.0历史版本。
- 设备目录：`/data/adb/modules/xiaomi17_charge_thermal`；用户配置：`/data/adb/xiaomi_charge_thermal/config.conf`。
- 先读取：`sh /data/adb/modules/xiaomi17_charge_thermal/ctl.sh status`。
- 安装/升级由用户在KernelSU管理器刷ZIP；发布流程见 [release-flow.md](docs/release-flow.md)。
- 正式分发以GitHub Releases为准；本地`module/release/`为忽略的构建输出。候选包由文件名和SHA-256区分。

本地低风险检查：

```sh
bash scripts/check.sh
uv run --locked --script scripts/test_safety.py
node scripts/test_webui_units.js
```

研究回放及设备实验入口见 [scripts/README.md](scripts/README.md)。`test_module.sh`会停止真机守护并写硬件节点，需专门授权。文档整理不触发设备实验或发布。

## 约束与风险

`wired_thermal_remove=1`撤销相关驱动的10路投票；`force_active=1`覆盖`curr_max`选举，适配器钳位只是模块的一项保护，软件保险丝也不构成安全保证。所有保护层的效果必须分别验证。
运行时节点重启后回到内核默认，模块启用时会按保留配置再次应用。卸载/回滚与异常处理见发布流程；历史实验中的写入命令不是日常使用建议。

目录说明：[MANIFEST.md](MANIFEST.md)、[data/README.md](data/README.md)、[experiments/README.md](experiments/README.md)。
