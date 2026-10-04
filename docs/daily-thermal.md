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
