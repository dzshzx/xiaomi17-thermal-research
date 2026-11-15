# Xiaomi 17（pudding）温控研究

Xiaomi 17 的充电、CPU/GPU 温控机制研究，以及可配置、可回退的 KernelSU 模块。
设备：SM8850/canoe，内核 6.12.69；2026-11-06系统为OS4.0.6.0.XPCCNXM（2026-10-20为Android 17/SDK37、OS4.0.4.0）。线上部署核对日期为 **2026-11-06**，最近一次现场复核为 **2026-10-20**（UTC+08:00）；各历史验收沿用其原记录日期。

## 当前交付状态

2026-11-06已发布v3.0.0/3000：守护进程由shell改为Go静态二进制`xtcd`（票#17），GitHub构建成功后用线上资产原地部署到手机并读回；配置内容保持不变，手机未重启。发布/资产/部署/备份身份与当天剩余验收见[data/releases/v3.0.0](data/releases/v3.0.0/README.md)。

| 层次 | 已核实状态 |
|---|---|
| GitHub 正式分发 | v3.0.0 / 3000（Go守护xtcd，常态每轮不创建子进程；CPU/GPU曲线降温回差；未接电去重；台账不可用时保留原厂充电段），标签提交91475da，CI 42191781147成功；线上资产SHA256 67d235c6…；正式包含四套配置层载荷 |
| Git与工程归档 | 标签v2.0.8→`1538b60`、v2.0.9→`846e63d`、v2.0.10→`b2133fb`、v2.0.11→`cc3c08f`、v2.0.12→`17e858b`、v2.0.13→见 data/releases/v2.0.13、v2.0.14→5f5e7e4、v3.0.0→91475da；提交身份以Git记录为准 |
| 手机安装 | 2026-11-06 17:03以`deploy_inplace.sh`原地部署v3.0.0线上资产，440运行文件逐个一致；只重启守护，PID15751；部署前备份`module-backup-20261106-170352`保留。此前10-30起运行的是同源候选v3-dirty-acb689bb |
| 运行态 | 2026-11-06 17:05：守护ARMED、active/nogpu-nochg、芯片降频温度105°C、trip_bad=0；守护单核约0.67%、子进程0；`/odm/etc`温控文件未随OS4.0.6.0变化，配置层有效；用户配置SHA256为7c75b6aa…（11-02用户修改） |
| 验收 | v3按[daemon-v3.md](docs/daemon-v3.md)清单真机验收：身份与开销、启动日志、配置层放置/撤下、GPU场景切换、电池保险丝（注入与两次自然触发）、ROM哈希不符退出、有线插拔去重、CPU/GPU回差、真实页面WebUI八步与保存链路、restart、退出清理、时间戳、开机时台账缺失保留原厂段 |
| 尚待验收 | 芯片过热保护真机触发未复现（Scene性能档满载60秒被固件稳在约101°C，到不了门槛）；无线充电未验（用户不使用）；safety-audit第10项余项：台账挂载方、WebUI提示“控制不了充电”、开机到守护启动前约45秒沿用上次载荷、生成工具与新mi_thermald不匹配 |

部署与开放项以[safety-audit.md](docs/safety-audit.md)为准；线上正式资产标识见[data/releases/v3.0.8](data/releases/v3.0.8/README.md)（2026-11-14，页面脚本结构改写与启动时补配置的调整，已原地部署）；WebUI重写为ColorOS风格的三页见[v3.0.7](data/releases/v3.0.7/README.md)，两句命令报错的用词调整见[v3.0.6](data/releases/v3.0.6/README.md)，守护与WebUI函数拆分见[v3.0.5](data/releases/v3.0.5/README.md)，CPU/GPU曲线每档温度改为上界见[v3.0.3](data/releases/v3.0.3/README.md)，充电曲线同一规则见[v3.0.2](data/releases/v3.0.2/README.md)，v3.0.0见[data/releases/v3.0.0](data/releases/v3.0.0/README.md)。最近一次知识收尾见[2026-10-20收尾](data/knowledge-closeout/20261020/README.md)；v2.0.14发布后的收尾与获批清场见[2026-10-12收尾](data/knowledge-closeout/20261012-v2.0.14/README.md)。历史发布与收尾分别保留在data/releases和data/knowledge-closeout下的日期化记录。

## 模块能力（v3.0.0）

| 能力 | 行为 |
|---|---|
| 守护 | Go静态二进制xtcd（arm64，零第三方依赖），两秒周期，常态每轮不创建子进程；ctl.sh转发给`xtcd ctl` |
| CPU双簇曲线 | 合成体感温度决定两簇上限；每档温度是上界（同充电曲线），首档可写0/0表示低温不限；Prime可独立设置或跟随性能核同state；CPU值单位kHz；降温回差RUNTIME_HYST默认2°C |
| GPU可选曲线 | 默认关闭；温度映射到标定state；每档温度是上界；单位Hz；曲线零值写state0，独立GPU_WITHDRAW控制交还；降温回差GPU_HYST默认2°C |
| 充电曲线 | 每档温度是上界：温度不超过某档即按该档限流，比首档凉按首档、比末档热仍按末档；零值档恢复原厂选举；首档以下另按电池温度保护钳位；降温回差默认1°C；未接电时不读CP节点、读回不同才写 |
| 保险丝 | 电池触发恢复充电、芯片阈值暂回95°C（触发当轮先回阈值再换载荷），CPU/GPU曲线默认保留（FUSE_CPU_KEEP=0时撤）；CP die触发仅恢复充电；按来源判定重新启用 |
| 芯片降频温度 | 温控配置层删DYNAMIC-TTJ段后持有dynamic_tj（默认105°C，CPU固件上限）；独立过热保护107°C持续4秒退回95°C，冷却后恢复；/odm/etc哈希不符或有其他温控模块时跳过 |
| GPU场景限频 | 可选移除系统专用GPU限频段（默认开），保留BCL等混合保护段；电池保险丝且FUSE_CPU_KEEP=0时自动换回 |
| 充电段配置层 | 默认移除按机身温度压充电的段（CHG_STOCK_OFF=1），只在模块能接管充电时移除（台账不可用、充电温控关闭或电池温度读不到时保留），任一保险丝期间换回 |
| 降频点核对 | 持有期间读回17个降频点，固件拒绝下发（-13）导致停在旧值时6秒后直写改正 |
| boost | 独立开关；关闭时Prime最高两档不可用，启用时进行外部改动校核，写后读回，节点被设为只读时如实记失败 |
| WebUI | ColorOS 风格，跟随系统深浅色；总览/性能/充电三页，阶梯图编辑曲线，草稿统一保存，白话文案；控件带无障碍名称，可由 agent 按名字操作 |
| 热重载 | 每轮两秒等待加工作耗时，下一轮按完整精度mtime检测配置变化；并发写入和异常阻塞仍有限制 |

设定的是上限，最终策略还受其他QoS客户、固件及硬件约束。硬件原生最高档为CPU 3.6288/4.608GHz、GPU 1200MHz。源码默认值与用户现场配置分别记录，安装会保留现有配置。

## 研究入口

- [守护开销探索](docs/daemon-overhead.md)：低开销优化已随v2.0.14正式发布并部署GitHub线上资产；2026-10-20复核剩余开销主要来自子进程创建，第二轮`overhead2-64a2a97`（去掉每轮子进程，含WebUI预设调整）已原地部署，守护CPU占用明显下降，数字见该文「2026-10-20第二轮」一节；电量A/B须先解决系统无法挂起。
- [2026-10-20现场复核](data/field-review/20261020/README.md)：整机挂起失败、守护开销构成、充电台账可用性、保险丝轮次间隔与生成工具身份。
- [NekoBox唤醒诊断](docs/nekobox-wakelock.md)：2026-10-12定位持续持锁来自开启的“获取唤醒锁”；2026-10-20该选项已关闭、锁已消失，连接可靠性与待机收益未测。
- [控制方关系图](docs/control-map.md)：如何区分模块请求、最终策略、固件上报与实测频率。
- [模块运行观察](docs/module-runtime-observation.md)：MSM/SCMI、UI性能提示、GPU共享节点、48°C快充门控指令回放与真机跨越、接管可行性的日期化证据；记录存在不代表采样任务仍在运行。
- [模块实现](docs/module-v2.md)：配置、单位、冷却设备标定、桥接和状态机。
- [日常温控](docs/daily-thermal.md)、[场景](docs/scenario-switching.md)、[充电投票](docs/charging-voter.md)：ROM策略及其数据依据。
- [LMH机制](docs/lmh-mechanism.md)：PDP/SCMI、PLM上报与直接目标、DVFS窗口。固定镜像离线回放为140项PLM及21项窗口用例；2026-10-07真机确认Prime稳态温度随dynTj平移，约90°C后PMU实测时钟低于请求与LMH上报；dynTj由mi_thermald传播到17个trip，CPU阈值放宽到105°C单核可持续时钟约高10–12%，直写cpu-hw-trip加退避重写可保持。运行时赢家及LLM控制律继续研究。
- [社区研究对照](docs/community-research.md)：自定义快充温度许可目标、10个原始项目的可复用方法与本机移植边界；S11为用户提供的第三方温控模块静态分析。
- [云控机制](docs/cloud-control.md)：温控配置来自ROM；Joyose游戏加速明文云配置的CPU上下限命令。
- [策略工程原型](docs/strategy-engineering.md)：BAA许可回放、本机配置编解码、GPU与UI性能配置离线候选及回归。
- [文档索引](docs/README.md)：当前说明与历史实验的完整导航。

模块工程与LMH探索分别记录；模块交付依据实现约定和验收台账，机制研究依据专题证据与开放项推进。

## 使用与开发

- 源码：`module/v3/`（Go守护源码在`module/v3/daemon/`）。
- 设备目录：`/data/adb/modules/xiaomi17_charge_thermal`；用户配置：`/data/adb/xiaomi_charge_thermal/config.conf`。
- 先读取：`sh /data/adb/modules/xiaomi17_charge_thermal/ctl.sh status`。
- 安装/升级由用户在KernelSU管理器刷ZIP；发布流程见 [release-flow.md](docs/release-flow.md)。
- 正式分发以GitHub Releases为准；本地`module/release/`为忽略的构建输出。候选包由文件名和SHA-256区分。

本地低风险检查：

```sh
bash scripts/guard.sh
(cd module/v3/daemon && go test ./...)
node scripts/test_webui_units.js
```

完整离线门禁是`bash scripts/verify.sh`（合入门禁入口`scripts/check.sh`即运行它）。研究回放及设备实验入口见 [scripts/README.md](scripts/README.md)。文档整理不触发设备实验或发布。

## 约束与风险

`wired_thermal_remove=1`撤销相关驱动的10路投票；`force_active=1`覆盖`curr_max`选举，适配器钳位只是模块的一项保护，软件保险丝也不构成安全保证。所有保护层的效果必须分别验证。
运行时节点重启后回到内核默认，模块启用时会按保留配置再次应用。卸载/回滚与异常处理见发布流程；历史实验中的写入命令不是日常使用建议。

目录说明：[MANIFEST.md](MANIFEST.md)、[data/README.md](data/README.md)、[experiments/README.md](experiments/README.md)。
