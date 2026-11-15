# 数据目录说明

原始样本、配置快照与验证证据。**按主题分目录**；根目录下的散落文件是早期采集产物。

## 子目录

| 目录 | 内容 | 对应文档 |
|---|---|---|
| `boot-verify/` | **开机自启验证证据**（两次重启的采样日志与读法） | `docs/module-v2.md` |
| `boot/` | 2026-10-05 01:20 重启的启动采集：freq_qos 事件、p0/p6 采样、冷却设备映射 | `docs/daily-thermal.md` |
| `calibration/` | 冷却设备 state↔频率 权威标定原始输出；`force_val` 标定记录 | `docs/module-v2.md` |
| `charge-votable/` | 48 个 votable 的客户端 (en, v) 与 effective 快照 | `docs/charging-voter.md` |
| `cloud-control/` | PowerKeeper 场景决策表、云控子模块清单、`po_helper.sh`、sqlite 副本、ThermalService dump、397 条组映射 | `docs/cloud-control.md` |
| `disassembly/` | `mca-modules/` 下的 `mca_event.ko`、`mca_smart_charge.ko` 设备副本 | `docs/mca-events.md` |
| `scenario-table/` | 179 条场景的 id/名称/define 向量/人类可读约束（离线复算） | `docs/scenario-matrix.md` |
| `charge-highload/` | 充电+满载的限频证据（CSV + trip/re-arm 循环日志） | `docs/charge-highload.md` |
| `power-load/` | 重载功耗实测（powercap/qpt 逐秒采样 + 限频对照） | `docs/power-limit.md` |
| `lmh/` | LMH上报限值与驻留记录（历史取证） | `docs/lmh-mechanism.md` |
| `gpu-probe/` | GPU 侧阶段 2 证据：上限对照与阶梯实验、写宽后未回写观察 | `docs/gpu-thermal.md` |
| `thermal-config/` | `decrypt.txt` 样本、QoS 参数、已解密的场景映射表、单场景样例、126 索引实测遍历表 | `docs/daily-thermal.md`、`docs/daily-thermal-scenes.md` |

## 后续证据主题

| 目录 | 内容 | 权威说明 |
|---|---|---|
| `daemon-overhead/20261012/` | 第一轮读取热点、continued候选/隔离验证、deployed原地部署与真实CPU/跨周期观察 | docs/daemon-overhead.md |
| `daemon-overhead/20261020/` | 第二轮去掉每轮子进程、完整回放计时、fork/exec计数、双Shell原生用例、变异对照、原地部署前后实测 | docs/daemon-overhead.md、docs/safety-audit.md第10项 |
| `nekobox-wakelock/20261012/` | 本机1.4.2-mod-8 APK身份、选定唤醒设置键、锁/CPU观察及只读核验；未切换或重载 | docs/nekobox-wakelock.md |
| `field-review/20261020/` | 整机挂起失败与放电分摊、守护fork/exec开销构成、充电台账可用性、两次自然高温保险丝间隔、生成工具身份 | 本目录README、docs/safety-audit.md第10项 |
| `charge-soc/20261010/` | 高电量充电收流：83–91%实测、快充末段电压闭环与FFC退出、BAA只读解码与现场电压互证；未改充电参数 | docs/charging-thermal.md、本目录README |
| `scene-probe/` | Scene配置、节点与关闭/重启取证 | docs/scene-coexistence.md |
| `module-runtime/20261006/` | 正式部署核验、MSM/SCMI限频、48°C快充门控与持续观察阶段证据 | docs/module-runtime-observation.md |
| `community-research/20261006/` | 10个原始社区项目、选读源文件哈希、充电持久化路径静态补查 | docs/community-research.md |
| `community-research/20261007-peer-module/` | 用户提供的第三方模块定制温控v6.2静态分析：文件哈希、ELF符号/字符串、常量等值与解密校验 | docs/community-research.md |
| `strategy-engineering/20261006/` | BAA许可24项回放、GPU/Perf候选manifest、105文件编解码及43项回归 | docs/strategy-engineering.md |
| `charge-gate/20261006/` | 48°C门控三次真机退出、同会话回差与重插清零、在用ATL表核对、运行时改表与dtbo两条路线的只读可行性 | docs/module-runtime-observation.md |
| `charge-acceptance/` | 候选真机验收：限流、开关、GPU、退出及用户负载 | docs/safety-audit.md |
| `lmh-mechanism/` | 源码/固件静态、回放、传感器映射与20秒trace基线 | docs/lmh-mechanism.md |
| `trip-guard/20261007/` | cpu-hw-trip统一105000的保持实测：覆写触发事件、退避重写、读写kprobe | docs/lmh-device-trials.md |
| `cloud-control/20261007/` | 温控云模块复核与Joyose明文云配置中的CPU上下限命令提取 | docs/cloud-control.md |
| `load-thermal/20261007-relax/` | dynTj 97–105与cpu-hw-trip直写对照、dynTj到17个trip的kprobe传播链 | docs/lmh-device-trials.md |
| `load-thermal/20261007/` | Prime负载阶梯、固定频率与dynTj 95/90/85对照：稳态温度、主导传感器、请求/LMH上报/PMU时钟 | docs/lmh-device-trials.md |
| `tj-eacces/20261007/` | cpu-hw-trip写入-13的来源：qti_dynamic_hw_trip反汇编、SCMI错误码映射、kprobe中的-13事件 | docs/lmh-device-trials.md |
| `tj-layer-acceptance/20261007/` | 配置层补充验收：降频点注入改正、ROM哈希不符模拟退出与恢复、保险丝换载荷观察脚本 | docs/safety-audit.md |
| `charge-compare/20261007/` | 原厂兜底与模块接管两轮充电记录，按电池温度档与亮/熄屏的功率汇总 | docs/charging-thermal.md |
| `lag-check/20261007/` | 日常操作掉帧排查：冷启动LMH短压与原厂GPU段周期压频 | docs/lmh-hardware-limit.md、docs/gpu-thermal.md |
| `releases/v2.0.12/` | v2.0.12（issue #1后续复审整改）：资产身份、守护日志、状态更新间隔一小时观察 | docs/safety-audit.md |
| `releases/v3.0.8/` | 页面脚本结构改写与启动时补配置的调整：资产与xtcd身份、本机发布与托管机重建一致、与已验收候选的差异、未验项 | CHANGELOG.md、docs/release-flow.md |
| `releases/v3.0.7/` | WebUI重写（ColorOS风格三页、无障碍节点）：资产身份、与已验收候选的差异、未验项（真实页面走过的保存范围） | CHANGELOG.md、docs/release-flow.md |
| `releases/v3.0.6/` | 两句ctl报错的用词调整（功能不变）：资产身份与未验项 | CHANGELOG.md、docs/release-flow.md |
| `releases/v3.0.5/` | 守护与WebUI函数拆分（功能不变）：资产身份、与候选关系 | CHANGELOG.md、docs/release-flow.md |
| `releases/v3.0.3/` | CPU/GPU曲线每档温度改为上界：资产身份、与候选关系 | CHANGELOG.md、docs/module-v2.md |
| `releases/v3.0.2/` | 充电曲线每档温度改为上界：资产身份、与候选关系 | CHANGELOG.md、docs/module-v2.md |
| `releases/v3.0.0/` | Go守护xtcd首个正式版：资产身份、与已验收候选的逐字节关系 | docs/daemon-v3.md、docs/safety-audit.md |
| `releases/v2.0.14/` | 低开销维护版本：资产身份、整目录原子替换的证据与安装后读数 | docs/daemon-overhead.md、docs/release-flow.md |
| `releases/v2.0.13/` | v2.0.13 发布与安装：资产身份、首次经管理器安装需重启 | docs/safety-audit.md |
| `webui-rewrite/20261008/` | WebUI 逻辑重写候选 v2.0.13：apply/defaults/snapshot 离线用例输出、v2.0.12 守护快照与默认配置导出 | CHANGELOG.md |
| `releases/v2.0.11/` | v2.0.11（issue #1整改）：资产身份、启动接管日志 | docs/safety-audit.md |
| `releases/v2.0.9/` | v2.0.9发布前真机验收：配置层/GPU场景限频切换、GPU冷却设备采样、芯片过热保护触发与恢复日志 | docs/safety-audit.md |
| `peer-module-live/20261007/` | 定制温控v6.2安装后只读实测：danger配置内容、danger/Scene HP/Scene EP三轮短负载、“卓越性能”对dynTj与GPU/NPU trip的影响、真实负载APP 8.4分钟记录 | docs/community-research.md、docs/scene-coexistence.md |
| `knowledge-closeout/20261005/` | 2026-10-05部署身份逐文件核验（只留`deployment.json`） | — |
| `knowledge-closeout/20261006/` | 2026-10-06部署身份逐文件核验（只留`deployment.json`） | — |

## 根目录散落文件

| 文件 | 说明 |
|---|---|
| `charge_trace.csv` | 充电过程采样（实验期间的连续记录） |
| `votable_status_idle_*.txt` | 空闲时的投票台账快照 |
| `perf_2221.log` | 用于定位「2112 约束」的 freq_qos 监视日志 |
| `hotwatch.log` `hold_study.log` | 温度/限流保持行为观察 |
| `load_test.out` `lt.out` `dry*.out` | 负载实验输出（含少量为空/失败的，保留以存真） |
| `scene_log.txt` | 场景切换日志 |

## 约定

- **保留原始输出**，包括为空或失败的样本——它们是"当时确实如此"的证据。
- 新增数据请放对应主题子目录，并在上表登记。
- 大体积样本（如 1.1MB 的 `thermal.dump`）优先保留**分析结论**而非原文；原文若必要则单独说明。

`releases/v2.0.8/`：发布授权后的WebUI保存核验、回归与资产身份记录。

`releases/`下没有v2.0.10目录：tag v2.0.10 → b2133fb，正式资产`xiaomi17_charge_thermal_v2.0.10.zip`为950285字节，SHA-256 `1323b95a9a65e6d693c2ef465a4ac9032c469f51d93272d3d889a4c5c84b2c87`（与GitHub Release的digest相同）。
