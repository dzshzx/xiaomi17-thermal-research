# 控制方关系图（谁管什么、怎么互相影响）

## 当前结论速览

核对基线：2026-10-05模块候选、已归档内核源码与PDP分析。模块验收见[safety-audit.md](safety-audit.md)，固件细节见[lmh-mechanism.md](lmh-mechanism.md)。

### CPU与GPU

| 层次 | 观测/控制 | 判读 |
|---|---|---|
| 模块CPU曲线 | cpu_nolimit_temp与cpu-cluster0/1 state | 替代原厂SS路径后自施上限，其他客户仍可更严 |
| 最终CPU策略 | scaling_max_freq | 多条FREQ_QOS_MAX等约束的聚合结果，不给出唯一来源 |
| 固件上报 | lmh_stats/dcvsh_freq_limit | 最近收到的SCMI性能域上限；通知不含选中限制器原因 |
| 固件PLM | R=上报、T=直接目标 | 来源3/6同时影响两者；20直接进入R；详见固件专题 |
| 温度阈值 | dynamic_tj与cpu-hw-trip-0/1 | dynamic_tj只存值，由mi_thermald传播到CPU/GPU/NSP共17个trip；直写cpu-hw-trip只影响CPU |
| GPU | type=gpu与type=kgsl、max_gpuclk | 模块持有其中一路；场景/其他约束可能改变最终上限 |
| 频率读回 | scaling_cur/cpuinfo_cur与PMU cycles | 本机两者都读回调度请求；约90°C后PMU实测低于请求和LMH上报（2026-10-07，见LMH专题），实际时钟以PMU计量 |

`scaling_max_freq`与LMH上报相等只能说明观测值吻合；数值、时间窗、其他客户请求和事件追踪需一并分析。热、电流等触发原因不是从相等关系直接推出。

### 充电与保护

`curr_max`常规选举取最小值，force_active=1时强制客户端覆盖该台账；模块读取adapter作钳位。WTR撤销相关热投票和force覆盖是不同动作：

| 模式 | WTR | force_active |
|---|---:|---:|
| original | 0 | 0 |
| bypass | 1 | 0 |
| limit | 0 | 1（force_val已写/读回） |

关闭、缺失读数、施加失败时尝试恢复original；恢复失败显示error。电池跳闸恢复充电，CPU/GPU曲线默认保留（FUSE_CPU_KEEP=0时撤）；CP die跳闸只恢复充电；re-arm按来源判定。控制分支解耦不等于芯片间没有热耦合。

场景经sconfig选表；Scene等其他工具也可能提交CPU上限。判断谁在控制，优先证据是调用/请求与状态变化，频率数值匹配作为辅助。

## 2026-10-06运行观察

本机`/sys/kernel/msm_performance/parameters/cpu_max_freq`保存独立的per-CPU性能上限请求。设备msm_performance.ko的getter、setter与QoS注册路径已反汇编核验。重复采样显示CPU6/7请求4185600、policy6为4185600，而LMH6前后均为4608000；另有MSM释放时LMH上报4185600并与最终上限吻合的样本。请求提交进程仍待调用级证据。

充电快充策略在48°C及以上有独立的0电流温度段，热端回差与本次降温恢复吻合；模块bypass只撤销特定投票，不接管快充状态机。USB current_now是buck侧电流，不能普遍代表CP充电时的总输入。GPU的type=gpu节点由一条QoS请求/单个state承载，原厂与模块共用；36个回落样本与ROM同档位输出对齐。CPU的Canoe UI提示0x11a0和现有perflock客户端记录为MSM双簇组合提供上游线索，仍缺payload/setter连接。详细时间窗、20项快充门控回放及归因边界见[module-runtime-observation.md](module-runtime-observation.md)。

## 研究过程与历史证据

> 目的：把 CPU 频率与充电电流这两条链上的**所有控制方**列清，便于判断"某个数值是谁写的"。
> 全部基于本机实测（2026-10-05）。

## 一、CPU 频率上限：一个节点，三个作者

对外只暴露一个值：`/sys/devices/system/cpu/cpufreq/policy0|6/scaling_max_freq`。
它的语义是 `min(所有 freq_qos MAX 请求)`，内核不区分来源。三个可能作者：

| 作者 | 施加方式 | 何时生效 |
|---|---|---|
| **mi_thermald**（工厂） | SS 表 → `cpu_limits` → 冷却设备 | 当"体感温度"档案**未被豁免**时 |
| **本模块**（运行曲线） | `cpu_nolimit_temp=51000` 豁免工厂表 + 自持 `cpu-cluster0/1` 冷却设备 | `ENABLE=1` 且 CPU 曲线允许持有时 |
| **LMH**（硬件） | 经 SCMI 直接压 `policy->max` | 结温(Tj)接近 `dynamic_tj` 时，**任何软件都拦不住** |

**关键机制**：模块写 `cpu_nolimit_temp=51000` 后，工厂 SS 档案不再施加（实测 `thermal.dump` 里
`cpu_nolimit_temp` 与 SS 决策吻合）。所以 ARMED 时**工厂表出局**，上限 = min(模块曲线, LMH)。

反过来，一旦模块**撤销** `nolimit`（写 0），工厂表立刻回归 —— 而工厂表比模块曲线**严得多**
（实测：体感 45°C 就给 `1324800`），于是 CPU 会从"不限"骤降到 1.3GHz。

## 二、充电电流：一个选举，多个投票者

节点是 debugfs 台账（**路径每次开机随机**）：

```
/dev/<随机>/<随机>/business-votable/curr_max/{force_val,force_active,status}
```

`status` 直接列出**全部投票者与结果**（实测）：

```
curr_max: anti_disconn  en=0 v=0
curr_max: third-party   en=0 v=0
curr_max: non_mi_pps    en=0 v=0
curr_max: thermal       en=1 v=500        <- 工厂热保护（当时正在限）
curr_max: channel       en=1 v=18400
curr_max: adapter       en=1 v=20000      <- 适配器能力
curr_max: jeita         en=1 v=12204
curr_max: sw_ocp        en=0 v=0
curr_max: effective=thermal type=Min v=500
```

- **聚合方式 = Min**（取最严）。
- **本模块的介入方式 = 覆盖选举**：写 `force_val=<曲线值>` + `force_active=1`，
  此时 channel/adapter/jeita 全被忽略，`effective=DEBUG_FORCE_CLIENT v=<值>`。
- 模块退出保护时写 `force_active=0`，选举恢复（上表就是 `force_active=0` 状态）。

同一台账还有 48 个投票点，与充电相关的还有：`input_voltage`、`input_suspend`、
`buck_input`、`quick_chg_en`、`term_curr/term_volt`、`soc_limit`、以及一批无线充条目。

## 三、本模块内部的状态机与保险丝

```
ARMED ──(保险丝触发)──> TRIPPED ──(re-arm 条件满足并保持)──> ARMED
```

两条保险丝，语义**不同**（2026-10-05 修正）：

| 保险丝 | 传感器 | 触发时的动作 |
|---|---|---|
| `FUSE_TEMP`（电池） | `/sys/class/power_supply/battery/temp` | **整机退让**：撤 CPU 曲线 + 撤 GPU 曲线 + 充电回原厂 |
| `TDIE_FUSE`（充电泵） | `/sys/class/xm_power/cp_master/tdie` | **只撤充电**；CPU/GPU 曲线保留 |

`tdie` 是**充电泵(CP)**的温度，由**充电**加热、与 CPU 温度无关。旧实现把它与电池保险丝
一视同仁，跳闸时把 CPU 曲线也撤了 → CPU 落工厂表 1.3~1.7GHz，
使"充电时跑高负载"不可能。已改为只撤充电（实测 19:16 起 `nolimit=51000` 得以保留）。

re-arm 也只等**触发它的那个条件**回落：`tdie` 触发等 `TDIE_REARM`，
`batt` 触发才等 `REARM_TEMP`。旧实现要求两者同时满足，而充电时电池常驻 44~46°C，
导致 tdie 早已回落却永远无法 re-arm。

## 四、场景（`sconfig`）：决定工厂表用哪一份

`sconfig` 选表，工厂表的 CPU 天花板差异极大（实测数据 `data/thermal-config/scenes/`）：

| 场景 | 凉态 CPU 天花板 | 备注 |
|---|---|---|
| normal(0) | 2745600 | 当前激活 |
| **charge** | **2496000 → 30°C 以上仅 1785600** | 充电场景，CPU 被砍得很狠 |
| nolimits(6) | 不限（`trig 51000` 不可达） | 唯一能突破常规天花板 |
| cgame(700) | 1440000 | 游戏，钉死 |

**注意**：实测充电时 `sconfig` 停在 0（normal），系统**没有**切到 charge 场景。
但若某天切了，充电中 CPU 会被压到 1.7GHz 级别。

## 五、LMH：独立且不可关

硬件层，结温(Tj)驱动。`/sys/kernel/lmh_stats_0|6/dcvsh_freq_limit` 是它的当前限值，
与 `scaling_max_freq` 逐秒同步。判定它是否在限：**看这两个值是否相等** —— 相等即 LMH 在限。
软件无入口（详见 `lmh-hardware-limit.md`）。

## 六、判读口诀（实测总结）

| 现象 | 含义 |
|---|---|
| `scaling_max_freq == lmh_stats_*/dcvsh_freq_limit` | **LMH 在限**（结温） |
| `nolimit=0` 且上限 ≈ 1.3~1.7GHz | **工厂表在限**（模块曲线被撤） |
| `nolimit=51000` 且上限 = 硬件满 | 模块曲线生效中（未到首档温度） |
| `effective=DEBUG_FORCE_CLIENT` | 本模块在管充电 |
| `effective=thermal` / 其它投票者 | 充电由工厂选举决定（模块未介入） |
