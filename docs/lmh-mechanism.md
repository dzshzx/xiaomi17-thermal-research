# LMH 机制复核：上报链、执行链与触发条件

## 当前结论速览

本页按本机固件、设备树、内核源码与观测结果分层记录证据。PLM/SCMI链路、阈值传播与真机对照分别见文末“分篇”所列证据页。

1. CPU性能域通过PDP的SCMI PERF通道上报范围；Linux的默认消费路径由scmi-cpufreq更新FREQ_QOS_MAX，lmh_stats记录通知与驻留统计。
2. 固件PLM有上报R与直接执行目标T两组汇总。来源3连接PERF_LIMITS_SET输入、来源6参与窗口切换，两者影响R和T；来源20读取LLM硬件状态，直接参与R；逐核心来源29..31另行参与T。
3. mapper把完整N档性能表映射到W=min(N,24)档窗口；窗口位置S参与来源20的档位换算。来源6按三阶段提交W、N-W、0，转换条件包括q>20、窗口末端到达N-1、q<=3。
4. SCMI限值通知传递域号与范围；选中来源编号留在固件内部。通知调度和窗口状态都是解释运行时变化所需的证据。
5. dynTj写入OL阈值并同步平移两个配套字段。初始化常量与平移关系已确认；字段的实际控制含义及运行值待确认。
6. TSENS组已按live DTB映射，采集脚本区分两簇CPU/LLC、QMX和GPU。cpu-hw-trip的temp读回阈值，cpu_therm单列观测。
7. 窗口21项、PLM与协议读回140项离线回放通过；普通LEVEL_GET在本镜像中钳位两个固件维护值。实际硬件时钟、运行中窗口值及PLM赢家仍需独立证据。
8. 2026-10-07真机对照：Prime负载下稳态温度随dynTj平移（95/90/85对应约89.9–91.5/85.7–86.9/81.8–82.2°C），主导传感器恒为cpu-1-1-1。约90°C后PMU实测时钟低于调度请求，而同期LMH上报不低于请求；固定频率无切频时同样出现。详见[lmh-device-trials.md](lmh-device-trials.md)“负载阶梯、固定频率与dynTj真机对照”。
9. dynTj节点本身只存值，mi_thermald再把它写入cpu-hw-trip-0/1及GPU、NSP共17个trip。直写cpu-hw-trip只影响CPU且无人改回。Prime稳态温度在95–103°C阈值下约低4.5°C，105°C时约低2.5°C；105°C下单核可持续时钟比基线高约10–12%。详见[lmh-device-trials.md](lmh-device-trials.md)“热阈值放松与dynTj传播链”。
10. mi_thermald只在dynTj目标值变化或自身重启时下发trip，下发后约2秒复查一次。直写cpu-hw-trip后，被覆写时等待约6秒再写一次即可稳定；熄屏、插拔USB与目标不变的场景切换不触发覆写。详见[lmh-device-trials.md](lmh-device-trials.md)“cpu-hw-trip保持方案实测”。
11. 删除各场景配置中`device=dynamic_ttj`的monitor段后，mi_thermald不再改写dynTj，外部写入的值在场景切换、进出相机与mi_thermald重启后保持；模块v2.0.9以此持有阈值。cpu-hw-trip写入返回-13来自CPUCP固件经SCMI vendor协议拒绝（SCMI_ERR_ACCESS），集中在场景切换、相机开关与开机初始化附近，1秒内重试通常成功。详见[lmh-device-trials.md](lmh-device-trials.md)“配置层持有dynTj与-13来源”。

## 证据与来源

- references/lmh-mechanism/sources.json：ACK 源码 URL、固定 commit、SHA-256。commit 3a7d1771d4925a56f7eeb8a5ba1faff0c544a9ef，分支 android16-6.12。
- references/lmh-mechanism/scmi-cpufreq.c：189–207 行限值回调；331–342 行 QoS 注册与事件订阅。
- references/lmh-mechanism/perf.c：1153–1200 行将 wire payload 的 perf level 转为频率报告。
- references/lmh-mechanism/scmi_protocol.h：scmi_perf_limits_report 字段定义。
- references/lmh-mechanism/lmh_stats.c、qti_dynamic_hw_trip.c：MiCode Xiaomi_Kernel_OpenSource popsicle-w-oss commit 45705be1220b4cfa8100516ad86711656c0b634e 的本地副本。
- data/lmh-mechanism/runtime-baseline.txt：设备身份、内部传感器、阈值、驻留统计、trace format。
- data/power-load/mon.csv：既有负载原始数据；本轮重算见 data/lmh-mechanism/historical-summary.json。

ACK 与设备符号、driver 名称相符是实现证据，不是精确构建匹配证明。要把函数内行为认定为本机确切路径，仍应比对设备对应构建源码或用针对性追踪闭环。

## 1. 限值如何传递

固件侧产生性能域范围变化（内部决策算法未取得）
-> SCMI PERFORMANCE_LIMITS_CHANGED
-> perf.c 转换 range_max/min 性能等级为 range_max/min_freq
-> 两个订阅者分别处理：

- scmi-cpufreq：取 range_max_freq / 1000，默认更新 limits_freq_req。
- lmh_stats：取相同频率，记录当前值、驻留时间、通知次数，发 thermal_hw_freq_limit trace。

scmi-cpufreq初始化limits_freq_req时类型为FREQ_QOS_MAX。该默认路径将SCMI上报限值转换为独立上限请求，与其他QoS客户共同约束最终策略。

调高用户侧请求不等于移除其他客户更严的上限。lmh_stats 当前值也不必等于最终 scaling_max_freq：别的客户可能更严，顺序采样还有时差。

done hook 的源码含义是跳过该回调后面的 QoS 更新。它不证明 CPUCP 固件停止限制，也不证明实际硬件能达到更高频率。本轮不实现绕过。

## 2. lmh_stats 实际告诉了什么

- dcvsh_freq_limit 是最新收到的上限，不是 CPU 当前运行频率。
- residency 由 local_clock 时间差经 nsec_to_clock_t 转换；不可把展示值直接当纳秒或毫秒。
- Count 按通知累计，同值重复通知也会增加，不必等于档位改变次数。
- 首条通知在初始化分支直接返回，不发送同函数末尾的 trace。
- 回调只使用 range_max_freq，没有解析过流/热/电压原因码，仅看它不能判定触发原因。

因此频率落在统计表里说明曾上报该值，不足以证明某次最终限频只来自 LMH。

## 3. 动态 Tj 阈值链

qti_dynamic_hw_trip.c：set_trip_temp -> qcom_scmi_vp_set_trip_temp -> vendor set_param；算法 dyntj，参数 OL_TJ_THRESHOLD=1，payload 为 cluster_id 与 trip_temp。

get_temp -> qcom_scmi_vp_get_trip_temp 读回同参数，所以 cpu-hw-trip-0/1 的 temp=95000 是配置阈值，不是 95°C 实测温度。本轮两个域与 dynamic_tj 均读到 95000，未修改。

暴露阈值通道只证明可配置这项参数，不证明固件只有这一个控制目标；没找到开关也不能推导所有软件层面绝无干预路径。

## 4. 重算历史数据后的边界

323 行旧数据，按记录的 tjmax 分箱：

| 温度区间 | 样本 | 至少一簇 LMH 小于硬件最高档 |
|---|---:|---:|
| <80°C | 172 | 0 |
| 80–90°C | 17 | 16 |
| 90–93°C | 124 | 124 |
| 93–96°C | 110 | 110 |

负载起点 sec=91：89.6°C，双簇未限；sec=92：89.9°C，Prime 限为 4262400；sec=93：92.3°C，Prime 限为 3763200。
这纠正了 power-limit.md 旧文字瞬态摘录中的频率值，以 CSV 为准。

混淆仍存在：负载/功耗/温度同时上升；tjmax 的传感器集合与采样间隔不等于固件内部信号，回落阶段可能有回差。
它支持热相关，但不支持“只有电流”或“精确比较 95°C 才触发”两个绝对模型。历史采集脚本曾用硬编码 zone 编号，跨重启映射也需注意。

## 5. 下一轮如何区分原因

新增 scripts/lmh_monitor.sh（Android 执行，只读）：

- 按 type 动态发现 cpu-0-* / cpu-1-* / cpullc-*，分别记录两簇热点最大值；GPU gpuss-* 独立记录。
- cpu_therm 单列，cpu-hw-trip-* 仅作为阈值列入原始记录，不纳入热点最大值。
- 每轮记录开始/结束 uptime，LMH 在读取传感器前后各读一次，以识别轮内变化。
- 记录 powercap 分项功耗、两簇策略上限、GPU 上限、dynamic_tj、供电、状态文件年龄。
- 输出逐传感器原始值及路径映射；无热点读数时保留负值哨兵，供识别缺失样本。

已在本机空闲状态跑 6 个样本，输出 data/lmh-mechanism/baseline/；单轮约几十毫秒，不是原子快照。
下一轮应分开 CPU-only、GPU-only 和混合负载，按两簇热点分别对齐首次限频与释放时刻。
保持配置与供电条件固定；先查热相关与跨域共享约束，再决定是否需追踪限值事件及 freq_qos 调用客户。

未解项：固件确切输入/传感器映射、回差和时间常数、功率/电压约束是否共同参与、固件内部限频与 Linux QoS 执行各自贡献。

## 分篇

固件证据与真机对照按主题拆成以下三页，节名保持原样：

- [lmh-firmware-static.md](lmh-firmware-static.md)：PDP/CPUCP只读侦察、dynTj到OL阈值的指令级路径、配置数据库与外部CDB、LLM -> PLM -> SCMI通知链路、LLM默认寄存器与阈值平移模型、TSENS映射与CL5时序、来源3分发表、主机LIMITS_SET与LEVEL_SET运行时基线。
- [lmh-plm-window.md](lmh-plm-window.md)：DVFS档位窗口与来源6的状态机、PLM的上报限值R与直接执行目标T及协议读回。
- [lmh-device-trials.md](lmh-device-trials.md)：2026-10-07真机对照，含负载阶梯与固定频率、热阈值放松与dynTj传播链、cpu-hw-trip保持方案、配置层持有dynTj与-13来源。
