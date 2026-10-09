# 充电影子表：持久别名与退出接入审查

核对日期：2026-10-06（UTC+08:00），基线5f8efd7。本轮延续[有限许可合同](charge-permission-lease.md)，只读审查原厂驱动与离线验证生命周期。当前仍无实际内核适配器、读者接管或真实停机确认。

## 当前结论速览

1. 表根不是唯一引用：门控把正常/FFC子表地址保存在`D+3064`；status、启动和调节路径会继续使用它。
2. 真实指令回放中，根换回原厂并返回拒绝后，status核心仍访问旧影子；新影子同index放行路径也可跳过别名重绑。因此不能在切根/门控拒绝后马上释放旧表。
3. probe与停止函数指令对应了五个工作项：monitor位于`D+40`，停止函数同步取消`D+248`的VFC。适配时需使用可睡眠停止上下文，并避开VFC自取消；本轮证据范围为静态映射与模型检查。
4. 新协作模型要求撤准入、确认停机/退压、重绑别名、等待已登记读者/工作/写者和grace后才回收。37项测试、720种完成次序及四项故障变异检测通过，均为纯模型。
5. 实际接入需要将原厂读写者、持久引用和工作生命周期纳入同一协调协议；目前完成的是离线合同与验证。

证据：[data/charge-lifetime-audit/20261006](../data/charge-lifetime-audit/20261006/README.md)。验收和开放项仍统一在[safety-audit.md](safety-audit.md)。

## 1. 原厂表及持久别名

本页`D`表示对固定quickchg ELF的驱动结构解释，非已抓取的运行地址。偏移由机器指令、注册重定位与固定SHA-256标识的ELF逐字节核对取得。

| 对象 | 静态证据 | 生命周期含义 |
|---|---|---|
| 普通温度表根 | `D+2328`数量、`D+2336`指针，72字节一行 | 切根只影响以后显式读取根的路径 |
| 选中的电压子表 | 门控`85c8/85e0`选择行内+48或+24，`8638`保存到`D+3064` | 指向表内部的24字节子结构，不是独立深拷贝 |
| status读者 | `3a4c`读`D+3064`，`3a50`读数量、`3a60`取+16缓冲、`3a68`读行内容 | 即使门控退出仍可能存在这条指针可达链；并发性未实测 |
| 启动/调节读者 | start `988c/98a0`；regulation `6958/696c`；QC regulation `6538/654c` | 子表与其数组的寿命须跨门控函数返回 |
| 双电池/parallel子表 | `8800/8844`将行内+48/+24写到`D+3080+8*电池索引`；选读调用传0/1 | `D+3080/3088`是另两类需覆盖的持久槽，不自动等于主表别名 |
| BAA写者 | `affc`先写数组指针、`b004`写数量，FFC再写电流，`b03c`释放旧数组 | 提交的字段不是已证明原子的事务；深拷贝准备与写者协调仍需实际实现 |

有限许可模型按每次门控评估新建合成执行对象，验证范围为许可条件与原厂低温行为。本次生命周期回放另保留跨调用驱动字段，补充持久别名的准入、撤回与回收要求；实际驱动恢复仍待适配。

### 两项真实指令复现

`replay_charge_retained_alias.py`执行原厂更新器准备影子、真实门控准入，再将根指向另一个合成原厂表，保持已产生的运行结构字段。49°C下门控返回-1，但`D+3064`仍指向旧影子；执行固定`3a4c–3a68`status非零数量核心，确实读到旧表子结构及它的数组。

第二项在保持原index的情况下切到新影子根，真实门控返回0而没有执行`8638`，仍留原影子的选中地址。local/global各自复现两个违反项。温度、电流、地址均为夹具，status行值只报告原字节值，不为未核实的物理单位命名。

本轮没有实际free、并发竞争或UAF。证据表明：如果新接入仅切根然后释放旧影子，现有读链仍可达旧对象。真正的回收方案必须处理持久引用，而不是从一次拒绝返回推断对象不可达。

## 2. 工作项与停止上下文

probe将工作函数指针写入每个work结构+24，重定位精确对应函数。monitor入口`18bc`以work参数减0x28得到D；stop的`4edc`把D+0xf8交给`cancel_delayed_work_sync`。

| D偏移 | callback | probe保存函数指针 |
|---|---|---|
| 40 | mca_quick_charge_monitor_work | 0x1270，槽D+64 |
| 144 | mca_quick_charge_pps_ptf_work | 0x12a4，槽D+168 |
| 248 | mca_quick_charge_vfc_work | 0x12d8，槽D+272 |
| 352 | mca_quick_charge_delay_enable_pmic_work | 0x130c，槽D+376 |
| 456 | mca_quick_charge_ovp_monitor_work | 0x1340，槽D+480 |

原monitor在`1eec`调用stop，stop同步取消VFC。probe初始化、monitor参数换算与stop参数构造共同确定这两个不同的工作对象。读者排空还需覆盖status读链、monitor运行与重排队路径。

实际stop先调用两路CP关闭，再取消VFC，后续有sleep/退压/平台调用。所查两次CP关闭调用之后未见检查其返回值；不把进入stop或函数返回当成两路CP实际关闭、适配器实际退压和所有读者排空的ACK。模型的`cp_disabled/bus_safe`目前都只是测试输入。

后续接入预条件：到期回调先撤准入并提交可睡眠停止工作，不在timer/probe handler直接调用原stop；停止工作不能作为被它同步取消的VFC自身。新增锁不能跨睡眠停止/等待读者随意持有，实际锁序必须单独核对。`stop_dispatch_context`只是保守规范检查，返回true不证明全部间接调用或上下文已安全。

## 3. 锁与读写者范围

对固定quickchg所有直接mutex调用的静态枚举显示，`mca_quick_charge_process_event`在`3248/3280`围住一次stop，在`3888/38b4`围住一次start，锁由probe初始化于`D+3512`。但选读门控、monitor、status、普通/QC调节、BAA更新器没有直接调用同一mutex。

同步审查目前覆盖直接调用；外部调用者、间接回调、平台函数及未知数据流仍待核对。新增协调协议需落实到各原厂读者和BAA写者。线性寄存器提示在分支处丢弃状态，只作候选定位；确定结论采用固定指令锚点，未追出的访问保持开放。

## 4. 新协作生命周期规范

`charge_shadow_lifetime.py`以合成对象实现`prepared -> active -> revoking -> draining -> freed`阶段；原厂驱动的对象与读写者登记属于后续适配工作。

- 准备失败、源身份不符不发布；同一时间只允许一个尚未回收的代际。
- 撤回首先禁止新准入并把根切回原厂；保留旧对象和已登记别名，不能立刻free。
- 未取得对应代际的CP关闭/退压确认前，禁止清别名和进入回收阶段；失败保持故障，迟到成功不能自行清故障。
- 别名重绑后仍保留已经取到旧地址的读者pin；已有worker/BAA writer也必须排空。
- 无别名、读者、worker、writer且stop确认后，才允许模型grace ACK和free；旧代际ACK不能作用于新对象。

37项测试含720种读者释放、别名重绑、worker退出、writer退出、stop/grace完成次序。四项故障变异（忽略别名、忽略读者、允许VFC自取消、忽略停机读回）均被检测。实际mutex、RCU grace、原厂读者登记、异步调度延迟和硬件确认仍没有实现。

## 5. 一手API参考与版本边界

公开材料用于API合同参考，现役二进制身份由设备构建与驱动哈希核对：固定ACK提交`3a7d1771d4925a56f7eeb8a5ba1faff0c544a9ef`的Makefile为6.12.93，设备为6.12.69；本次直接查询运行短commit`586bfab1b9c5`返回404，没有确认对应公共源码。

- [workqueue参考源码](https://android.googlesource.com/kernel/common/+/3a7d1771d4925a56f7eeb8a5ba1faff0c544a9ef/kernel/workqueue.c)：`cancel_delayed_work_sync`转入同步取消/flush路径，非BH工作涉及可睡眠语义；这不是当前6.12.69实现逐字节匹配证明。
- [Kprobes官方限制](https://docs.kernel.org/trace/kprobes.html)：handler不能等待/让出CPU，与本机stop含sleep路径共同构成“不在handler直接调用”的接入边界。固定版本文档哈希也记录在sources.json。
- [固定RCU说明](https://android.googlesource.com/kernel/common/+/3a7d1771d4925a56f7eeb8a5ba1faff0c544a9ef/Documentation/RCU/whatisRCU.rst)：grace依赖已登记的read-side协议。原厂读者的实际RCU接入尚待实现，持久别名还需独立的生命周期管理。

引用的完整文件保留设备证据目录，仓库只存来源/哈希和有界窗口。精确GKI构建、CFI/MODVERSIONS/SCS匹配与实际可接入符号仍是独立待证实事项。

## 6. 下一接入门槛与复现

接入覆盖矩阵已在[charge-integration-matrix.md](charge-integration-matrix.md)落实：别名槽访问穷举得到20个访问点（含`select_stage`/`regulation`对`D+3080/3088`的读者和`start 998c`），BAA仅经ops槽72由`smart_charge_file_close`派发，原厂remove不排空worker。完成逐行适配与恢复验收后，再形成部署候选；新的温度边界及真机试验单独确认。

```sh
ls /workspace/mounts/
BASE=/workspace/mounts/data/local/tmp/thermal_work
DRIVER=$BASE/strategy-engineering-20261006/drivers/mca_strategy_quickchg.ko
SMART=$BASE/strategy-engineering-20261006/drivers/mca_smart_charge.ko
LOCAL=$BASE/control-paths-20261006/local-batt-para-atl.raw
GLOBAL=$BASE/control-paths-20261006/global-batt-para-atl.raw
PYTHONDONTWRITEBYTECODE=1 uv run --locked --script scripts/audit_charge_lifetime.py "$DRIVER" "$SMART" 新审计目录
PYTHONDONTWRITEBYTECODE=1 uv run --locked --script scripts/replay_charge_retained_alias.py "$DRIVER" "$LOCAL" 新local报告.json
PYTHONDONTWRITEBYTECODE=1 uv run --locked --script scripts/replay_charge_retained_alias.py "$DRIVER" "$GLOBAL" 新global报告.json
# 预期退出1：根指针独立生命周期合同不满足。
PYTHONDONTWRITEBYTECODE=1 uv run --locked --script scripts/replay_charge_retained_alias.py "$DRIVER" "$LOCAL" 新失败报告.json --require-root-only-contract
PYTHONDONTWRITEBYTECODE=1 uv run --locked --script scripts/test_charge_shadow_lifetime.py
PYTHONDONTWRITEBYTECODE=1 uv run --locked --script scripts/test_charge_lifetime_mutations.py 新变异报告.json
```

先前有限许可工程已提交并推送为5f8efd7。本轮生命周期工程随表述审查及知识收尾按用户授权归档，提交身份以Git记录为准。现役模块/配置及驱动对象保持原身份，四项监控持续运行；实际内核适配仍按本页门槛推进。
