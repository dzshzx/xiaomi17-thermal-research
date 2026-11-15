# LMH：硬件层的 CPU 频率限制器

> 本文保留早期限频归因中仍成立的设备事实、方法和内核钩子路线的边界。当前机制与验证边界见[lmh-mechanism.md](lmh-mechanism.md)。

## 当前结论速览（机制复核后）

- lmh_stats 是 SCMI 限值的观察者，而非决策者；默认执行链由 scmi-cpufreq 更新 FREQ_QOS_MAX。
- Android 公共内核已有对应驱动源码；本机精确构建匹配仍待验证。
- LMH 与结温相关（不是纯功率/电流驱动，也不是仅95°C触发），精确控制律尚未解出。
- cpu_therm 不等于内部热点最大值；cpu-hw-trip temp 是阈值回读，不能当实测温度。
- done hook 只说明跳过软件 QoS 更新，不证明固件限制被关闭。
- LMH 不能直接关闭，但可经 dynTj / cpu-hw-trip 阈值间接放宽（模块的 TJ_TARGET 即此用途，固件接受 80000–105000）；放宽的收益、代价与传播方式见 [lmh-device-trials.md](lmh-device-trials.md)“热阈值放松与dynTj传播链”。

## 仍成立的设备事实

- 负载下改 `policy->max` 的 `cpufreq_set_policy` 全部来自 kworker（内核工作队列），不是 userspace 进程；`lmh_stats` 模块含 `lmh_scmi_limit_notify_cb`，经 SCMI 接收限值通知。
- `lmh_stats` 没有关闭入口：sysfs 属性 `dcvsh_freq_limit`、`..._residency` 只读（0444），无模块参数；DT 节点 `qcom,lmh-stats@0/@6` 只有 `compatible` + `qcom,cpu`，无 disable 属性，binding 为 `additionalProperties: false`；cmdline 无 lmh / dcvsh 相关参数。
- `scaling_driver = scmi`（`scmi_cpufreq`），无模块参数。
- LMH 正在限频时写 `scaling_max_freq` 返回 0 但完全不生效，上限继续被压。
- regulator 电流限制：`/sys/class/regulator/*/current_limit` 一个都没有（0 个暴露）。
- `/proc/kallsyms` 里的 `set_lmh_mitigation` 属 **`[leds_qcom_flash]`**（手电筒 LED 驱动），与 CPU 的 LMH 无关——名字撞车。
- 限值名册原始数据在 `data/lmh/`（`lmh0.txt`、`lmh6.txt`）。
- 日常操作偶发卡顿时，模块的CPU/GPU请求全程满上限：冷启动应用时芯片到105°C，LMH约2秒把大核压到最低3129600后恢复，属芯片自保护；Prime的scaling_max低于最高档时来自其他QoS客户（含MSM 4185600请求），不是模块曲线（`data/lag-check/20261007/`）。

## 分辨"LMH"与"某个工具钉档位"的判据

Scene 的档位值与 LMH 的限值取自同一张频率表，数值撞车，光看数值无法区分；判据是隔离实验（冻结 Scene 后重跑同一负载，同一批值照样出现即与 Scene 无关）。

| 特征 | LMH | 工具钉档位（如 Scene 的档位） |
|---|---|---|
| 空闲时 | **不施加**，回到硬件上限 | 持续钉住（实测 30 秒纹丝不动） |
| 负载时 | 阶梯式下降，值在 LMH 名册里 | 固定值，与负载无关 |
| kprobe `store_scaling_max_freq` | 不触发 | 触发，comm = 该工具进程 |

## 方法备忘（下次查"谁改了某个节点"）

1. 先看有没有现成的统计节点（本例 `/sys/kernel/lmh_stats_*`）—— 比追踪更省事。
2. `grep 符号 /proc/kallsyms` 找目标函数（地址为 0 也能用名字挂 kprobe）。
3. `echo 'p:名 函数 comm=$comm' >> /sys/kernel/tracing/kprobe_events`，
   `echo 1 > events/kprobes/名/enable`，跑负载后统计 comm。
   **注意**：`>` 会报 `Device or resource busy`，要用 `>>`；删除用 `echo '-:名' >> kprobe_events`。
4. 若 kprobe 不触发 → 说明不是经该路径改的，转去查内核模块与驱动的旁路
   （本例 `cpufreq_set_policy` 被 kworker 调用就是关键转折）。
5. 隔离实验 > 数值匹配。数值撞车非常常见（本例 Scene 与 LMH 撞车）。

## SCMI 限值通知 hook：内核钩子路线不做

限值经 SCMI vendor hook 下发：

```c
/* include/trace/hooks/cpufreq.h，来自设备 /sys/kernel/kheaders.tar.xz */
DECLARE_RESTRICTED_HOOK(android_rvh_scmi_limit_notify_cb,
	TP_PROTO(bool *done, struct device *cpu_dev, unsigned int limit_freq_khz),
	TP_ARGS(done, cpu_dev, limit_freq_khz), 1);
```

第 1 个参数 `bool *done` 是"已处理，跳过"标志：回调把它置 1，后续施加限值就被跳过。语义上正是用来取代 LMH 限值的钩子。

已确认的前置条件：

| 项 | 状态 |
|---|---|
| `android_rvh_probe_register` | **已导出**（`T` + `__ksymtab`），可被模块调用 |
| 注册便捷宏 | 头文件提供 `register_trace_android_rvh_scmi_limit_notify_cb(probe, data)` |
| 设备内核头 | `/sys/kernel/kheaders.tar.xz` **存在**（4.3MB）→ 可编译模块 |
| `insmod` | 可用；`modules_disabled=0` |
| `CONFIG_MODULE_SIG_FORCE` | 未设置（[module-runtime-observation.md](module-runtime-observation.md)） |

这条内核钩子路线不做。依据：

1. **收益不确定**：绕过它之后频率能否真上去并未验证；屏蔽等于让 SoC 长期跑在更高结温。
2. **风险实在**：手动 `insmod` 崩了只是重启一次；但**一旦做成开机自启，崩了就是 bootloop**。对日常主力机，代价不划算。

若用户要求重新评估，加载验证按以下顺序，每步单独取得授权：

1. 先只读确认 `CONFIG_MODULE_SIG_FORCE`（未签名模块是否可加载）
2. 只做一个**空壳模块**（仅注册 hook、不改任何值）验证加载可行性
3. 确认可加载后，再逐步加"置 `done=1`"的逻辑
4. **绝不写开机自启** —— 崩了最多重启一次
