# 充电有限许可：隔离合同与接口缺口

核对日期：2026-10-06（UTC+08:00），工程基线524e250。此轮交付是可失败的复现、有限许可规范模型和真实指令组合验证；没有内核适配器、可刷充电候选或真实高温验收。工程开放项统一见[safety-audit.md](safety-audit.md)。

## 当前结论速览

- BAA独立路径的两个违反项已复现：没有新的有限截止，也不读取控制器租约有效期。`--require-baa-contract`退出1是预期的失败信号。
- 新发现：分配失败时更新器可继续返回0，并留下部分改动；更新非空数组会释放旧缓冲，保存旧指针不能构成恢复方案。
- 新规范模型实现了截止、有效期、传感器有效性、独立来源回差、代际归属和停机确认门控；46项测试及2000固定种子组合通过。五种故障变异均被测试捕获。
- 用local/global ATL表接入真实更新器和门控，两表各27项检查及700项原厂行为比较通过。新增期限/影子选择仍由模型执行，不是原厂指令自动获得这些能力。
- 现有BAA入口单独不足以满足合同。下一接入门槛是驱动协作或有边界的内核适配可行性；仅有KernelSU和探针配置并不证明可安全接管。

证据：[data/charge-permission-lease/20261006](../data/charge-permission-lease/20261006/README.md)。原先GPU/Perf离线原型保持不变，见[strategy-engineering.md](strategy-engineering.md)。

## 1. 先建立可以失败的反馈

`replay_charge_permission_lease.py`固定原厂quickchg KO及两表身份，执行真实BAA更新和门控。以一个明确标注的合成有限截止、一个虚拟有效期为合同：现有BAA补齐热端后，在截止处仍返回0，模拟控制器不再运行任何更新后，期限到达仍返回0。原门控没有读虚拟时间；这不是模拟整个内核或声明其他保护也放行。

新调度器只在条件满足时选择合成影子表，并在原热端以下继续使用原厂表。分别对三个不同0.1°C截止夹具验证上界不包含；以整数0.1°C先判定，避免依赖原厂门控的整°C换算。700项比较覆盖原热端以下13.0–47.9°C和两种保存状态，验证当前夹具下原厂行为保持。

## 2. 真实更新器的新增失败证据

更新器中`ae88/b07c`分配失败会进入`b094`日志分支，随后继续处理或到`b0dc`返回0。三种故障注入：普通数组失败、FFC数组失败、两者都失败，均可取得返回0而不具备完整影子；普通失败、FFC成功时共享许可电流已变为合成非零值，普通数组仍缺失。

因此不能以ioctl、close或单个回调返回0作为配置提交确认。应在隔离准备阶段完整验证普通/FFC缓冲和电流，失败不发布任何新对象；实际入口还需有可读回的版本与内容确认。

更新器`affc/b004`发布新指针/数量，`b03c`调用kfree释放旧指针。对非空普通数组的合成夹具回放，确实记录到旧缓冲的kfree参数。指令回放不执行真实释放，也不声称产生了真实UAF；它证明恢复不能简单写回旧指针。未来方案需要独立拥有的深拷贝和正确读者生命周期，或不改原表的影子机制。

`smart_charge_file_close`在`3898/3990/3a70`执行更新回调，随后释放提交缓冲（`38c0`），并在`38e0`返回0。关闭FD是处理提交的入口，不能当作临时许可的撤回事件。该判断覆盖已选读的close函数及更新回调链；smart驱动另有timer/ktime符号，其工作队列与这些更新的完整关系待核对。

## 3. 新有限许可合同

`charge_permission_lease.py`是供未来内核适配器实现的线性化规范，没有设备访问和实际定时器。

1. **参数明确**：电池/CP截止及回差、许可电流、TTL和样本最大年龄都必须显式传入，无部署默认值。参数的类型/范围检查是模型工程约束，不是硬件安全边界。
2. **有限有效期**：以包含休眠经过时间的单调时钟为合同；`now >= deadline`撤回，过期续期不能复活。模型用显式`kernel_tick`代表独立内核回调；手机上没有为此创建回调。
3. **有效传感器与限流前置**：新许可要求电池/CP读数成功、类型/范围有效、时间不过旧或在未来，并要求电流cap已确认。后者目前是故障注入布尔输入，不是实际投票/电流测量。
4. **独立来源回差**：电池和CP来源分别锁存；恢复要求严格低于对应恢复点。续期不清除跳闸来源。样本无效时不合成假温度，撤回扩展许可。
5. **归属**：boot_id、owner和递增generation共同标记许可。陈旧续期、撤回及停机确认不能作用于后来的许可。CAS/事件次序已模型化，真实多CPU锁竞争与内存屏障尚未实现。
6. **原厂与影子分离**：测试中原厂合成表始终不变，条件不符就选择原厂；不通过保存并写回被释放的指针恢复。门控的动态index/hysteresis不回滚到陈旧快照；低温行为与原厂比较。
7. **撤回不等于停机**：曾成功给出影子准入后，撤回进入`stop_pending`。未取得正确代际的停机确认前不允许新的启动，确认失败保持fault，不把后续ACK自动当作故障恢复。

模型仅管理扩展许可。选择原厂并不等于原厂允许/禁止全部充电，更不代表完整充电状态机、CP硬件或其他保护已经满足。连续运行中的温度检查周期、定时器调度延迟、休眠中响应和最大退出时间均需实际实现和验证。

## 4. 实机接口可行性边界

只读核对：内核为`6.12.69-android16-6-g586bfab1b9c5-abogki536749445-4k`；CONFIG_KPROBES/KPROBE_EVENTS、MODULES、MODVERSIONS、CFI_CLANG及SHADOW_CALL_STACK启用，FUNCTION_TRACER未启用。

温度门控、停止函数和BAA更新器在kallsyms中为模块局部`t`；此次读取地址均为0，目标门控/停止函数未在所查`__ksymtab_*`项中出现。因此不能直接生成按这些地址工作的候选，也不能将普通外部模块的链接能力视为已确认。MODVERSIONS/CFI/SCS和精确构建匹配均需作为适配审查项。

静态已定位启动与monitor调用门控，以及原停止函数的CP关闭和退压路径，但没有注册新探针、加载KO、修改原函数或调用停止函数。已定位入口不等于上下文可安全调用：停止函数含`cancel_delayed_work_sync`、sleep和后续平台调用，锁顺序/工作队列上下文需要另行审查。

接入前必须证明：

- 内核态有限许可与独立到期事件真实存在，关闭用户态进程不能留下扩展许可；
- 启动/monitor及相关表读者、BAA等写者的协调范围明确，发布/撤回不会留下别名或悬挂引用；
- 定时器到撤回再到CP停机/适配器退压有可观察结果与最大延迟，不能在原子上下文直接执行睡眠停止函数；
- 内核精确版本、构建与模块生命周期可验证，失败不改原厂对象，卸载/重启能恢复。

后续工程先完成离线接口与生命周期审查；真机适配及新的快充温度边界分别确认。

## 5. 复现命令

在Debian仓库根，先确认共享挂载；以下变量指向既有副本，输出名必须尚不存在。

```sh
ls /workspace/mounts/
BASE=/workspace/mounts/data/local/tmp/thermal_work
DRIVER=$BASE/strategy-engineering-20261006/drivers/mca_strategy_quickchg.ko
SMART=$BASE/strategy-engineering-20261006/drivers/mca_smart_charge.ko
LOCAL=$BASE/control-paths-20261006/local-batt-para-atl.raw
GLOBAL=$BASE/control-paths-20261006/global-batt-para-atl.raw
PYTHONDONTWRITEBYTECODE=1 uv run --locked --script scripts/test_charge_permission_lease.py
# 本命令预期退出1，表示BAA独立路径不满足合同。
PYTHONDONTWRITEBYTECODE=1 uv run --locked --script scripts/replay_charge_permission_lease.py "$DRIVER" "$LOCAL" 新的BAA失败目录 --require-baa-contract
PYTHONDONTWRITEBYTECODE=1 uv run --locked --script scripts/replay_charge_permission_lease.py "$DRIVER" "$LOCAL" 新的local目录 --smart-driver "$SMART"
PYTHONDONTWRITEBYTECODE=1 uv run --locked --script scripts/replay_charge_permission_lease.py "$DRIVER" "$GLOBAL" 新的global目录
PYTHONDONTWRITEBYTECODE=1 uv run --locked --script scripts/test_charge_lease_mutations.py 新的变异结果.json
```

本轮隔离工程已按用户授权提交并推送为5f8efd7；后续[影子表生命周期审查](charge-shadow-lifetime.md)补充了持久别名/status读链与工作项映射，该后续工程随本次知识收尾按用户授权归档，提交身份以Git记录为准。未改module实现、现场配置、DT/分区、驱动表或全局trace。四项持续只读监控的运行核验见对应证据摘要。实际内核适配与部署验收仍按本页接入门槛推进。
