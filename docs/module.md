# 模块实现：运行 + 充电双曲线温控

## 当前结论速览

现行守护是Go静态二进制xtcd（源码`module/v3/daemon/`，包划分见module/v3/AGENTS.md）。配置项、单位、状态字段与配置层约定沿用v2；v3相对v2的行为变化见[daemon-v3.md](daemon-v3.md)「三处行为变化」与「真机验收后追加的五处变化」。各版本变化见GitHub Release正文（v3.0.8及更早见[CHANGELOG](../CHANGELOG.md)）；验收与开放项见[safety-audit.md](safety-audit.md)。保存失败、交还未确认、配置层撤下/待恢复这类故障路径的行为以`internal/engine`、`internal/layer`的代码与测试为准。

| 项 | 当前行为 |
|---|---|
| CPU | 温度:性能核[/Prime]；单位kHz；Prime省略时同state跟随；显式单簇0不限制 |
| CPU回原厂 | 由独立RUNTIME_WITHDRAW控制；旧单值零档兼容仍待完善，当前解析器会跳过该项 |
| GPU | 温度:频率Hz；0映射state0；GPU_WITHDRAW用于回原厂；默认关闭 |
| 充电 | 原厂模式force=0/WTR=0；放行force=0/WTR=1（仅曲线无合法档位时）；限流force=1、value读取核对一致/WTR=0 |
| 失败/关闭 | 充电关闭、总开关关闭、缺温度、台账/写入失败恢复原厂；恢复失败显示error |
| 重载 | 约2秒检测完整精度mtime；GPU删项后重置默认；ctl 保存时以 config.conf.lock 串行读改写 |
| 空值 | 值留空与缺项同义，均用守护内置默认（`internal/conf`）；WebUI按同一默认表显示生效值 |
| 电池保险丝 | 恢复充电，芯片降频温度暂回95°C；默认（FUSE_CPU_KEEP=1）保留CPU/GPU曲线，=0时撤CPU/GPU；TRIPPED期间可从tdie来源升级为batt |
| CP die保险丝 | 恢复充电；CPU/GPU继续按体感曲线工作 |
| re-arm | tdie看CP阈值；batt看电池及可读CP阈值；同时要求低于对应上限（FUSE_TEMP/TDIE_FUSE），满足持续时间后恢复；WebUI要求上限高于恢复温度 |
| boost | 独立开关；启用时校核为1，关闭时为0；退出尝试恢复1 |
| 配置层 | TJ_LAYER=1：/odm/etc哈希一致才放置删DYNAMIC-TTJ段的载荷并重启mi_thermald；他人文件或其他温控模块在场则skip；撤下只删本模块哈希的文件 |
| 芯片降频温度 | 持有dynamic_tj=TJ_TARGET（80000..105000）；TJ_GUARD持续TJ_GUARD_HOLD秒退回95000，低于TJ_GUARD_REARM持续TJ_GUARD_COOL秒恢复；电池跳闸及退出回95000 |
| GPU场景限频 | GPU_STOCK_OFF=1用去专用GPU段载荷；电池保险丝且FUSE_CPU_KEEP=0时换回保留GPU段载荷 |
| 充电回差 | CHARGE_HYST（0.1°C，默认10，上限50）：升温立即进档，降温低于档阈值减回差才放松 |

默认值以守护的`internal/conf`（`sh ctl.sh defaults`输出）与`module/v3/config.default.conf`为准。运行值是请求上限，最终结果还受其他QoS/固件客户影响；硬件原生最高档为 CPU 3.6288/4.608GHz、GPU 1200MHz。

## 1. 运行侧：替代式 CPU 频率曲线

### 为什么是"替代式"
`scaling_max_freq = min(所有 FREQ_QOS_MAX 请求)`。原厂 mi_thermald 通过 SS 表持有 2745600 的请求，
**模块无法在叠加语义下突破它**（只能更保守）。做法：

1. 写 `cpu_nolimit_temp = RUNTIME_TRIGGER`（默认 51000）→ mi_thermald 豁免 SS 表限频；
2. 模块自己通过 `cpu-cluster0` / `cpu-cluster1` 冷却设备的 `cur_state` 施加曲线，成为唯一下限来源。

代价：模块成为唯一限频者，因此必须自带保险丝（见 §3）。

### 曲线语义
`RUNTIME_CURVE` = `温度(0.1°C):性能核上限[/Prime核上限]`，选档与回差规则见 `config.default.conf` 注释与 `curve.UpperIndex`、`curve.UpperHyst`。

- 两个簇独立可选，实测互不影响（只压其一，另一簇的 `scaling_max_freq` 不变）。
- Prime 核值省略时按与性能核**相同的 state 索引**跟随，不按频率等价查表：按频率查表时曲线值 3628800 在 p6 表里会被吸附到 3398400，性能核被多降一档（实测抓到的 bug）。
- `RUNTIME_WITHDRAW` 单独成项的原因：`cpu_nolimit_temp` 是**全局**节点，交还必然同时影响两簇，无法只作用于一个簇。

### 冷却设备标定
标定表 `module/v3/freq_table.conf`、`gpu_freq_table.conf` 是档位的唯一来源，头注释写明了为什么不能用 `scaling_available_frequencies` 推、为什么只用 cluster 系列 cdev。

### 体感温度：模块自行合成
原厂限频目标是握持体感温度，没有 sysfs 节点，模块复现原厂公式（权重与兜底见 `internal/body/body.go`）。权重能硬编码的依据：`[VIRTUAL-SENSOR-FORMULA-*]` 全设备只在 `thermal-normal.conf` 里定义一次，写入 `sconfig=6/11/7` 后取回的 `decrypt.txt` 中定义块数量均为 0（只是引用方），即权重是全局单例、与场景无关。

### 设定的是「上限」而非「定频」
曲线写入冷却设备 `cur_state` → 经 freq_qos 的 MAX 请求 → 限制 `scaling_max_freq`，不设下限，governor 仍自由调频。实测上限设 3187200 时 12 秒内用到 21 个档位、最高正好卡在 3187200、大部分时间停在 787200：省电行为完全保留。

本模块不提供「定频」（锁 min = max）：那会显著增加功耗与发热，且与原厂动态调频策略冲突。

### boost 频率与硬件规格
- policy6 的 4608000 / 4512000 来自 `scaling_boost_frequencies`，是驱动原生档位，不是本模块添加的。
- 需 boost 启用才可达：`/sys/devices/system/cpu/cpufreq/boost` 写 0 后 `cpuinfo_max_freq` 与 boost 列表不变，但不限制冷却设备时 p6 `scaling_max_freq` 最高只到 4396800；写回 1 即恢复。
- 两簇 MIDR 不同（`0x512f0021` / `0x513f0021`）：policy0 为 6 个 Performance 核（硬件上限 3628800，原厂 SS 表标称 2745600），policy6 为 2 个 Prime 核（硬件上限 4608000，原厂 SS 表标称 2438400），与 SM8850 公开规格一致。

本模块**不做超频**：所有写入的频率都来自驱动自己的频率表，不超出 `cpuinfo_max_freq`。

## 2. 充电侧：分级电流上限

- 控制入口：votable `curr_max` 的 `force_val` + `force_active=1`。
  实测 `force_active=1` 后选举层被完全接管：`effective=DEBUG_FORCE_CLIENT type=Min v=<force_val>`，
  channel / adapter / jeita 三个投票者全部被忽略。
- 曲线语义：`温度(0.1°C):电流上限(mA)`，每档温度是该档的上界（`curve.ChargeBand`）；某档 `0` = 这一段回原厂（`force_active=0` + `wired_thermal_remove=0`）。
- 自动钳位（`CHARGE_CLAMP=1`）按 `adapter` 投票取 min，避免超出适配器规格；en=1 且 v=0 时不强制、交给系统。
- **与原厂温控投票的关系（有意保留的设计，issue #1 C1）**：限流期间 jeita / thermal 等投票不参与，曲线值高于它们时以曲线为准（例如电池 44–45°C 时 JEITA 实测约 8.1A，曲线可给更高电流）。电池过热保护（FUSE_TEMP）和固件 48°C 快充门控仍在。
- **首档以下的系统保护**：force 会让台账忽略 jeita 等投票，所以电池温度低于首档时，写入值再钳到 `jeita` 与 `sw_ocp` 投票，保留低温段原有的电池温度保护；首档及以上按上一条决定，以曲线为准。
- 放行（`wired_thermal_remove=1` + `force_active=0`）只在曲线没有合法档位时出现；WebUI 与 `ctl` 都要求至少一档。

### 停充档不用 `force_val=0`
实测写 `force_val=0` 后 `effective=DEBUG_FORCE_CLIENT v=0`，设备仍在充电（-1.07A）。当时 SOC=98–99%，处于恒压段，实际电流远低于所有测试值，无法区分"0 = 停充"还是"0 = 无限制"。因此"停充"一律用回退原厂实现（语义确定）。

> 待办：放电到 <85% 后重跑 `scripts/calib_forceval.sh`，确定 force_val 的单位与实际约束力。标定原始记录在 `data/calibration/`。

## 2b. 省电开关：系统 boost（独立项，不属于曲线）

`BOOST_ENABLE` 控制 `/sys/devices/system/cpu/cpufreq/boost`（=0 时 Prime 核上限 4396800，=1 时 4608000）。

- 刻意做成独立开关而非曲线的一部分：它是全局节点，两簇都受影响，塞进曲线会让按簇的语义变复杂；而且它对温度的边际作用远小于降频，定位是用户主动的省电选项。
- 与保险丝不联动：关闭 boost 本身更保守，没有理由在过热时把它打开。
- 内核节点重启归默认，且有性能工具在 powersave 档写 `0` 且不恢复，所以守护每轮校核并写回。

## 2d. GPU 上限曲线（独立项，默认关闭）

- 默认关闭：GPU 侧的收益面比 CPU 窄（日常负载只用 160-382MHz，见 `gpu-thermal.md`），只有游戏/图形密集应用会撞到上限。
- 施加对象：冷却设备 `type=gpu`（内核 `qti_devfreq_cdev`），缺失时退化到 `type=kgsl`（专有，语义等价）。
- **必须每轮重写**：原厂 `MONITOR-GPU` 每 1 秒按体感与场景改写同一个 cdev，而场景切换会立即改写（`cgod` 等档位与温度无关），所以只写一次必被覆盖。

## 2e. 温控配置层与芯片降频温度

mi_thermald 只在 dynTj 目标变化或自身重启时把 dynamic_tj 下发到 17 个 trip（CPU 两个 hw trip、gpuss-0..10 与 nsphmx-0..3 的 trip2），而目标值来自各场景配置里 `device=dynamic_ttj` 的 monitor 段（段名各异）。删除这些段后 mi_thermald 不再改写 dynamic_tj，模块写入的值在场景切换、进出相机与 mi_thermald 重启后都保持。机制证据见 [lmh-mechanism.md](lmh-mechanism.md)。

- **载荷**：`xtctool dyntj-strip` 离线生成四套载荷（base/nogpu/nochg/nogpu-nochg），`--strip-gpu` 另删专用 GPU 段，保留 BCL 等混合段；放置前核对 `/odm/etc` 哈希与 manifest，目录内有他人文件或其他温控模块时跳过、不覆盖。
- **降频点核对**：持有期间逐个读取各 trip，dynamic_tj 已是期望值而某个 trip 不同时由模块直写。原因是固件偶发拒绝 mi_thermald 的下发（-13），见 [lmh-device-trials.md](lmh-device-trials.md)“配置层持有dynTj与-13来源”。
- **持有与保护**：持续时长基于`/proc/uptime`计算，但实际检测和动作仍需等到下一次循环评估；不能据此宣称响应不受阻塞影响。CPU 固件拒绝高于 105000 的值（ret=-34），GPU/NPU trip 无此上限。
- **ROM 绑定**：载荷由 OS4.0.0.32.XPCCNXM 的 `/odm/etc` 生成并入库，运行时只比对 `/odm/etc` 哈希。系统升级到 OS4.0.4.0 后 `/odm/etc` 105 个文件未变，载荷仍被接受；`/odm/etc` 变化后会跳过，需要重新生成、替换 `module/v3/thermal*/` 后发新包。生成工具固定 mi_thermald ELF 的 SHA-256，OS4.0.4.0 的 ELF 已不同、工具会拒绝运行，处理规则见 `tools/internal/thermalcfg/codec.go` 的 `CodecPin` 注释与 safety-audit 第 10 项。

## 2c. 重启后必须重新发现的三类编号

冷却设备编号、温度传感器 zone 编号与充电台账的两段 `/dev` 目录名每次开机都会变，模块一律按 `type` 名或 glob 动态解析（三次开机实测见 [repo-checks.md](repo-checks.md)「第 1 项的由来」，两次重启的捕获日志在 Git 历史 83a239f:data/boot-verify/）。台账是挂在 `/dev` 下的 debugfs，可能晚于守护出现，期间充电交给系统（见 safety-audit 第 10 项）。

## 3. 保险丝（最高优先级）
电池 `FUSE_TEMP` + CP die `TDIE_FUSE`，各自的动作与恢复见速览表与 `config.default.conf`。保险丝检查排在曲线之前；充电曲线只在 `state=ARMED` 时施加，CPU/GPU 曲线按 `RT_ALLOW` 判断，不会互相打架。

注意：`wired_thermal_remove=1` 撤销相关驱动的 10 路投票；`force_active=1` 覆盖 `curr_max` 选举，适配器钳位只是模块的一项保护，软件保险丝也不构成安全保证，所有保护层的效果必须分别验证。共享节点释放后可能被 `mi_thermald` 改写，测试只断言模块不再写回，不断言释放后的具体值。

## 3b. 充电段配置层与电池保险丝范围

mi_thermald 另有一层按**机身温度**压充电的规则，`wired_thermal_remove` 对它无效：

| 段 | 作用 | normal 场景阈值 |
|---|---|---|
| `MONITOR-BAT`（monitor，device=battery） | 设 cooling_device `battery` 档位 = `wired_ctrl_limit`，驱动 15 档各通路电流表 | 机身 34–45°C 对应 5–15 档 |
| `SIC-BAT`（sic，device=thermal_fcc_override） | PID 输出写 `wired_chg_curr`（电池充电电流上限），钳位到表的 min/max | 机身 45.5/46.0/46.5°C 起上限 1000/500/300 mA |

机身 46°C 以上电池电流被压到 1A 以下，快充芯片（电荷泵）无法工作，只剩 9V 普通充电约 5–8W。电池 48.0°C 系统 JEITA 停充，<46°C 恢复，与此无关。

`CHG_STOCK_OFF=1` 时配置层改用去掉这两类段的载荷集（`nochg` / `nogpu-nochg`，共删 148 段，102 个无线充电段保留）。载荷集由 `GPU_STOCK_OFF` 与 `CHG_STOCK_OFF` 共同决定（都开为 nogpu-nochg）；任一保险丝触发期间充电段换回，电池保险丝且 `FUSE_CPU_KEEP=0` 时 GPU 段也换回。去掉后机身温度不再是充电限制条件。

### 3c. 芯片温度曲线（实验项，默认空）

`TJ_CURVE`（格式同 `RUNTIME_CURVE`，阈值为 m°C；选档是“到达阈值起生效、低于首档不限”，不是上界读法）按 CPU 核心传感器（cpu-0-*/cpu-1-*）最高温度算出每簇档位，与机身曲线每簇取较严。两轮满负载对照（基线与 `100000:3628800/3859200 103000:3302400/3513600`）：性能核 107–108°C、超大核 104–105°C，固件 LMH 介入 100%，超大核实测 2.84→2.39 vs 3.14→2.41GHz，电池 43→48.5°C 均约 130 秒。固件 105°C 温度闭环已是实际上限，模块叠任何上限都无益；只有散热能提高持续性能。功能保留供轻负载试验，不建议设置。

### 3d. 刷新率温控阈值（system.prop）

MIUI 刷新率策略（system_server，miui-services.jar `com.miui.server.mirim.policy.RefreshRatePolicy`）由 libmiui_service.so 读 `board_sensor_temp` 经 JNI 通知，机身温度 > `persist.sys.smartpower.display_thermal_temp_threshold`（默认 46）即拦截所有交互触发的 120Hz 升频（日志 `[Intercept] reason=thermalWarning`），基础渲染率由内容检测决定（空闲 60、交互 90）。它不经 mi_thermald，配置层与冷却设备无效。模块用 `system.prop` 改这个属性（值与加载方式见该文件头注释）。证据：手机 thermal_work/refresh-rate-20261008（反编译摘录）。

## 4. WebUI（KernelSU 内置，不开端口）

读写约定与页面结构见[webui.md](webui.md)。
