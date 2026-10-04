# 日常温控侦察（2026-10-04 深夜）

> 目标：在充电模块之外，找出"日常使用中 CPU/GPU 降频限速"的可控杠杆。
> 全程低风险：只读 + 少量可回滚写值实验（已还原）。

## 机制（已确认）
- 日常 CPU 限频由 **mi_thermald**（常驻 pid 4094）管理；通道：
  `/sys/class/thermal/thermal_message/cpu_limits`（写入格式 `cpuN <freq>`）。
  内核侧 `mi_thermal_interface` 的 `cpu_limits_store` → `freq_qos_update_request`；
  生效值反映在 `/sys/devices/system/cpu/cpufreq/policy{0,6}/scaling_max_freq`。
- mi_thermald 对 `cpu_limits` 持有 8 个 fd（cpu0..7），在温度状态变化时周期性写入（1-2s 粒度）。
- GPU 限速：`/sys/class/thermal/cooling_device36`（type=gpu，cur_state 0..17，越大越限）；
  mi_thermald 直接写 cur_state（fd108）。旁路：`/sys/class/kgsl/kgsl-3d0/max_gpuclk`（rw）、`gpuclk`（ro）。
- 配置在 /data/vendor/thermal/（decrypt.txt = 当前激活场景明文；SS-CPU0/6、MONITOR-GPU 目标表可见）。
  /odm/etc/thermal-*.conf 为加密场景文件（早期已建立解密分析工作区）。

## 实测（今晚）
1. **写低有效**：`cpu0 1113600`、`cpu0 384000` → scaling_max_freq 立即变为对应值。
2. **写高无效**：`cpu0 2745600`、`cpu0 3628800` → p0 保持 2112000 不变。
   kprobe 抓到写入确实发生（busybox → fqu val=2745600 / 3628800），但被其它约束压住：
   至少还有一个未知 request 持有 2112000（其更新不在 trace 窗口内）。
3. mi_thermald 自身更新同一 request 至 3628800 时，读数亦未变 → 确认存在"第二绑定约束"
   （或驱动聚合 min 语义）。→ **目前"向上抬"无门。**
4. GPU：cooling_device36 可写（8→0 写成功）；"保持低档"的抗争模式未测。
5. 可写节点盘点：cpu_limits(需 chmod 666)、cpu_nolimit_temp（接受写入；默认显示 49500）、
   boost("boost:0")、special_cpu_limit(10)、temp_aware(10)、sconfig(0)、dynamic_tj、xpu_upper_level_limit、
   screen_state、usb_online、modem/wifi/voice/torch 等；cooling_device* 大多可写。
6. kprobe：`freq_qos_update_request` 探针可用；写入者包括 busybox(我们)、mi_thermald、PERFLOCKSD。
7. 误查排除：/sys/class/msm_performance 不存在；/sys/kernel/lmh_stats_* 为 I/O error。

## 待验证的"温和开关"（下一步候选）
- `cpu_nolimit_temp` 语义（写 49500/60000 被接受；与 SS 算法关联，需负载对比实验）。
- `/data/vendor/thermal/thermal-qos-config` 的 `qos_enable`（运行时注释称"改后下次温度更新生效"）。
- `thermal_message/boost`、`sconfig` 的模式切换效果。
- props：`persist.vendor.thermal.performance.boost`、`persist.sys.turbosched.thermal_break.enable`（需重启 daemon 才可能生效）。

## 安全备注
- 任何"解除日常温控"都会明显改变散热/手感/续航；需要定义激进程度 + 安全上限（分档、可回滚）。
- 本次遗留：fqu/fqa kprobe 已禁用（保留注册）；tracing_on=0；cpu_nolimit_temp=49500；
  p0/p6=2112000/2112000；充电模块 node=1（armed）；无残留负载进程。

## 追加侦察（23:20–00:10）
### 修正
- 21:58 重启后 thermal zone 编号重排：zone75=cpu_therm、zone69=pa_therm2、zone71=display_therm、zone85=pmh0101_tz（脚本均已按 type 动态解析，不受影响）。
### 试验结果
- 屏幕开关（Dozing→Awake→Dozing）不影响 2112000 上限。
- 冷却设备映射（写入生效，且全部被 2112000 顶住）：
  - c8（cpufreq-cpu0）: state 1..12 → 被 2112000 顶住；16→1670400；20→1228800；24→787200；27→384000；0→释放（仍 2112000）。
  - c9（cpufreq-cpu6）: 1,9 → 2112000；18→1977600；27→883200。
  - c30（cpu-cluster0）: 1,9 → 2112000；18→1440000；27→384000。
- 结论：**2112000 是一条独立于冷却设备与 mi_thermald 共享 request 的"第二约束"**，目前无法从用户态抬高；需要找它的持有者。
### 持有者排查
- 全系统 fd 扫描：只有 mi_thermald 持有 cpu_limits（8 个 fd）；vendor.qti.hardware（thermal HAL）读 cpufreq 目录；scene-daemon 读 scaling_cur_freq。
- kprobe 证实写入确实发生（busybox→fqu），但读数被第二约束限制。
### 部署（等待重启采集）
- 过夜监视器：fq_watch.sh（daemon 运行中；日志 fq_watch.log）。
- 启动采集脚本：/data/adb/post-fs-data.d/95_fqboot_en.sh + /data/adb/service.d/96_fqboot_dump.sh（一次性；触发文件 fq_boot_capture.enable 已放置；采集 fq 事件 + p0/p6 5 分钟到 fq_boot.log/.state，完成后自动删除触发文件）。
- 下一步：重启一次 → 读取 fq_boot.log 定位"2112 源头"。
