# 控制方关系图（谁管什么、怎么互相影响）

## 当前结论速览

模块验收见[safety-audit.md](safety-audit.md)，固件细节见[lmh-mechanism.md](lmh-mechanism.md)。

### CPU与GPU

| 层次 | 观测/控制 | 判读 |
|---|---|---|
| 模块CPU曲线 | cpu_nolimit_temp与cpu-cluster0/1 state | 替代原厂SS路径后自施上限，其他客户仍可更严 |
| 最终CPU策略 | scaling_max_freq | 多条FREQ_QOS_MAX等约束的聚合结果，不给出唯一来源 |
| 固件上报 | lmh_stats/dcvsh_freq_limit | 最近收到的SCMI性能域上限；通知不含选中限制器原因 |
| 固件PLM | R=上报、T=直接目标 | 来源3/6同时影响两者；20直接进入R；详见固件专题 |
| 温度阈值 | dynamic_tj与cpu-hw-trip-0/1 | dynamic_tj只存值，由mi_thermald传播到CPU/GPU/NSP共17个trip；直写cpu-hw-trip只影响CPU |
| GPU | type=gpu与type=kgsl、max_gpuclk | 模块持有其中一路；场景/其他约束可能改变最终上限 |
| 频率读取 | scaling_cur/cpuinfo_cur与PMU cycles | 本机两者都读出调度请求；约90°C后PMU实测低于请求和LMH上报（见LMH专题），实际时钟以PMU计量 |

`scaling_max_freq`与LMH上报相等只能说明观测值吻合；数值、时间窗、其他客户请求和事件追踪需一并分析。热、电流等触发原因不是从相等关系直接推出。

模块写`cpu_nolimit_temp`后工厂SS档案不再施加（`thermal.dump`里`cpu_nolimit_temp`与SS决策吻合）。撤销（写0）后工厂表立刻回归，它比模块曲线严得多（体感45°C就给1324800）：`nolimit=0`且上限约1.3–1.7GHz，就是工厂表在限。

`/sys/kernel/msm_performance/parameters/cpu_max_freq`保存独立的per-CPU性能上限请求（msm_performance.ko的getter、setter与QoS注册路径已反汇编核验）。重复采样显示CPU6/7请求4185600、policy6为4185600，而LMH6前后均为4608000；另有MSM释放时LMH上报4185600并与最终上限吻合的样本。请求提交进程仍待调用级证据；Canoe UI提示0x11a0和现有perflock客户端记录为MSM双簇组合提供上游线索，仍缺payload/setter连接。

### 充电与保护

`curr_max`常规选举取最小值，force_active=1时强制客户端覆盖该台账；模块读取adapter作钳位。WTR撤销相关热投票和force覆盖是不同动作：

| 模式 | WTR | force_active |
|---|---:|---:|
| original | 0 | 0 |
| bypass | 1 | 0 |
| limit | 0 | 1（force_val已写入并核对） |

关闭、缺失读数、施加失败时尝试恢复original；恢复失败显示error。电池跳闸恢复充电，CPU/GPU曲线默认保留（FUSE_CPU_KEEP=0时撤）；CP die跳闸只恢复充电；re-arm按来源判定。控制分支解耦不等于芯片间没有热耦合。

`effective=DEBUG_FORCE_CLIENT`表示本模块在管充电；`effective`是thermal等其他投票者时，充电由工厂选举决定。

充电快充策略在48°C及以上有独立的0电流温度段，热端回差与实测降温恢复吻合；模块bypass只撤销特定投票，不接管快充状态机。USB current_now是buck侧电流，不能普遍代表CP充电时的总输入。GPU的type=gpu节点由一条QoS请求/单个state承载，原厂与模块共用；36个回落样本与ROM同档位输出对齐。详细时间窗、快充门控回放及归因边界见[module-runtime-observation.md](module-runtime-observation.md)。

### 场景

场景经sconfig选表；Scene等其他工具也可能提交CPU上限。判断谁在控制，优先证据是调用/请求与状态变化，频率数值匹配作为辅助。

charge场景的CPU天花板凉态2496000、30°C以上只有1785600。实测充电时`sconfig`停在0（normal），系统没有切到charge场景。各场景天花板见[daily-thermal-scenes.md](daily-thermal-scenes.md)。
