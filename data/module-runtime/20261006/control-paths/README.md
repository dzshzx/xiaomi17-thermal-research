# 控制节点与驱动门控复核

阶段结论见[运行观察](../../../../docs/module-runtime-observation.md)末尾2026-10-06控制节点章节。原始驱动、库和Perf配置只保留在设备`/data/local/tmp/thermal_work/control-paths-20261006/`，本目录保存有界推导、指令和关联记录。

- `gate-replay-local.json`、`gate-replay-global.json`：从本机真实指令窗口执行，合成内存/显式调用替身；各10项通过，含48.0拒绝、热端回差46.0拒绝/45.9允许及方向清除的对照。不是完整快充回放或实机温度测试。
- `local-batt-para-atl.raw`、`global-batt-para-atl.raw`：两张本机live DT表；原始NUL分隔字符串，哈希随回放输出保存。
- `gpu-set-state.asm.txt`、`gpu-probe.asm.txt`：共享state/一条QoS请求与Hz转kHz表构建。
- `gpu-log-correlations.json`：36个GPU回落样本的ROM同state决策日志时间关联，不是逐次write追踪。
- `thermald-gpu-fd.txt`：mi_thermald持有目标GPU冷却设备可读写FD的现场证据。
- `quickchg-stop.asm.txt`：门控拒绝后的CP关闭和适配器退压路径；其他sysfs/status指令另存对应文件。
- `cpu-profile-prediction.json`、`canoe-system-ui-profile.xml.fragment`：Canoe 0x11a0配置与CPU频率表预测；不是已观察到的运行资源payload。
- `perflock-correlations.json`：既有系统record的客户端/hint/handle与MSM组合时间关联；UTC转UTC+08:00，记录不含频率参数，不证明唯一请求来源。
- `perfd-plt-resolved.json`：按真实PLT指令、GOT和.rela.plt解析的符号；本机BOLT最近符号标签可能误导。
- `input-identities.json`、`source-reference.json`：本机输入哈希与一手源码固定提交、证据范围。
- `end-status.txt`：四项持续只读任务、trace保持0和配置不变的现场记录。

只读探针有一次初始超时，另一次150秒完成且未捕获新MSM事件；记录于probe-status.json。新增perflock增量采集每20秒读取已有ring，遇到前次尾项丢失标记gap并保存快照，不开启trace、不改属性、不清记录。增量原文保留设备；接手时先检查任务存活。
