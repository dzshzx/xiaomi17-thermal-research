# 日常 CPU/GPU 降频侦察（进行中）

> 目标：在充电模块之外，找出"日常使用中 CPU/GPU 被压频"的可控杠杆。
> 方法：只读侦察 + 少量可回滚写值实验（均已还原）。原始笔记见 `archive/daily_thermal_recon.md`。

## 1. 机制（已确认）

- 日常 CPU 限频由 **mi_thermald** 管理，通道是 `/sys/class/thermal/thermal_message/cpu_limits`（写入格式 `cpuN <freq>`）。
  内核侧 `mi_thermal_interface` 的 `cpu_limits_store` → `freq_qos_update_request`；生效值反映在
  `/sys/devices/system/cpu/cpufreq/policy{0,6}/scaling_max_freq`。
- mi_thermald 对 `cpu_limits` 持有 8 个 fd（cpu0..7），温度状态变化时以 1–2s 粒度周期性写入。
- GPU：`/sys/class/thermal/cooling_device36`（type=gpu，cur_state 0..17，越大越限，mi_thermald 直接写）；
  旁路 `/sys/class/kgsl/kgsl-3d0/max_gpuclk`（rw）。
- 配置在 `/data/vendor/thermal/`（`decrypt.txt` = 当前激活场景明文，可见 SS-CPU0/6、MONITOR-GPU 目标表）；
  `/odm/etc/thermal-*.conf` 为加密场景文件（本仓库 `references/scene-config/` 含解密工作区产物）。

## 2. 实测结果

1. **写低有效**：`cpu0 1113600`、`cpu0 384000` → `scaling_max_freq` 立即变为对应值。
2. **写高无效**：`cpu0 2745600`、`cpu0 3628800` → p0 仍保持 2112000。kprobe 抓到写入确实发生（`fru val=2745600/3628800`），但被另一条约束压住。
3. mi_thermald 自身把同一 request 更新为 3628800 时读数亦不变 → 存在**第二绑定约束**（或驱动聚合语义）。
4. 冷却设备映射实测（写入生效，但全部被 2112000 顶住）：
   - c8（cpufreq-cpu0）：state 1..12 → 2112000；16→1670400；20→1228800；24→787200；27→384000；0→释放（仍 2112000）
   - c9（cpufreq-cpu6）：1、9 → 2112000；18→1977600；27→883200
   - c30（cpu-cluster0）：1、9 → 2112000；18→1440000；27→384000
5. 屏幕开关（Dozing→Awake→Dozing）不影响该上限。
6. 其他可写节点盘点：`cpu_nolimit_temp`（默认 49500）、`boost`、`special_cpu_limit`(10)、`temp_aware`(10)、`sconfig`(0)、`dynamic_tj`、`xpu_upper_level_limit`、`screen_state`、`usb_online`、modem/wifi/voice/torch 等。
7. 误查排除：`/sys/class/msm_performance` 不存在；`/sys/kernel/lmh_stats_*` 为 I/O error。

## 3. 持有者排查现状

- 全系统 fd 扫描：只有 mi_thermald 持有 `cpu_limits`（8 个 fd）；`vendor.qti.hardware`（thermal HAL）读 cpufreq 目录；scene-daemon 读 `scaling_cur_freq`。
- kprobe 证实写入发生，但读数被第二约束限制 → 该约束的持有者**此前未定位**。

### 新增线索：scene-daemon（2026-10-05 00:55 快照）

过夜监视日志 `data/fq_watch.log`（kprobe fqu，覆盖 uptime 9585–10649s，3252 行）中出现与当前生效上限完全一致的写入：

| 写入值 | 十进制 | 出现次数 | 写入者 |
|---|---|---|---|
| `0x261600` | 2496000 | 51 | `scene-daemon`（req=`…627240`） |
| `0x2bf200` | 2880000 | 51 | `scene-daemon`（req=`…627040`） |
| `0x203a00` | 2112000 | 4 | `scene-daemon` |
| `0x375f00` | 3628800 | 134 | kworker（= p0 最大档，属"无限制"类写入） |
| `0x465000` | 4608000 | 134 | 大于所有可用档位，疑为无限制哨兵 |

同一时刻实测 `policy0/scaling_max_freq = 2496000`、`policy6/scaling_max_freq = 2880000`，与 scene-daemon 写入的那两个 request 一一对应（两个不同 req 对象，符合 per-policy 请求模型）。
**推测**：第二约束很可能来自 scene-daemon 持有的 per-policy freq_qos 请求，而非 mi_thermald。**尚未验证**（需确认这些 req 的聚合关系、以及谁在 min 聚合中胜出）。

同一快照的其他状态：`cpu_limits` 节点当前为空文本；`cooling_device36 cur_state = 4`；在此状态下 p0/p6 上限（2496000 / 2880000）**低于**其最大档（3628800 / 4396800），即在空闲降温后仍存在一定封顶，且数值随场景变化。

## 4. 已部署的监视与采集

| 组件 | 位置 | 状态 |
|---|---|---|
| 过夜监视器 | `scripts/fq_watch.sh` → `data/fq_watch.log` | 运行中（pid 7039） |
| 开机早期探针注册 | `scripts/boot/95_fqboot_en.sh`（`/data/adb/post-fs-data.d/`） | 已部署 |
| 开机采集（5 分钟 fq 事件 + p0/p6 状态） | `scripts/boot/96_fqboot_dump.sh`（`/data/adb/service.d/`） | 已部署，触发文件已放置 |
| 触发文件 | `/data/local/tmp/thermal_work/fq_boot_capture.enable` | 存在；**待一次重启**以采集启动阶段数据（完成后脚本自动删除触发文件） |

## 5. 待验证的"温和开关"

- `cpu_nolimit_temp` 语义（默认 49500；写入被接受，与 SS 算法关联，需负载对比实验）。
- `/data/vendor/thermal/thermal-qos-config` 的 `qos_enable`（运行时注释称"改后下次温度更新生效"）。
- `thermal_message/boost`、`sconfig` 的模式切换效果。
- props：`persist.vendor.thermal.performance.boost`、`persist.sys.turbosched.thermal_break.enable`（需重启 daemon 才可能生效）。

## 6. 安全备注

- 任何"解除日常温控"都会明显改变散热、手感与续航；需要先定义激进程度与安全上限（分档、可回滚）。
- 侦察期间的残留状态：fqu/fqa kprobe 保留注册但已禁用、`tracing_on=0`、`cpu_nolimit_temp=49500`、充电模块 node=1（armed）、无残留负载进程。

> 说明：表中 `kworker/*` 属于延迟工作上下文，只能证明写入发生在内核线程里，无法据此认定真正的请求方；`scene-daemon` 出现在 fqu 的调用栈采样中，因此它是可直接落名的候选。

---

# 启动采集结果（2026-10-05 01:20 重启；此前"待一次重启"的项已完成）

设备于 01:20 重启，部署的一次性启动采集正常触发并收尾（采集完成后自动删除触发文件）。
产物已归档：`data/boot/fq_boot.log`（3719 行 freq_qos 事件）、`data/boot/fq_boot.log.state`
（150 条 × 2 秒的 p0/p6 采样，覆盖启动后 300 秒）、`data/boot/cdev_map_20261005.txt`（本次启动的冷却设备映射）。

## 1. 启动时的上限轨迹（`fq_boot.log.state`）

```
01:20:53 p0=3302400 p6=3398400   ← 启动初期，接近满频
01:20:55 p0=2112000 p6=3398400   ← 约 40 秒后开始被夹
01:20:57 p0=2611200 p6=3398400
01:20:59 p0=2745600 p6=3648000
01:21:01 p0=2112000 p6=3763200
01:21:11 p0=1670400 p6=1862400
01:21:23 p0=1555200 p6=1132800   ← 最紧
01:22:13 p0=1670400 p6=1267200
01:23:16 p0=1670400 p6=1267200
01:26:11 p0=2361600 p6=1862400   ← 随降温回升
```

要点：**上限不是固定值，而是随温度连续移动的**。启动后 ~30 秒内 p0 从 3302400 被压到 1.55–2.7M 区间，
此后随温度升降来回调整。2112000 只是这条轨迹上的一个**瞬时档位**，不是常驻上限。

## 2. 期间活跃的写入者（按进程名）

| 进程 | 写入特征 | 说明 |
|---|---|---|
| `mi_thermald` | 两个 req（每 policy 一个），值域覆盖整张频率表 | **与实测上限逐点吻合**（见下），是当前主动约束 |
| `PERFLOCKSD` | 每 CPU 成对注册 MIN=0 / MAX=0x7fffffff；后续写 1324800、2112000、2496000、3513600、4070400 等 | 此前未编目的**独立持有者**，且**会写 2112000** |
| `kworker/u32`、`kworker/u33` | 周期性成对写"policy 最大频 / 最小频" | 另一个每 policy 的请求对，见 §4（开放项） |
| `scene-daemon` | **启动采集窗口内 0 次** | 该窗口内完全不参与 |

`mi_thermald` 与实测的吻合证据（同一 req，时间 → 写入值 → 同时刻读到的上限）：

| 时间(uptime) | 写入 | 同时刻 p0 读数 |
|---|---|---|
| 60.8s | 1670400 | 1670400 |
| 68.8s | 1555200 | 1555200 |
| 97.4s | 1996800 | ~1996800 |
| 124.4s | 2496000 | 2496000 |
| 近况 | 2361600 | 2361600 |

## 3. 冷却设备不是当前约束（重要）

本次启动下**四个 CPU 相关冷却设备全部为 state 0**（即无限制）：

```
cooling_device0  cpufreq-cpu0   state=0/27
cooling_device1  cpufreq-cpu6   state=0/28
cooling_device32 cpu-cluster0   state=0/27
cooling_device33 cpu-cluster1   state=0/28
```

而同一时刻 p0 = 2361600、p6 = 1862400 仍被夹住 → 这些上限**不是冷却设备给的**，
而是 `mi_thermald` 走 `cpu_limits` 路径持有的请求。这修正了此前"上下限由 cooling device 决定"的默认假设：
冷却设备只是众多持有者之一，且在空闲/中温时并不参与。

## 4. 开放项：一个尚未命名的周期性写入者

启动日志中写入次数最多的请求 `req=0xffffff8b6818a748` 只有**两个取值，严格交替**：

```
328 次  0x465000 = 4608000   ← p6 的 cpuinfo_max
327 次  0xbb800  =  768000   ← p6 的 cpuinfo_min
```

同族还有 p0 的对应请求（0x375f00=3628800 / 0x5dc00=384000）。写入者是 `kworker/u*`（延迟上下文，无法据此定请求方），
间隔从 0.01s 到数秒不等。

两种候选解读，**均未验证**：

1. **MIN 类"提频/boost"请求在最大与最小之间切换**（置为 policy max = 请求拉满，置为 policy min = 不请求）。
   与观察相容：p6 提到 4608000 时其 policy max 仍被压着，min 生效值被夹到 policy max，故读数看不出变化。
2. 该请求已与**当前活动的 policy 对象脱钩**（驱动在 CPU 上线时重新注册，旧对象仍在被更新）。
   若成立，则可解释"写冷却设备状态/释放都无效"——更新的可能是失效对象。

要定名需在 `freq_qos_update_request` 上加**调用栈**采集（现用探针只打 req/val，无法回溯请求方）。

## 5. 模型修正：不存在单一的"2112 持有者"

综合三轮数据（会话内实测、设备树/源码枚举、启动采集），日常上限的真实结构是：

```
policy{0,6}.scaling_max_freq = min( 所有 FREQ_QOS_MAX 请求 )
```

而 FREQ_QOS_MAX 的持有者**至少有四类**同时存在：

| 持有者 | 来源 | 是否已编目 |
|---|---|---|
| `mi_thermald` | `cpu_limits` → `mi_thermal_interface` | 是（主要、最活跃） |
| `PERFLOCKSD` | 每 CPU 成对注册 MIN/MAX | **本次新增** |
| 冷却设备驱动 | `cpufreq-cpu0/6`、`cpu-cluster0/1` | 是（空闲时 state=0，不参与） |
| Scene `scene-daemon` | 档位配置 `@cpu_freqs_max` | 是（启动窗口内未出现） |

这解释了此前全部令人困惑的观测：
- **"写高无效"** —— 只要有任一持有者低于目标值，写入就不体现；
- **"释放冷却设备无效"** —— 空闲时冷却设备本来就不参与，是 `mi_thermald` 在持有；
- **数值漂移**（2112000 → 2496000 → 2227200 → 2361600）—— 各持有者随温度/场景变化，min 结果随之移动。

**对上一轮结论的修正**：此前把 2112000 归因于"Scene 的档位配置"，启动采集**不支持**该判断为**主因**——
启动窗口内 `scene-daemon` 一次都没出现，而 `mi_thermald` 与 `PERFLOCKSD` 在持续写入（PERFLOCKSD 明确写过 2112000）。
Scene 的 `@cpu_freqs_max`（2496000/2880000）更像是一个**上限天花板**，只在设备较凉时才成为 binding。

## 6. 运行状态与运维记录

- 充电模块 v1.0 开机自启正常：`engine.log` 记录 `01:20:53 [run] start … armed: node=1`，`status.sh` 显示 `node=1`、pid 4760 在跑。
- 启动采集脚本按设计一次性执行：完成 300 秒采样后**自动删除触发文件**，未残留。
- `fq_watch.sh` 过夜监视器**未能跨重启存活**（属预期，非守护进程）。已在 01:27 重新启动，
  旧日志改名保留为 `data/boot/fq_watch_boot1.log`（对应第一次启动后的观测段）。
- **运维教训**：冷却设备**编号跨重启不稳定**（本次启动 c8=cpu-hotplug7、c30=display-fps；
  上一启动 c8=cpufreq-cpu0、c30=cpu-cluster0），与 thermal zone 一样，脚本必须**按 type 名解析**，不能按编号索引。
- 采集期间注意：启动采集脚本会每 2 秒清空 tracing 缓冲，与手工 `trace` 抓取冲突（现象是"抓到 0 个事件"），
  需等其结束或改用其他缓冲。
