# LMH 真机对照：负载阶梯、阈值放松与 dynTj 持有

> 本页是[LMH 机制复核](lmh-mechanism.md)的分篇；当前结论速览、上报链与动态 Tj 总览见该页。

## 负载阶梯、固定频率与dynTj真机对照

证据见[data/load-thermal/20261007](../data/load-thermal/20261007/README.md)。主数据12步全程未接USB，各步开始时电池38.1–41.9°C，模块ARMED且不限两簇上限。PMU时钟取每100ms的cpu-cycles增量；凉态及固定频率未限频时它与请求之比为0.99–1.00，可作为实际时钟的计量。`scaling_cur_freq`与`cpuinfo_cur_freq`在本机读出调度请求，不反映这里观测到的降低。

### 1. 观测口径

各步读数（请求、LMH上报、PMU时钟、稳态温度）见`data/load-thermal/20261007/summary.json`与`steps.csv`。稳态温度为Prime簇（cpu-1-*与cpullc-1-*）传感器最大值在后8秒的中位数；12步的主导传感器都是cpu-1-1-1。空循环IPC约6.6，sha256约1.65。

### 2. 已确认的事实

1. 稳态温度随dynTj平移。阈值95、90、85时，空循环稳态约90.3–91.1、86.9、82.2°C，sha256约89.9、85.7、81.8°C，相应cpu-hw-trip读出同步为写入值。稳态低于阈值约3–5°C，且该差值在本组数据里随阈值降低而缩小。
2. 实际时钟降低与调度切频无关。固定3.13GHz时温度低于约89°C期间PMU/请求恒为1.00；9.84秒首条LMH通知上报3859200kHz，仍高于请求；约10.6秒起PMU时钟降到3.0GHz以下，后段约2.9GHz，同期LMH上报3763200kHz。
3. 实际时钟降低不出现在任何Linux读数中。它低于调度请求、低于LMH上报，`scaling_cur_freq`与`cpuinfo_cur_freq`仍读出请求值。
4. 单核空循环在默认阈值下的可持续实际时钟约2.6–3.0GHz。固定2.438GHz时稳态78.7°C，全程无LMH通知。双核sha256固定3.13GHz稳态77.2°C，同样未触发。
5. 降低dynTj对实际时钟的代价有限：单核空循环从2.62–2.99GHz（首末两次默认基线）降到2.57GHz（90°C）和2.50GHz（85°C）；双核sha256从3.86GHz降到3.47和3.11GHz。机身温度随步数累积，同一默认基线首末相差0.37GHz，跨步比较只看量级。
6. mi_thermald会把dynTj改回95000。设为90000时约每2秒被改回一次（两步分别10次和8次），设为85000时每步只有2次；以10Hz持续写回后，负载期间读出为目标值的比例为0.98–1.00。

### 3. 解释与边界

- 第1条支持“以dynTj为参照的温度闭环”是Prime持续负载下的主导约束；纯电流或功率护栏不会让稳态温度随阈值等量平移。电流、电压类约束是否在更高负载下另行参与，本组未覆盖。
- 第2、3条与[lmh-plm-window.md](lmh-plm-window.md)的PLM模型一致：逐核心来源只进入直接执行目标T，不进入上报值R。上报R不低于请求、实际时钟却下降，正是T低于R时的可观测结果。逐核心来源的运行值仍未读取，这一对应仍属推断。
- 稳态比阈值低3–5°C，可能来自Linux读到的传感器与固件内部信号的差，也可能是控制回差，或与dynTj同步平移的两个配套字段有关。[lmh-firmware-static.md](lmh-firmware-static.md)“LLM 默认寄存器与阈值平移的条件性解释”中的900/850候选模型尚无运行值支持。
- 同等温度下高IPC负载的实际时钟更低，符合单位频率功耗更高的负载在同一温度目标下只能维持更低频率；本组没有直接功耗读数，qpt的power_uw在本机读出0。

### 4. 方法与已知问题

- 工具：`scripts/lmh_step.sh`单步采集，`scripts/lmh_matrix.sh`按步降温后调度，`xtctool load-thermal`离线分析。写入只在实验2（policy6的min=max）和实验3（dynTj，允许范围80000–95000）中进行，异常退出时也执行恢复；电池达45°C、USB接入或任一CPU传感器达97°C时中止该步并停止矩阵。
- `scaling_min_freq`和`scaling_max_freq`读出的是全部QoS客户的聚合值。把读出值当作本工具原请求做恢复，会把policy6的min请求留在1017600；恢复目标要在整组开始前捕获一次。

### 5. 下一步

- 放松方向的关键问题是：dynTj高于95°C时稳态温度是否继续平移、可持续时钟能增加多少，以及隐藏节流在更高温度下是否另有上限。这需要写入高于出厂值的阈值，单独评估风险后再测。
- 逐核心来源的运行值、来源20的raw与实际时钟的时序对齐，仍是确认T/R分离的直接证据。

## 热阈值放松与dynTj传播链

证据见[data/load-thermal/20261007-relax](../data/load-thermal/20261007-relax/README.md)。条件与前一节相同：未接USB，模块ARMED，normal场景；每档20秒，按“基线、各档交错、基线重新测试”排序。

### 1. dynTj如何到达固件

kprobe同时挂在`thermal_dynamic_tj_store`（mi_thermal_interface）、`thermal_zone_set_trip_temp`和`qcom_dynamic_hw_set_trip_temp`（qti_dynamic_hw_trip）上，结果如下：

1. 写`thermal_message/dynamic_tj`只进入mi_thermal_interface的store，内核不直接改任何trip。
2. 随后由mi_thermald把该值写入17个trip：cpu-hw-trip-0/1的trip0（经`qcom_dynamic_hw_set_trip_temp`到SCMI，返回0），gpuss-0..10的trip2，nsphmx-0..3的trip2。gpuss的trip2绑定kgsl冷却设备。
3. 因此改dynTj会同时改GPU和NSP的被动trip，不只影响CPU。
4. mi_thermald自身的改回也走同一条路：它写回dynamic_tj=95000，再传播95000到同样17个trip。dynamic_tj已为95000时，它的周期写入不再触发传播。
5. 直写cpu-hw-trip-0/1的`trip_point_0_temp`同样经`qcom_dynamic_hw_set_trip_temp`下发且返回0；dynamic_tj保持95000时，12秒探测和hwtrip轮约10分钟全程都没有其他进程写这两个trip。

dyntj轮的`d100-sha`、`d105-sha`两步，dynamic_tj读出目标值而cpu-hw-trip-1仍为95000的情况分别出现11次和10次。kprobe显示传播只在mi_thermald收到写入后进行，这两步属于传播缺失。何种调度条件导致缺失尚未定位，因此这两步不计为有效数据点，结论改以直写结果为准。

### 2. 稳态温度与可持续时钟

单核空循环（spin，CPU7）与双核sha256（CPU6、7）各档读数见`data/load-thermal/20261007-relax/summary-dyntj.json`、`summary-hwtrip.json`与`steps.csv`。稳态温度为Prime簇传感器最大值的后8秒中位数，所有步的主导传感器仍是cpu-1-1-1。负载期峰值取两簇全部传感器，sha步的峰值多在未加载的第0簇cpu-0-4-1。

### 3. 已确认的事实

1. 95→103°C时，稳态温度随阈值平移，差值保持约4.0–4.6°C（spin：91.1、93.0、95.7、98.4°C）。两种写入方式在100、103°C得到相同的稳态温度。
2. 105°C时差值缩小到约2.3–2.7°C，稳态102.3–102.7°C，两轮两种写入方式重复一致。同时LMH上报下降到3.65GHz左右并与请求重合，PMU/请求升到0.89–0.93。也就是说，到105°C时，上报路径的限制比上报之外的那层节流更早起作用。
3. 可持续时钟的增益有限：spin从基线2.85–3.00GHz提高到105°C时的3.23–3.33GHz，约+10–12%；sha同轮相对基线约+15–23%。代价是硅片稳态温度高约11°C。
4. 未加载簇随之升温：直写105°C时第0簇trip也被放到105°C，`h105-sha`中cpu-0-4-1有30个样本不低于105°C，峰值106.2°C。
5. 机身累积升温对结果的影响与阈值同量级：同类基线在不同轮之间从3.86GHz变化到2.91GHz。

### 4. 解释与边界

- 第1、2条说明控制目标并非简单的“阈值减固定值”。95–103°C时温度由上报之外的节流（前节推断的逐核心T路径）稳定在阈值以下约4.5°C；到105°C时，上报R路径在约102.5°C先行限制。两条路径各自的温度参照及其与OL/IL字段的对应尚未确定。
- 105°C是固件接受的上限（此前108、110被拒绝），ROM只在4K和相机场景使用，且同场景用SS表把Prime上限压到2.88GHz以下。本组只验证20秒负载，没有覆盖长时间负载对机身、电池和芯片寿命的影响。
- 第0簇在sha步达到106°C，说明放宽阈值时应按簇分别设置；只放宽Prime簇（cpu-hw-trip-1）而保留第0簇95°C的方案尚未实测。

### 5. 对放松方案的含义

- 只放宽CPU时，直写cpu-hw-trip-0/1比写dynTj更合适：不牵动GPU/NSP的trip，不与mi_thermald争写，也没有传播缺失。按第1节的传播方式推测，场景切换改变dynTj或mi_thermald重启时会重新传播并覆盖直写值，此点未实测；保持方需要检测并重写。
- 从数据看，100–103°C是收益与温度较均衡的区间；105°C增益不再按比例增加，且相邻簇更易越过105°C。
- 若在模块中实现，应作为默认关闭的选项：按簇设阈值，并配合Tj保险丝与恢复逻辑。不同场景下的覆盖规律、长时间负载以及充电时的表现需要在实现前补充测试。

## cpu-hw-trip保持方案实测

证据见[data/trip-guard/20261007](../data/trip-guard/20261007/README.md)。目标为两个cpu-hw-trip统一105000，不写dynTj、GPU与NSP trip，不运行负载。

### 1. mi_thermald何时覆写

kprobe同时记录写路径与读路径（`trip_point_temp_show`、`thermal_dynamic_tj_show`）：

1. 只有dynTj目标值变化时才下发。下发前读17个trip，只写与目标不同的；进入相机（目标105000）时两个CPU trip已是105000，未被写。
2. 下发后约2秒复读两个CPU trip。值一致则停止；不一致则重写，并继续每约2秒复查。
3. 立即对抗写回会在退出相机后与它每约2秒互相改写（2分钟内52次）。
4. 退避6秒后再写一次，它的复查已结束，重写后保持。
5. mi_thermald重启时，新进程读取全部trip后下发一次95000，行为与场景切换相同。
6. 熄屏/亮屏、插拔USB、sconfig在视频与normal之间切换，且dynTj目标不变时，没有任何写入。

| 事件 | 覆写 | 退避6秒后 |
|---|---|---|
| 视频↔normal（目标95000不变） | 无 | 不适用 |
| 进入相机（目标105000） | 无 | 不适用 |
| 退出相机（目标回到95000） | 1次 | 重写一次后稳定 |
| 重启mi_thermald | 1次 | 重写一次后稳定 |
| 熄屏/亮屏、插拔USB | 无 | 不适用 |

### 2. 对模块方案的含义

- 可行的保持方式：每约2秒读两个CPU trip；被改后等待约6秒再写一次；重写后10秒内再被改则等待加倍，最长64秒，安静60秒后复位。被覆写期间回到出厂95000，属于更保守方向。
- 只覆盖了上述事件，其他场景（游戏、4K、充电专用场景等）及长时间运行仍需观察。等待时间依赖mi_thermald约2秒的复查周期，该周期来自本机观测，不是代码常量。
- 打开相机时CPU传感器曾瞬时达到104.7°C（该次中止线设为104°C）；此前直写105000的双核负载中，未加载簇有样本达106.2°C。统一105000时应另设独立的Tj保险：传感器持续超过设定值即恢复出厂阈值。

## 配置层持有dynTj与-13来源

**删段即停写。** 各场景配置里控制dynTj的monitor段段名不同（如`4K-MONITOR-DYNAMIC-TTJ`），共同特征是`device=dynamic_ttj`。`xtctool dyntj-strip`离线解密`/odm/etc`的105个配置、删除所有此类段并按原编码重新加密，放入`/data/vendor/thermal/config`后重启mi_thermald：手动写入105000，场景切换、进出相机、重启mi_thermald都不再被改回。模块把这套配置作为“温控配置层”，由守护持有dynTj并以独立芯片过热保护兜底，实现约定见[module.md](module.md)第2e节，真机验收的原始记录在 Git 历史 a5d880b:data/releases/v2.0.9/。

**-13的来源。** `cpu-hw-trip-*`的`trip_point_0_temp`写入经`qcom_dynamic_hw_set_trip_temp`调用QCOM SCMI vendor协议`set_param(ph, {cluster_id, temp}, "dyntj", OL_TJ_THRESHOLD)`，返回负值时原样传回（设备`qti_dynamic_hw_trip.ko`反汇编与参考源码一致）。Linux SCMI核心把`SCMI_ERR_ACCESS`映射为-EACCES（-13），`SCMI_ERR_RANGE`为-ERANGE（-34，超过105000时的返回），忙为-EBUSY（-16）。因此-13是CPUCP固件拒绝本次设置，不是Linux文件权限。已有的5次-13集中在退出/打开相机、一轮互写中的第二个簇和开机初始化附近，其余200余次写入（含间隔0.1秒的连续写）均成功，不是简单限频；固件内的拒绝条件未逆向。

**影响。** mi_thermald下发被拒后不会重试，被拒的簇会停在旧值而dynTj读出已是新值。模块逐个读取17个trip，不一致持续6秒由模块直写。证据见`data/tj-eacces/20261007/`；读取校正的实现与本地测试在`module/v3/daemon/internal/layer/`（`tj.go`），手动写错一个trip后6秒被改回的真机注入记录在 Git 历史 83a239f:data/tj-layer-acceptance/20261007/。
