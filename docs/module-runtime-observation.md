# 模块运行中的短时限频与充电回落

## 当前结论速览

观察时间为2026-10-06（Asia/Shanghai），模块v2.0.8运行中，只读采样、读取已启用的充电日志，并对设备驱动副本反汇编。证据入口：[本轮数据](../data/module-runtime/20261006/README.md)、[48°C门控跨越](../data/charge-gate/20261006/README.md)。模块约定见[module-v2.md](module-v2.md)，独立上限与SCMI边界见[lmh-mechanism.md](lmh-mechanism.md)，投票类型见[charging-voter.md](charging-voter.md)。

1. Prime的4.1856GHz短时上限至少出现两种观测链：MSM性能接口提交4.1856GHz而LMH仍报4.608GHz；另一些片段MSM请求撤回而LMH本身报4.1856GHz。相同档位不能代表同一来源。
2. 2.7456/4.3968GHz双簇组合来自MSM性能接口，上游是厂商UI性能提示（canoe Hint 0x11a0）经Perf服务提交，不是热降频。
3. GPU的type=gpu冷却设备只有一条QoS请求，模块与mi_thermald共写同一个cur_state；模块重写得再快也只能缩小原厂更严档位的窗口，不形成节点归属。
4. 快充时电池到48°C附近的充电骤降，与本机快充策略的48°C退出边界、降温回差吻合；这时JEITA总电流投票可以不变，它不能说明快充路径是否还在工作。
5. 48°C快充门控在快充状态机内，不经votable；模块放行（WTR）和`curr_max`的force覆盖都绕不过它，也不等于接管快充状态机。
6. 高SOC阶段另有电压分段调节；不能把接近充满时的电流缓降并入48°C退出事件。
7. 真机三次跨越48°C：同会话45.9°C恢复，重插后46.8/47.9°C直接恢复快充，回差随USB会话清除。运行时内核模块改表在本机不可行；dtbo改表技术可行但需持久分区修改，未生成候选，充电接管研究暂停。
8. Joyose游戏加速明文云配置的默认前台场景结束时把两簇上限设为3513600/4185600、进入时cluster0为2745600，是第2条MSM请求的来源候选，尚未与MSM请求同时观察，见[cloud-control.md](cloud-control.md)文末。

## CPU：限制通路

本机`msm_performance.ko`的接口语义：

- `get_cpu_max_freq`（.text+0x7e8）读取本驱动的per-CPU保存值，不是简单转抄`scaling_max_freq`。
- `set_cpu_max_freq`（.text+0x8d0）解析CPU:值、保存该值，并在0xae4调用`freq_qos_update_request`。
- `freq_qos_request_init`在0x6ac为MAX类型注册请求，默认0x7fffffff；读到`2147483647`即该MAX客户初始化/释放的哨兵，不是硬件频率。
- 原始模块SHA-256：`04a17126118e01957e33b4417c696607be5e1c840d9f87b55394c0594c20abc9`。

MSM的MAX请求与MIN请求可同时出现（如2745600/4396800配2112000/1862400），表示性能区间而非单纯降温。SCMI事件本身没有固件赢家/触发原因码，与LMH上报吻合的片段不能进一步断言由哪种温度、电流或固件限制器触发；不从频率数值反推固件来源编号。充电期间LMH只在簇内核心Tj约90°C以上时短暂钳位，每次数秒。

| 节点/来源 | 作用 | 与模块的关系 |
|---|---|---|
| type=cpu-cluster0/1的cur_state | 冷却设备各自更新CPU MAX请求 | 模块当前持有其中两路 |
| /sys/kernel/msm_performance/parameters/cpu_max_freq | 本机每CPU独立MAX请求，取较严聚合 | 模块写冷却设备0不能撤掉它 |
| 同目录cpu_min_freq | 每CPU独立MIN请求 | 能和较低MAX同时出现，表示性能区间而非单纯降温 |
| /sys/class/thermal/thermal_message/cpu_limits | 小米热接口的独立请求 | 不等同于MSM请求 |
| /sys/kernel/lmh_stats_*/dcvsh_freq_limit | SCMI固件最近上限通知读回 | 不是可写解除节点，不含固件赢家原因码 |
| policy*/scaling_max_freq | 最终策略上限读回；写入改变用户约束 | 不是所有MAX客户的总开关 |

厂商`targetresourceconfigs.xml`将Major=0x2、Minor=0x0/0x1分别映射到MSM cpu_min_freq/cpu_max_freq，覆写common配置中的旧路径。Perf HAL进程加载本机libqti-perfd.so并含PERFLOCKSD线程，具有这条提交路径。

### UI性能提示：2.7456/4.3968GHz组合的上游

`perfboostselection.xml`针对canoe的Hint `0x11a0`：Type1标注下拉状态栏、Type2解锁、Type10横屏进入最近任务、Type11手势动画。这组配置使用旧式CPU频率参数，Type1/2/11的参数为：

- Big MAX=2707；Big MIN=2035；Prime MIN=1766；Prime MAX=0xEFFF。
- 本机helper路径存在乘1000和`find_next_cpu_frequency`向上取可用频率的步骤。
- 用普通可用频率表预测：2707MHz→2745600kHz，2035MHz→2112000kHz，1766MHz→1862400kHz；很大的Prime旧式值也会落在普通表末档4396800。四个值与现场MSM MAX/MIN组合完全吻合。Prime的0xEFFF完整解析和运行中的Perf频率缓存仍需证据。

系统原有`/proc/perflock_records`，记录时间是UTC，与CPU采样对齐前要转换成UTC+08:00。相同MSM双簇组合样本附近均有小米`uniperf-service`的0x11a0提示（Type1、Type11）。这是UI性能提示→Perf服务→MSM请求的强支持线索；record只含客户端、hint、handle和时间，缺少频率payload，同时存在其他提示，因此不当成精确setter调用证据，也不能把Prime单独4.1856GHz的所有记录归给这组UI提示。

### libqti-perfd.so的BOLT布局

libqti-perfd.so经过代码重排，objdump对PLT和冷段的就近符号标签可能错位。要按ELF的PLT机器指令解析GOT，再对照`.rela.plt`定位真实调用：0xa92a8是SecInt::Multiply，0xa9260是find_next_cpu_frequency，0xa9440是getCpuCappedMaxFreqVal，0xa9488是update_freq_node，0xa97b8/0xa97d0是__open_2/__write_chk。不能照显示的最近符号名把这些调用误读成C++流操作或其他方法。

## GPU：同一个冷却设备状态被两方使用

本机qti_devfreq_cdev.ko在probe为type=gpu注册**一条**DEV_PM_QOS_MAX_FREQUENCY请求；setter读取freq_table[state]，更新此请求，成功后保存cur_state。getter只读保存的单个cur_state。thermal_sysfs的cur_state_store调用这个setter，参数没有写入者身份。因此模块和原厂往同一个type=gpu节点写不同state，是共享同一个请求的状态改写，不是模块获得了专属GPU请求。state0只放宽这一路，不撤销kgsl或其他GPU约束。

模块GPU曲线未切档时观察到36个更严的GPU上限样本（422–902MHz），都在前后3秒内对上原厂thermal.dump同state的MONITOR-GPU/VIDEO-MONITOR-GPU/CLASS0-MONITOR-GPU记录；mi_thermald的一个FD以可读写方式指向该type=gpu的cur_state。这强支持原厂输出在改写模块节点，仍未取得逐次write/setter调用。原厂MONITOR-GPU轮询通常1秒，场景切换也会输出新state，两方写入会留下短暂较严窗口。

单位：qti_devfreq_cdev的probe以`ceil(OPP Hz/1000)`构建内部表，QoS请求使用kHz；外部max_gpuclk以及模块GPU曲线使用Hz，state是档位索引，不能混写。本机Perf target配置另把一个GPU MAX资源映射到`/sys/class/kgsl/kgsl-3d0/gmu/dcvs_tunables/max_freq_mhz`（MHz），现场读到-1，未观察到它导致回落；Perf HAL持有max_gpuclk的只读FD，不能当成写入证据。

## 充电：48°C快充门控

已核验的链路：

```text
strategy_class_fg_ops_get_temperature（0.1°C）
  -> mca_quick_charge_can_tbat_do_charge：整数除10，按°C查温度段
  -> 温度段max_current=0：清fast-charge标志并返回-1
  -> monitor_work：非0返回进入stop_charging
  -> 两路platform_class_cp_set_charging_enable(..., 0)
  -> 降适配器请求电压，清理快充状态并恢复相应buck控制
```

关键指令：温度转换0x83dc–0x8400；max_current判断0x8454/0x8458；0电流分支0x84f0–0x853c；调用门控0x2158；停止路径0x1eec；两路CP关闭0x4ecc/0x4ed8。0x8574–0x8588读取旧温度段下界与low_hys，降温时检查`T < old_low - low_hys`。停止函数通常把目标电压设为9000mV，部分类型分支为5000mV。

这不是48°C的硬件OTP，而是本机快充驱动的温度许可判断。模块的WTR作用在mca_charger_thermal投票；curr_max的force覆盖作用在另一条总电流选举。门控直接读温度段的max_current，没有从模块配置或force_val取得允许温度，故这两种动作都跳不过门控。

- `battery/temp`的驱动和快充检查都调用`strategy_class_fg_ops_get_temperature`；另有原始温度、热温度和pack温度节点，不能混用。
- `usb_psy_get_prop`的current_now分支在0x40e8调用`platform_class_buckchg_ops_get_bus_curr`，只取得buck侧电流。CP充电时可出现USB current_now=0而电池仍明显充电，该节点与USB电压的乘积不能当成总适配器输入功率。
- live DT里`temp_para1`（10≤T<48°C允许12000mA）是另一张低温端/电流不同的策略表，不能只因为它也含48°C就认定当前在用它。

### 驱动表：当前在用节点

驱动probe节点为`mca_strategy_quick_charge`，本机电芯字符串为atl，`batt_para`选择`0, atl, batt_para_atl`。该节点ATL表最高快充段为[40,48) 18400mA，热端为`48, 65535, 2, 0, 0`（第3列2即降温回差）。候选节点`mca_quick_charge_batt_para_gbl`的ATL表分段不同（最高快充段[43,48)），热端相同；驱动parse_batt_info有按硬件区域选它的路径，是否实际进入该分支没有运行时证据，不改变热端边界。

现有quick_charge sysfs属性和已检查的sysfs_store实现里没有可直接设置这张ATL温度许可表的入口；mode_enable、cp_path_enable、current_limit、vstep等是其他参数，不能由名字推导会抬高门控温度。live DT属性是启动/探测期配置输入；只改模块曲线不会改驱动已解析的温度段。

### 门控回放

`scripts/replay_quickcharge_gate.py`核对原始KO SHA-256后，从实际AArch64指令窗口0x83a4执行到返回清理前0x84c0，使用合成驱动结构/温度表内存，不写真实节点、不执行完整充电状态机。两张ATL表结果相同：

| 条件 | 回放结果 |
|---|---|
| 正常运行，47.9°C | 允许 |
| 正常运行，48.0/48.1°C | 拒绝，进入热端索引并记录升温方向 |
| 已在热端回差状态，47.9/46.3/46.0°C | 仍拒绝 |
| 同样回差状态，45.9/45.0°C | 允许，转回较冷温度段 |
| 回差方向已经清除，47.0°C | 可允许 |

0.1°C读数先除10截断，再在热端状态比较`T < 48 - 2`。恢复条件依赖保存的温度段、方向及调用状态，不是任何重新开始充电都固定要求低于46°C。

## 48°C门控真机跨越与接管可行性

一次连续充电中电池三次自然跨越48°C（48.1、48.0、48.0°C），模块全程ARMED/bypass、force_active恒为0。时序与读数见[data/charge-gate/20261006](../data/charge-gate/20261006/README.md)。

### 退出

三次动作顺序一致：约0.3秒后dmesg出现`mca_quick_charge_stop_charging:574`（E级），buck随即`input_suspend 0`、`input_limit 1000`再到1600，VBUS从约18.6V降到约8.9V；约3.5秒起`start_charging:1718 temp range invalid`每10–30秒重复。退出后由buck维持约2.6A，CP die在约1分钟内从约94°C降到约51°C。

1718行由`start_charging`在0x9868调用`can_tbat_do_charge`（w1=1）返回非0时打印；monitor路径0x2158返回非0时打印的是3022行并跳到停止处理，即先由监视路径停止，再由重试启动打印1718。判定行（3022、select_stage）是I级，只进MCA环日志，而环日志在事件瞬间有1–2秒缓冲空洞，判定行本身没有抓到；停止时刻由dmesg E级与1秒电气量共同确认。

### 再进入：同会话回差与重插清零

同一USB会话降温时46.3°C仍拒绝、45.9°C首次出现后约6秒切回CP，与门控回放一致。断开30–40秒后重插，47.9°C、46.8°C都无1718拒绝、直接进入CP：热端回差状态随USB会话清除，新会话只受48°C热端约束。清除该状态的具体函数未定位，这是观察结论，不是指令级证明。重插首次启动可能出现`1773 open path fail`，0.6秒后重试成功。

全程curr_max赢家为jeita（10170、12204、12400、17600），thermal客户en=0；模块持续写wired_thermal_remove=1，与退出、再进入均无对应变化。

### 接管可行性：两条路线的只读结论

目标是在48–52°C区间保留快充许可，再由模块电流曲线限流；具体温度边界须先经用户批准。修改对象应是在用ATL表：最高快充段上界48改为52，热端下界48改为52，回差字段保持。没有生成或刷入任何候选。

运行时内核模块改表：当前条件下不可行。

- 用户态没有内核内存通道：`/proc/kcore`、`/dev/kmem`、`/dev/mem`均不存在。
- 原厂模块vermagic为`6.12.69-android16-6-4k SMP preempt mod_unload modversions aarch64`，MODVERSIONS生效；设备上只有modules.dep/alias/load，没有Module.symvers。自编译模块无法取得与该构建一致的符号CRC，加载会被拒绝。
- `MODULE_SIG_FORCE`未设置，`MODULE_SIG_PROTECT`已启用但保护名单内容未读到；quickchg被多个模块依赖，充电中卸载重载原厂模块的可行性未确认。
- 符号地址需临时放开`kptr_restrict`才能读取，读完要恢复为2。

修改dtbo：技术上可行，但属于持久分区修改，未推进。

- dtbo_a镜像（DT表头魔数`d7b7ab1e`）中`batt_para_atl`出现16次、`mca_quick_charge_batt_para_gbl`出现6次；vendor_boot_a中均为0次。温度表来自dtbo覆盖层。
- 多次出现说明dtbo含多个硬件变体条目；本机实际应用哪一条尚未确认，改写前必须先解包并按board/msm-id匹配。
- 当前`androidboot.vbmeta.device_state=unlocked`、`verifiedbootstate=orange`。推断：已解锁状态下AVB校验失败不阻止启动，改写后的dtbo可被加载；该推断尚未实测。
- 风险性质不同于运行时改表：覆盖层写坏可能导致无法正常启动，需要电脑fastboot刷回原镜像恢复。dtbo_a、dtbo_b、vendor_boot_a原始镜像已只读备份两份，SHA-256见数据目录。
- 工具缺口：当前Linux工具环境没有dtc、mkdtimg或fdt库。

社区重刷dtbo的做法没有实际检索，也没有可引用来源；本节结论只依据本机镜像和启动参数。

## 仍开放

- MSM请求提交进程与上层策略：没有调用级证据（FD瞬时检查未抓到写入者；Scene`dynamic_control=false`、`qc_booster=false`，进程存在不构成归因）。把MSM请求、perflock客户端/handle/资源payload和setter连起来需要短时调用观测，尚未开启该类trace。
- GPU共享节点写入者的逐次调用证据。
- 48°C判定行（3022、select_stage）本身。
- 充电接管研究如重启：先按community-research.md的来源规则检索社区dtbo方案，再解包本机dtbo确认在用条目。
- 工程上分别协调Perf的独立上限、GPU共享节点的原厂输出和充电状态机温度许可，不能把三者当成一个开关处理。离线工程原型与有限许可边界见[strategy-engineering.md](strategy-engineering.md)。
