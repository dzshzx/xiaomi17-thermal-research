# 模块运行中的短时限频与充电回落

## 当前结论速览

现场时间均为 **2026-10-06，Asia/Shanghai（UTC+08:00）**。本轮保持模块配置和硬件控制节点不变；只读采样、读取已启用的充电日志，并对设备驱动副本反汇编。原始连续采集运行至2026-10-07 16:35手机重启为止，以下是阶段性归因。

1. 手机安装目录的11个运行文件与正式v2.0.8 ZIP逐字节一致；`customize.sh`为安装阶段文件，运行目录中缺失单列记录。身份依据是文件内容，不是版本字符串。
2. Prime的4.1856GHz短时上限至少出现两种观测链：MSM性能接口提交4.1856GHz而LMH仍报4.608GHz；另一些片段MSM请求撤回而LMH本身报4.1856GHz。相同档位不能代表同一来源。
3. 01:55附近充电骤降与本机快充策略的48°C退出边界、降温回差吻合。模块当时仍ARMED/bypass，JEITA总电流投票保持10170；该投票不能解释快充路径是否还在工作。
4. 48°C快充策略边界与用户配置50°C开始模块限流是不同层次。模块放行和`curr_max`覆盖都不等于接管快充状态机。
5. 后续SOC升高阶段另有电压分段调节；不能把接近充满时的电流缓降并入01:55骤降事件。
6. 18:52–19:10真机三次跨越48°C，已取得退出时序：同会话45.9°C恢复，重插后46.8/47.9°C直接恢复快充，回差随USB会话清除。运行时内核模块改表在本机不可行；dtbo改表技术可行但需持久分区修改，未生成候选。详见文末同日章节。

7. 2026-10-07：Joyose游戏加速明文云配置的默认前台场景结束时把两簇上限设为3513600/4185600、进入时cluster0为2745600，是第2条MSM请求的来源候选，尚未与MSM请求同时观察，见[cloud-control.md](cloud-control.md)文末。

证据入口：[本轮数据](../data/module-runtime/20261006/README.md)。模块约定见[module-v2.md](module-v2.md)，独立上限与SCMI边界见[lmh-mechanism.md](lmh-mechanism.md)，投票类型见[charging-voter.md](charging-voter.md)。

## CPU：已定位的限制通路

1秒轻量采样前后分别读取MSM性能请求、最终策略和LMH上报；完整2秒采集另记录模块状态、四路CPU冷却设备、热点和功耗。它们是顺序读取，不是原子快照。

| 时间 | MSM CPU6/7 MAX请求 | policy6上限 | LMH6前/后 | 判读 |
|---|---:|---:|---|---|
| 02:15:41 | 4185600 | 4185600 | 4608000 / 4608000 | MSM上限请求与最终上限吻合 |
| 02:15:48 | 4185600 | 4185600 | 4608000 / 4608000 | 同一路径再次出现 |
| 02:19:18 | 2147483647 | 4185600 | 4185600 / 4185600 | MSM释放，此片段与SCMI限值吻合 |
| 02:20:03 | 2147483647 | 4070400 | 4070400 / 4070400 | SCMI上报另一较低档位 |

单位为kHz。`2147483647`是该MAX客户初始化/释放使用的哨兵，不是硬件频率。

本机`msm_performance.ko`直接证明接口语义：

- `get_cpu_max_freq`（.text+0x7e8）读取本驱动的per-CPU保存值，不是简单转抄`scaling_max_freq`。
- `set_cpu_max_freq`（.text+0x8d0）解析CPU:值、保存该值，并在0xae4调用`freq_qos_update_request`。
- `freq_qos_request_init`在0x6ac为MAX类型注册请求，默认0x7fffffff。
- 原始模块SHA-256：`04a17126118e01957e33b4417c696607be5e1c840d9f87b55394c0594c20abc9`。

因此4.1856GHz的MSM限制请求已经得到接口、字节码和重复现场读数交叉支持。**提交请求的进程与上层策略尚未取得调用级证据**；FD瞬时检查未抓到该节点写入者。Scene当前`dynamic_control=false`、`qc_booster=false`，进程存在本身不构成归因。

02:07:03早期还抓到2.7456/4.3968GHz双簇上限、最低频率2.112/1.8624GHz的组合，当时未取得请求采样。后续长时采集已在28行中重复取得相同MSM MAX/MIN请求组合，详见末尾14:15复核；原02:07片段本身仍保留采样范围限制。

SCMI事件本身没有固件赢家/触发原因码。与LMH上报吻合的片段仍不能进一步断言由哪种温度、电流或固件限制器触发。已有PDP/PLM研究的R、T和窗口模型继续作为解释边界，不从频率数值反推固件来源编号。

## 充电：48°C快充退出模型

旧10秒日志中的同一事件：

| 时间 | 电池温度 | 电池净电流 | 模块模式 | curr_max赢家 |
|---|---:|---:|---|---|
| 01:54:51 | 47.7°C | -9.515A | ARMED/bypass | jeita 10170 |
| 01:55:02 | 48.1°C | +0.605A | ARMED/bypass | jeita 10170 |
| 01:55:53 | 48.4°C | +0.439A | ARMED/bypass | jeita 10170 |
| 01:57:05 | 46.3°C | 0A | ARMED/bypass | jeita 10170 |
| 01:57:15 | 45.9°C | -1.587A | ARMED/bypass | jeita 10170 |
| 01:57:56 | 44.0°C | -7.594A | ARMED/bypass | jeita 10170 |

负值表示本机记录中的充电方向；正值/接近零为净电池电流，不等于适配器完全没有输入。

live DT的两张相关表均在48°C及以上把允许最大电流设为0：

- `temp_para1`：10≤T<48°C允许12000mA；T≥48°C为0。
- `batt_para_atl`：40≤T<48°C允许18400mA；T≥48°C为0，热端低温回差为2°C。

本机驱动与既有分析副本的`.text`、`.rodata`、`.rela.text`逐段一致。`mca_quick_charge_can_tbat_do_charge`在0x8454/0x8458读取并判断本温度段允许电流，0值分支清除fast-charge标志并返回-1。监视函数0x2158调用它，非0时跳到0x1ee0的退出处理。0x8574–0x8588读取旧温度段下界与low_hys，降温时检查`T < old_low - low_hys`；48−2=46°C对应本记录45.9°C开始恢复。

`battery/temp`的驱动和快充检查都调用`strategy_class_fg_ops_get_temperature`；另有原始温度、热温度和pack温度节点，不能混用。

上述证据把“快充温度门控→退出→冷却→重新进入”列为本次骤降的强支持解释。**01:55首次退出时尚未采集MCA事件日志与CP电流，故保留为强推断，而非已抓到该分支的运行时因果证明。** 当前只读采集已补快充路径、CP ibus、使能/暂停投票和默认已启用的充电日志；未提高日志等级或开启trace。

## 功率读数与充满阶段

`usb_psy_get_prop`的current_now分支在0x40e8调用`platform_class_buckchg_ops_get_bus_curr`，只取得buck侧电流。CP充电时可出现USB current_now=0而电池仍明显充电。因此该节点与USB电压的乘积不能普遍当成总适配器输入功率。

新采集同时记录CP master电压/电流、chargerpump总ibus、净电池电流和电压；这些通道仍需说明采样时差、有效性及功率口径。

02:14:59捕获的驱动日志显示`cur_stage[3]`，目标电池电压4430mV、读值4423mV，并按该段调整适配器电压。此时SOC已约91%，电流缓降与高SOC电压分段调节一致；这与01:55接近零的事件分开分析。

## 持续监控与下一步

- 完整采集：睡眠间隔2秒，详情约每5轮及CPU异常转换时记录；详情轮耗时另记uptime窗口，实际周期略长。
- MSM请求采集：睡眠间隔1秒，双读请求、最终上限与LMH，当前窗口通常0–10ms量级；不是原子事务。
- 充电日志：每2秒读取已经启用的缓冲和charge_info；单次读取不是全量历史，不能据未捕获某行证明它没发生。
- 三项扩展任务持续到明确停止、进程退出或重启，分文件保留；原始10秒任务不停止，按原计划到期。
- 不增加负载、不修改模块配置、不停止任何控制方。本轮没有改变模块代码、commit、push或发布。

下一次自然事件优先核对：MSM请求与释放时刻、写入者调用证据；快充温度门控日志与CP退出/重新启动；buck使能及输入限流；SCMI限值和分簇热点。若需精确落名MSM写入进程，需要另行短时调用观测，当前没有开启该类trace。

## 2026-10-06 14:15连续观察复核

本次固定统计窗口为02:06:52–14:15:28（UTC+08:00），完整采集18974行；MSM轻量采集41903行，独立按文件顺序取完整CSV行。统计为采样记录数量，不是独立事件次数或精确限频持续时间。

### 模块状态与覆盖范围

- 18974行均为ARMED，rt_active/gpu_active均为1，ch_mode均为bypass；cpu_nolimit_temp始终51000，WTR始终1，boost始终1，force_active始终0。
- 配置SHA-256仍为4d435b215ee3ef6122f832a045f53ad26c2bcab45bc74edc392a7b79b1fefc01，与观察起点一致；现场run.sh哈希仍与正式包一致。
- 完整采集体感最高47.6°C、电池最高46.3°C，未跨CPU54°C、GPU55°C及充电50°C曲线切档点，亦未覆盖新的48°C快充退出。该窗口不能证明高温切档或保险丝通过。

### CPU：同一限制通路在不同档位复现

41903行MSM轻量记录中，565行至少一簇最终上限低于最高档：

| 分类 | 样本数 | 判定条件 |
|---|---:|---|
| MSM请求与终值吻合，LMH为最高档 | 371 | 前后请求和终值稳定，至少一簇MSM MAX请求等于较低终值 |
| MSM MAX释放，LMH与终值吻合 | 148 | 前后双簇限值稳定，MSM MAX为2147483647，LMH等于终值 |
| 其他/混合来源/轮内转换 | 46 | 尚不能用上述两类稳定条件归类 |

新证据也为2.7456/4.3968GHz组合定位到MSM性能接口：28行前后MSM MAX均为2745600/4396800，最终上限一致，LMH仍为3628800/4608000，MSM MIN同时为2112000/1862400。例如14:13:57、14:14:07。它与仅Prime降到4.1856GHz的片段属于同一接口的不同请求组合，提交进程仍需调用级证据。

完整采集中251行记录到CPU上限低于模块目标。不同采集器的样本不能逐秒强行对齐或合并成一个原子事件。

### GPU：共享冷却设备出现短暂更严档位

36行GPU最终上限低于模块目标1.2GHz，数值包括422、578、726、826、902MHz；每行type=gpu冷却设备分别为state11/8/6/5/4，type=kgsl均为0。

这些行的合成体感均低于模块55°C切档点，模块仍active，配置也未变化。源码每轮要求gpu state0，但实际共享节点会短暂成为更严档位。后续恢复1.2GHz。因此这是共享GPU控制路径短暂不符合模块目标的观测；外部写入者及其策略尚未取得调用证据，不能自动落名为mi_thermald。

### 充电：原事件推断保留，长时低电流不并入热回落

01:55原事件的48°C退出与约46°C重新进入模型仍由设备温度表、指令和旧采样共同支持，尚缺该次事件日志。此后连接期间电池温度没有再次达到48°C，没有新增等价高温事件闭环。

扩展窗口中接电时SOC为85–100%；02:32:14断开、02:45:38再次接电，11:39:00后USB online持续为0。大部分低净电池电流记录发生在接近充满或已满阶段，不能直接当成新的热限流故障。

### 状态与下一步

14:16现场状态仍ARMED；CPU上限3.6288/4.608GHz、GPU1.2GHz，USB online=0。三项持续采集仍在运行，未改模块配置或代码，未启用调用追踪。

优先待闭环：MSM请求提交进程；GPU共享节点写入者；自然再次跨48°C时快充退出/恢复日志。设备长时统计保存于analysis-20261006-afternoon.json，仓库归档见data/module-runtime/20261006/followup-1415.json及followup-examples.csv。

## 2026-10-06控制节点与快充门控复核

本节沿模块运行观察继续，只读检查设备驱动、厂商Perf配置、原厂thermal.dump和已有perflock记录，并做离线指令回放。证据在data/module-runtime/20261006/control-paths/，完整驱动/库/原始记录保留在设备`/data/local/tmp/thermal_work/control-paths-20261006/`。

### 充电48°C：软件门控位于快充状态机

已核验的链路：

```text
strategy_class_fg_ops_get_temperature（0.1°C）
  -> mca_quick_charge_can_tbat_do_charge：整数除10，按°C查温度段
  -> 温度段max_current=0：清fast-charge标志并返回-1
  -> monitor_work：非0返回进入stop_charging
  -> 两路platform_class_cp_set_charging_enable(..., 0)
  -> 降适配器请求电压，清理快充状态并恢复相应buck控制
```

关键指令：温度转换0x83dc–0x8400；max_current判断0x8454/0x8458；0电流分支0x84f0–0x853c；调用门控0x2158；停止路径0x1eec；两路CP关闭0x4ecc/0x4ed8。停止函数通常把目标电压设为9000mV，部分类型分支为5000mV，并在0x5080请求适配器更新。01:56现场USB电压8.604V与退出后较低电压拓扑相符，首次退出事件仍未取得现场日志。

这不是48°C的硬件OTP证明，而是本机快充驱动的温度许可判断。模块的WTR作用在mca_charger_thermal投票；curr_max的force覆盖作用在另一条总电流选举。门控直接读温度段的max_current，没有从模块配置或force_val取得允许温度，故这两种动作不能自动跳过门控。

#### 本地/global表与状态回差

本机电芯字符串为atl，batt_para选择项为`0, atl, batt_para_atl`。驱动parse_batt_info存在按硬件区域选择`mca_quick_charge_batt_para_gbl`的路径；本地与global的ATL热端均为`48, 65535, 2, 0, 0, ...`。是否实际进入区域切换分支仍没有运行时指针证据，但不会改变本次核实的热端边界。

`temp_para1`是另一张低温端/电流不同的策略表，不能只因为它也含48°C就认定当前在用该表。当前门控回放使用与电芯相符的两张ATL表。

新增`scripts/replay_quickcharge_gate.py`核对原始KO SHA-256后，从实际AArch64指令窗口0x83a4执行到返回清理前0x84c0。使用合成驱动结构/温度表内存，显式替代读温度、日志和FG fast-charge调用；没有写真实节点，不执行完整充电状态机。

两张表各10项通过：

| 条件 | 回放结果 |
|---|---|
| 正常运行，47.9°C | 允许 |
| 正常运行，48.0/48.1°C | 拒绝，进入热端索引并记录升温方向 |
| 已在热端回差状态，47.9/46.3/46.0°C | 仍拒绝 |
| 同样回差状态，45.9/45.0°C | 允许，转回较冷温度段 |
| 回差方向已经清除，47.0°C | 可允许 |

因此原事件45.9°C恢复符合热端`T < 48 - 2`比较；**恢复条件依赖保存的温度段、方向及调用状态，不是任何重新开始充电都固定要求低于46°C**。

本次没有在现有quick_charge sysfs属性和已检查sysfs_store实现中找到可直接设置这张ATL温度许可表的入口。mode_enable、cp_path_enable、current_limit、vstep等是其他参数，不能由名字推导会抬高门控温度。live DT属性是启动/探测期配置输入；仅修改模块曲线不会改驱动已解析的温度段。

### CPU：独立QoS请求与厂商UI性能提示

| 节点/来源 | 作用 | 与模块的关系 |
|---|---|---|
| type=cpu-cluster0/1的cur_state | 冷却设备各自更新CPU MAX请求 | 模块当前持有其中两路 |
| /sys/kernel/msm_performance/parameters/cpu_max_freq | 本机每CPU独立MAX请求，取较严聚合 | 模块写冷却设备0不能撤掉它 |
| 同目录cpu_min_freq | 每CPU独立MIN请求 | 能和较低MAX同时出现，表示性能区间而非单纯降温 |
| /sys/class/thermal/thermal_message/cpu_limits | 小米热接口的独立请求 | 不等同于MSM请求 |
| /sys/kernel/lmh_stats_*/dcvsh_freq_limit | SCMI固件最近上限通知读回 | 不是可写解除节点，不含固件赢家原因码 |
| policy*/scaling_max_freq | 最终策略上限读回；写入改变用户约束 | 不是所有MAX客户的总开关 |

厂商`targetresourceconfigs.xml`将Major=0x2、Minor=0x0/0x1分别映射到MSM cpu_min_freq/cpu_max_freq，覆写common配置中的旧路径。当前Perf HAL进程3769已加载本机libqti-perfd.so，并含PERFLOCKSD线程；这证明该服务具有这条提交路径，不等于已捕获具体某次MAX写入。

#### 2.7456/4.3968GHz组合的上游线索

`perfboostselection.xml`针对canoe的Hint `0x11a0`：Type1标注下拉状态栏、Type2解锁、Type10横屏进入最近任务、Type11手势动画。这组配置使用旧式CPU频率参数，Type1/2/11的参数为：

- Big MAX=2707；Big MIN=2035；Prime MIN=1766；Prime MAX=0xEFFF。
- 本机helper路径存在乘1000和`find_next_cpu_frequency`向上取可用频率的步骤。
- 用捕获的普通可用频率表预测：2707MHz→2745600kHz，2035MHz→2112000kHz，1766MHz→1862400kHz；很大的Prime旧式值也会落在普通表末档4396800。
- 四个值与现场MSM MAX/MIN组合完全吻合。Prime的0xEFFF完整解析和运行中的Perf频率缓存仍需证据，预测文件显式记录该边界。

本轮又发现系统原本存在`/proc/perflock_records`。读取的2048条记录原文时间是UTC，已转换为UTC+08:00再和CPU采样对齐。14:11:02–14:39:05窗口中，6个相同MSM双簇组合样本附近均有小米`uniperf-service`（PID3788）的性能提示；例如14:13:56取得`0x11a0 Type1`、14:14:06取得`Type11`，对应14:13:57/14:14:07的MSM组合。

这是**UI性能提示→Perf服务→MSM请求**的强支持线索，足以把此类组合与单纯热降频分开；但record只含客户端、hint、handle和时间，缺少频率payload，同时存在其他提示。因此不把时间/配置吻合当成精确setter调用证据，也不能把Prime单独4.1856GHz的所有记录归给这组UI提示。

#### 本机BOLT布局的符号判读

libqti-perfd.so经过代码重排，objdump对PLT和冷段的就近符号标签可能错位。本轮按ELF的PLT机器指令解析GOT，再对照`.rela.plt`定位真实调用：0xa92a8是SecInt::Multiply，0xa9260是find_next_cpu_frequency，0xa9440是getCpuCappedMaxFreqVal，0xa9488是update_freq_node，0xa97b8/0xa97d0是__open_2/__write_chk。不能照显示的最近符号名把这些调用误读成C++流操作或其他方法。

### GPU：同一个冷却设备状态被两方使用

本机qti_devfreq_cdev.ko在probe为type=gpu注册**一条**DEV_PM_QOS_MAX_FREQUENCY请求；setter读取freq_table[state]，更新此请求，成功后保存cur_state。getter只读保存的单个cur_state。公开固定提交源码和本机KO指令一致支持这个结构；不据此宣称整个运行内核与公开提交构建一致。

thermal_sysfs的cur_state_store调用这个setter，参数没有写入者身份。因此模块和原厂往同一个type=gpu节点写不同state，是**共享同一个请求的状态改写**，不是模块获得了专属GPU请求。state0只放宽这一路，不撤销kgsl或其他GPU约束。

#### 时间、档位与原厂决策逐点对齐

36个较低GPU上限样本都在前后3秒内找到原厂thermal.dump同state的MONITOR-GPU/VIDEO-MONITOR-GPU/CLASS0-MONITOR-GPU记录：

| 本地时间 | 原厂段/state | 实际共享节点state/上限 |
|---|---|---|
| 13:48:53–13:48:54 | CLASS0-MONITOR-GPU，4 | 4 / 902MHz |
| 14:11:03 | MONITOR-GPU，6 | 6 / 726MHz |
| 14:14:04 | MONITOR-GPU，6 | 6 / 726MHz |
| 14:14:08 | CLASS0-MONITOR-GPU，4 | 4 / 902MHz |

mi_thermald（PID3949）的FD107指向该type=gpu的cur_state，flags=0400002，访问模式为可读写；这与场景表和36个同档位日志共同强支持原厂输出在改写模块节点。仍未取得逐次write/setter调用，所以保留调用级边界。

模块源码每轮约2秒重写GPU state，而原厂MONITOR-GPU轮询通常1秒，场景切换也会输出新state。两方写入会留下短暂较严窗口；单纯把模块重写更快只会缩小窗口，不形成节点归属协议。

#### GPU单位与旁路

qti_devfreq_cdev的probe以`ceil(OPP Hz/1000)`构建内部表，QoS请求使用kHz；外部max_gpuclk以及模块GPU曲线使用Hz，state是档位索引。单位不同不能混写。

另外本机Perf target配置将一个GPU MAX资源映射到`/sys/class/kgsl/kgsl-3d0/gmu/dcvs_tunables/max_freq_mhz`，它使用MHz。现场读到-1，尚未观察到它导致本次36个回落样本。Perf HAL还持有max_gpuclk的FD27，但flags=02400000为只读，不能把这个FD当成写入证据。

### 本轮观测状态与后续闭环

- 原三项持续采集没有停止；新增只读增量采集`perflock_records_observe.sh`每20秒保存系统已有record。没有启用trace、修改日志等级或设置属性。record时间为UTC，分析时转换。
- 一次150秒服务关联短采集完成，没有新捕获；不把空窗口当成该路径不存在。另一次初始短探针因超时终止，原持续任务不受影响。
- 配置哈希不变；模块代码、安装目录和性能/温控控制节点未修改。没有commit/push/发布。
- 20项门控指令回放、36个GPU日志对齐是本轮新增的可复核结果；并非高温硬件验收或精确写入者trace。

后续优先：把MSM请求、perflock客户端/handle/资源payload和setter连接；GPU写入者调用闭环；自然再次跨48°C时捕获温度段拒绝、CP停用、适配器退压和恢复（18:52–19:10已捕获三次，判定行本身仍缺，见文末同日章节）。工程上分别协调Perf的独立上限、GPU共享节点的原厂输出和充电状态机温度许可，不能把三者当成一个开关处理。

## 后续工程产物

2026-10-06已将观测推进为可复算工程原型：BAA运行更新到许可字段的24项合成回放、本机white-box配置路径、105文件GPU候选、4个UI提示CPU MAX最小候选及43项正反例。新增结果与有限许可/部署恢复边界统一见[strategy-engineering.md](strategy-engineering.md)。本页保留上述各采样窗口原始范围。

## 2026-10-06 48°C门控真机跨越与接管可行性

18:45–19:12一次连续充电中，电池三次自然跨越48°C。本轮新增1秒充电采样、0.5秒CPU钳位采样和dmesg跟随，均只读；模块v2.0.8全程ARMED/bypass，force_active恒为0。证据见[data/charge-gate/20261006](../data/charge-gate/20261006/README.md)。

### 退出：三次实测时序

三次退出时电池温度为48.1、48.0、48.0°C，动作顺序一致：

| 相对时间 | 事件（首次退出18:52:38） |
|---|---|
| 0 | 电池48.1°C，stage 2，电池约-11A，VBUS约18.6V，CP die约94°C |
| +0.33s | `mca_quick_charge_stop_charging:574`（dmesg E级） |
| +0.68s | buck `input_suspend 0`，`input_limit 1000` |
| +1.2s | 电池电流短暂转正，VBUS降至约8.9V |
| +1.4s | buck `input_limit 1600` |
| +3.5s | `start_charging:1718 temp range invalid`，此后每10–30秒重复 |

退出后由buck维持约2.6A，CP die在约1分钟内从94°C降至约51°C。

1718行由`start_charging`在0x9868调用`can_tbat_do_charge`（w1=1）返回非0时打印；monitor路径0x2158返回非0时打印的是3022行并跳到停止处理。真机两条均与此吻合：先由监视路径停止，再由重试启动打印1718。判定行（3022、select_stage）是I级，只进MCA环日志，而环日志在事件瞬间出现1–2秒缓冲空洞（18:52:38.157–18:52:40.003），本轮仍未抓到判定行本身；停止时刻由dmesg E级与1秒电气量共同确认。

### 再进入：同会话回差与重插清零

| 场景 | 电池温度 | 结果 |
|---|---|---|
| 同一USB会话降温 | 46.3°C（18:56:26） | 仍拒绝 |
| 同一USB会话降温 | 45.9°C首次出现（18:57:22） | 约6秒后切CP：buck挂起、请求16268mV/2000mA，随后爬升至-8.9A |
| 断开30秒后重插 | 47.9°C（19:00:27） | 无1718拒绝，直接进入CP，19:00:53在48.2°C再次退出 |
| 断开约40秒后重插 | 46.8°C（19:08:32） | 无1718拒绝，直接进入CP；首次启动出现`1773 open path fail`，0.6秒后重试成功 |

同会话45.9允许/46.0拒绝，与此前10项门控回放一致：0.1°C读数先除10截断，再在热端状态比较`T < 48 - 2`。重插后46.8°C、47.9°C直接获准，说明热端回差状态随USB会话清除，新会话只受48°C热端约束。本轮未定位清除该状态的具体函数，这是观察结论，不是指令级证明。

全程curr_max赢家为jeita（10170、12204、12400、17600四种值），thermal客户en=0；模块持续写wired_thermal_remove=1，与退出、再进入均无对应变化。门控不经过votable，模块现有限流手段不能改变它。

### 驱动表：当前在用节点

驱动probe节点为`mca_strategy_quick_charge`，`batt_para`选择`0, atl, batt_para_atl`。该节点ATL表最高快充段为[40,48) 18400mA，热端为`48, 65535, 2, 0, 0`（第3列2即降温回差）。候选节点`mca_quick_charge_batt_para_gbl`的ATL表分段不同（最高快充段[43,48)），热端相同。现场第1步记录曾误把gbl表当作在用表，数据目录README已标注更正。

### 接管可行性：两条路线的只读结论

用户目标是在48–52°C区间保留快充许可，再由模块电流曲线限流。修改对象应是在用ATL表：最高快充段上界48改为52，热端下界48改为52，回差字段保持。本轮只做可行性检查，没有生成或刷入任何候选。

运行时内核模块改表：当前条件下不可行。

- 用户态没有内核内存通道：`/proc/kcore`、`/dev/kmem`、`/dev/mem`均不存在。
- 原厂模块vermagic为`6.12.69-android16-6-4k SMP preempt mod_unload modversions aarch64`，MODVERSIONS生效；设备上只有modules.dep/alias/load，没有Module.symvers。自编译模块无法取得与该构建一致的符号CRC，加载会被拒绝。
- `MODULE_SIG_FORCE`未设置，`MODULE_SIG_PROTECT`已启用但保护名单内容未读到；quickchg被多个模块依赖，充电中卸载重载原厂模块的可行性未确认。
- 符号地址需临时放开`kptr_restrict`才能读取；本轮读取后已恢复为2。

修改dtbo：技术上可行，但属于持久分区修改，本轮未推进。

- dtbo_a镜像（DT表头魔数`d7b7ab1e`）中`batt_para_atl`出现16次、`mca_quick_charge_batt_para_gbl`出现6次；vendor_boot_a中均为0次。温度表来自dtbo覆盖层。
- 多次出现说明dtbo含多个硬件变体条目；本机实际应用哪一条尚未确认，改写前必须先解包并按board/msm-id匹配。
- 当前`androidboot.vbmeta.device_state=unlocked`、`verifiedbootstate=orange`。推断：已解锁状态下AVB校验失败不阻止启动，改写后的dtbo可被加载；该推断尚未实测。
- 风险性质不同于运行时改表：覆盖层写坏可能导致无法正常启动，需要电脑fastboot刷回原镜像恢复。dtbo_a、dtbo_b、vendor_boot_a原始镜像已只读备份两份，SHA-256见数据目录。
- 工具缺口：当前Linux工具环境没有dtc、mkdtimg或fdt库。

社区方案对照：本轮回复中曾提到社区有重刷dtbo的做法，但没有实际执行检索，也没有取得可引用来源；本节结论只依据本机镜像和启动参数。社区对照仍待按community-research.md的来源规则另行检索。

### CPU：充电期间的钳位来源

18:44–19:12的2.3秒采样与0.5秒采样显示：模块运行侧体感46–51°C，低于54°C切档点，簇上限始终state 0；MSM请求只在18:45:14出现一次Prime 4185600，其余为释放哨兵。LMH只在簇内核心Tj约90°C以上时短暂钳位：大簇18:52:22–30降至3302400–3398400kHz（CPU热点93.4°C），Prime在3763200–4512000kHz间数次出现，每次持续数秒。Prime实际频率196个0.5秒样本中191个为883200kHz，大簇多在1.5–2.5GHz，属于负载低而非持续上限。用户体感的降频没有对应到具体时刻，调度侧uclamp和场景策略本轮未采集。

### 状态

充电接管研究在此暂停：门控位置、真机时序、会话回差和两条接管路线的可行性边界已归档；未生成dtbo或内核模块候选，未改任何分区和驱动内存。后续如重启，先在community-research.md规则下检索社区dtbo方案，再解包本机dtbo确认在用条目。
