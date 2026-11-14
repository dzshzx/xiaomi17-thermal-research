# 2026-10-06模块运行观察证据

时间使用Asia/Shanghai（UTC+08:00）。阶段结论：[模块运行观察](../../../docs/module-runtime-observation.md)。采集期间模块配置和硬件控制节点保持不变。

## 范围与文件

| 文件 | 内容 |
|---|---|
| `summary.json` | 本次截点、完整/轻量样本数量、MSM与LMH不同路径的观测计数、采样窗口 |
| `deployment.json` | 正式ZIP SHA-256及12条逐文件记录；11个运行文件一致，customize.sh为安装阶段文件 |
| `config.start` | 观察配置；与现场配置SHA-256一致 |
| `charge-event.csv` | 原10秒日志01:54–01:58的温度、电池净电流、模块模式、curr_max赢家 |
| `old-cpu-incidents.csv` | 原10秒日志中最终上限低于模块目标的记录 |
| `module-incidents.csv` | 扩展2秒采集中低于模块目标的完整行；detail=0的热点列保留前次读数 |
| `perf-incidents.csv` | 1秒采集的异常行，含MSM请求、最终上限、LMH前后读数 |
| `quickcharge-temperature-tables.json` | 本机live DT的temp_para1及batt_para_atl两张表 |
| `temperature-model-tests.json` | 捕获的ATL表及热端回差比较的6项离线断言；不表示已经执行相应设备分支 |
| `driver-identities.json` | 本机驱动SHA-256；quickchg及charger_comp与既有分析副本的代码、只读数据、重定位段对比 |
| `can-tbat.asm.txt`、`quickchg-monitor-gate.asm.txt` | 快充温度检查和调用/停止路径的指令证据 |
| `msm-get-max.asm.txt`、`msm-set-max.asm.txt` | 本机MSM性能接口保存值与QoS请求通路 |
| `usb-psy-get-prop.asm.txt` | USB current_now来自buck电流通道的指令证据 |
| `batt-psy-get-prop.asm.txt` | 电池属性调用同一策略温度接口的证据 |
| `charge-regulation-excerpt.txt` | 后续高SOC时的电压分段调节日志摘录 |
| `scene-control.txt` | 当前dynamic_control关闭及充电控制相关配置的有界快照 |
| `sensors.tsv`、`cdevs.tsv` | 本次启动按type发现的路径映射；不是跨重启常量 |

数值吻合只说明该采样窗内请求与终值相符。不同采集器按各自uptime窗口读节点，不能直接把系统时钟上的同一秒当成原子快照。症状检测器对原日志返回1表示捕获目标之外的CPU上限或低电池净电流；它不完成因果归因，低净电流也可能出现在充满、较高系统耗电等场景。

## 保留在设备上的连续原始数据

- 旧采集：`/data/local/tmp/eta/module-monitor-20261006-014455/samples.log`。
- 新采集：`/data/local/tmp/thermal_work/module-observation-20261006-020651/`，包含完整CSV、所有详情、逐传感器读数、MSM请求、MCA充电日志、ROM thermal.dump和驱动原始副本。
- 仓库仅保存阶段摘要、异常行、充电事件窗口与必要指令证据。原始输入未删除。

原10秒采集`dm_878623ca`已按一小时计划完成，结果留在设备供追溯。持续任务为完整采集`dm_ea21cd15`、MSM请求`dm_3ccb895c`、充电日志`dm_8af5b51d`及perflock增量`dm_255efc47`；2026-10-06 17:44核对存活及新样本，见data/knowledge-closeout/20261006/。它们持续到明确停止、进程退出或重启；任务ID不作为跨重启身份。

## 工具与副作用

- `scripts/module_observe.sh`：睡眠2秒，约每5轮及CPU异常转换时写详细证据；按type动态发现，仅读节点和已存在日志，输出到新的证据目录。
- `scripts/perf_requests_observe.sh`：睡眠1秒读取MSM性能请求、最终策略、LMH前后限值；写到已创建的证据目录。
- `scripts/charge_ring_observe.sh`：睡眠2秒读取默认已启用的MCA充电日志；不改log_enable/log_level，不开启trace。当前缓冲采样不是完整事件流。
- `scripts/module_incident_detect.py`：离线读取旧格式日志；返回1代表观察到症状，返回0代表本数据没有检出，不能解释成模块全部通过验收。

这三项持续采集只写自己的输出文件，不对CPU、GPU、充电、模块配置或追踪控制节点写入。约每小时另开输出文件，不自动删除原始证据；应持续留意存储空间。

## 14:15后续复核

`followup-1415.json`保存02:06:52–14:15:28固定窗口的18974行完整记录、41903行MSM请求统计和异常分类；`followup-examples.csv`为36行GPU共享节点较严档位证据。原02:28阶段摘要保留。分类是采样记录数量，不是事件次数或精确持续时间。完整复核见运行观察文档末尾。

## 控制节点复核

[control-paths/](control-paths/README.md)保存快充门控20项指令回放、GPU共享节点36条ROM决策关联、Perf配置/客户端提示与MSM时间关联及输入哈希。原持续采集未停止，新增只读perflock增量任务，不启用trace或修改控制参数。
