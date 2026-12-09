# scripts/ 索引

按用途分组。**先查这里再写新脚本**——避免同一用途出现多份实现。各脚本的完整用法、参数与退出码见脚本开头的注释。

## 检查与测试

各项检查由 `check.sh` 一次跑完，也可按其中的命令单独运行（研究原型回归的命令见 `docs/strategy-engineering.md`）。

| 脚本 | 用途 |
|---|---|
| `check.sh` | **检查**：交付前离线检查的唯一清单，任一失败即停；合入（`wt land`）、手动或定时的 CI（ci.yml）与发版工作流（release.yml）都调用它 |
| `python-allowlist.txt` | **Python 允许清单**：只列冻结目录，check.sh 核对；新工具用 Go 写成 xtctool 的子命令 |
| `guard.sh` | **仓库代码规范检查**：拦写死节点路径 / shell 语法 / WebUI 写死版本号 / module.prop 非占位版本 / docs 与 scripts 未登记到索引。CI 也跑 |
| `gatelib.sh` | **检查共用函数与常量**：跨仓同步（gate-sync），不单独改 |
| `lint.sh` | **检查器与上限**：shellcheck、staticcheck、eslint、复杂度与行数上限 |
| `xtctool webui-mock` | WebUI 离线模拟页（`--help`） |
| `xtctool webui-agent` | WebUI 自动化：按「角色 + 名字」操作页面、核对无障碍约定；连真机时会真的写配置（`--help`，docs/webui.md「无障碍与自动化」） |
| `xtctool webui-vd` | 后台虚拟屏：在手机上另开一份模块页面供 webui-agent 操作，在手机 Debian 的仓库 checkout 里运行（`--help`，docs/webui.md「后台虚拟屏」） |
| `vdisplay/VdHold.java` | `xtctool webui-vd` 推到手机上的程序源码；构建产物在已忽略的 `vdisplay/build/` |
| `gen_webui_icons.js` | 从本地的 COUI-Kit 克隆生成 `module/v3/webroot/icons.js`；只写这一个文件。图标的权利归属见 docs/webui.md「视觉规格」 |
| `deploy_inplace.sh` | 设备端原地部署模块 ZIP（校验、备份、逐文件覆盖并核对，失败按备份回滚）。改安装目录，仅在用户要求时使用 |

## 发布

| 脚本 | 用途 |
|---|---|
| `build_daemon.sh` | 构建 v3 守护二进制 `module/v3/xtcd`；`--host <路径>` 出本机架构版供离线测试。产物已忽略不入库 |
| `go -C module/v3/daemon run ./cmd/release zip` | 打包 module/v3 为模块 zip（参数见 `module/v3/daemon/cmd/release/main.go` 包注释） |
| `go -C module/v3/daemon run ./cmd/release version` | 算下一版版本号与 tag；只读 git |
| `go -C module/v3/daemon run ./cmd/release notes` | 生成 Release 正文；只读 git |
| `module/v3/daemon/cmd/release` 的 `go test` | 打包清单回归，随守护的 `go test` 运行 |

## 采集（设备端）

| 脚本 | 用途 |
|---|---|
| `capture_scenes.sh`、`scan_scenes*.sh` | 遍历 `sconfig` 索引抓取场景策略 |
| `collect.sh` | 循环抓 mi_thermald 每次切场景时写出的明文 `decrypt.txt`，写到 `/data/local/tmp/thermal_work/scenes/` |
| `fq_watch.sh` | freq_qos 事件监视 |
| `hotwatch.sh`、`hold_study.sh` | 温度/限流保持行为观察 |
| `chargelog.sh`、`load_cpu.sh` | 充电过程记录、CPU 负载施加 |
| `gpu_load.sh` | GPU 负载施加与采样（原生 screencap\/screenrecord），含上限对照与 `gpu_clock_stats` 档位证据 |
| `perf_probe.sh` | 日常温控对抗探针：会写 CPU/GPU 上限并施加负载，结束还原 |

写设备端脚本时的坑：

- Toybox 的 `sha256sum -c` 不处理 stdin 却返回 0（Linux 上的测试不暴露，手机上篡改用例才失败）；手机 shell 里校验要显式 `-c -`，并核对完整的「文件: OK」输出。
- 读 `/sys/power/wakeup_count` 会阻塞到下一次唤醒事件，采集脚本不要读它。
- 手机 mksh 上一次外部命令（date、stat、mv、cut 等）约 3–8 ms CPU，命令替换调用 shell 函数约 0.4–1.2 ms，内建读取接近 0（微基准见 [data/field-review/20261020](../data/field-review/20261020/README.md)，另一份原始输出在 Git 历史 a5d880b:data/daemon-overhead/20261020/bench2-output.txt）。

## 标定

| 脚本 | 用途 |
|---|---|
| `cdef_map.sh` | 冷却设备 state ↔ 实际频率 的权威标定 |
| `calib_forceval.sh` | votable `force_val` 语义标定（**需低 SOC 才有区分度**） |

## 冻结件（`frozen/`）

一次性研究脚本与快照，冻结不改：不新增、不修改。新工具用 Go 写成 xtctool 的子命令。

- 热控表与实际输出的离线比对：`compare_models.py`、`seq.py`、`verify_sic.py`，用法见 docs/thermal-verify.md；`analyze_synth.py` 见 docs/daily-thermal.md。
- 反汇编与分析：`extract_debugdata.py`、`dump_symbols.py`（docs/mithermald-analysis.md）、`mca_events.py`（docs/mca-events.md）、`find_const3.py`（docs/scenario-ids.md）、`scenario_*.py`（docs/scenario-matrix.md）。本机反汇编 vendor 模块用 `references/disassembly/*.analysis.ko`（如 `aarch64-linux-gnu-objdump`）。手机端可用 MT 管理器 MCP 的原生 ELF 分析：把 `.ko` 作为 `lib/arm64-v8a/*.so` 条目放进一个 APK 工作区，再用 `mt_apk_native_inspect`、`disassemble`、`xref` 查符号与反汇编。
- 受控实验（设备端，放在 `experiments/` 下）：`experiments/expD/expD_orchestrator.sh`、`experiments/expE/expE_orchestrator.sh` 是 D/E 两组充电受控实验的编排脚本（等 USB 上线、起负载、建 `arm_trigger` 让守护写 `wired_thermal_remove=1`、等红线还原后收尾）。写开关的守护脚本在 Git 历史 a5d880b:scripts/frozen/expA_guardian_v05.sh。结果见各自目录的 `EXP_*_RESULT.md` 与 docs/experiments.md。
- 开机（设备端）：`boot/` —— 一次性开机采集脚本（freq_qos 探针与 p0/p6 采样，需触发文件），产物与结果见 `data/boot/` 与 docs/daily-thermal.md「启动采集结果」。

`pdp_evidence.py`：对固定SHA-256的PDP固件副本生成有界Thumb反汇编，并检查通知头/回调指针；不读取或写入运行时MMIO。参数：固件副本、输出目录。

`map_tsens.py`：只读解析保存的live DTB，输出TSENS控制器、thermal-sensors引用与传感器编号映射。用法：`uv run --script scripts/frozen/map_tsens.py live.dtb 输出.json`。

`pdp_window_trace.py`：固定PDP镜像的DVFS窗口、LLM来源6/20有界指令回放；使用合成内存，生成21个用例的路径与请求记录。用法 `uv run --script scripts/frozen/pdp_window_trace.py 固件副本 输出目录`。

`pdp_plm_trace.py`：固定PDP镜像的PLM请求、两路汇总、通知门控和普通LEVEL_GET有界回放；含140项定向/固定种子组合检查，依赖`pdp_window_trace.py`解释器。用法 `uv run --script scripts/frozen/pdp_plm_trace.py 固件副本 输出目录`。

`charge_band_summary.py`：按电池温度档与亮/熄屏汇总 `charge_only_observe.sh` 的电池端功率（脚本开头注释里的路径仍是 `scripts/`，实际在 `scripts/frozen/`）。

`module_incident_detect.py`：离线读取旧10秒module-monitor日志，检测目标之外的CPU上限及低净电池电流；返回1表示已观察到症状，0表示本数据未检出，不能用来证明因果或完整验收通过。

---

> 新工具先登记用途与副作用。一次性产物先列清理候选，完成汇报并获确认后处理；保留承担复现用途的历史实验。

## 安全状态机回归

守护状态机、配置层、芯片保护、ctl 与安装/卸载脚本的本地测试都在 `module/v3/daemon` 的 Go 测试里（与 shell 版用例的对应见 docs/daemon-v3.md「测试与对照核对」）。

`tools/internal/deploytest`：Go 测试在临时目录经子进程运行真实`deploy_inplace.sh`，覆盖正常部署、拒绝、校验与复制失败、回滚失败、重启失败各路径；改部署脚本后运行 `go -C tools test -count=1 ./internal/deploytest`。不碰真实模块目录（`XTC_DATA`、`XTC_MODDIR` 指向临时目录）。

`test_webui_units.js`：WebUI 离线单元测试（范围见文件头与各节注释）；DOM 只用最小模拟对象，不替代真实页面验收。

`lmh_monitor.sh`：Android 只读 LMH 采集，按 type 区分两簇热点/GPU/阈值，LMH 前后采样与分项功耗，不生成负载。

`lmh_step.sh`：Android 单步负载采集，可选固定频率、保持 dynTj 或直写 hw-trip，带温度/USB 中止与退出恢复（用法与中止线见脚本头）。

`trip_kprobe.sh`：Android 只读 kprobe，记录谁在何时写 trip 温度（用法见脚本头；stop 会删除探针和实例）。

`trip_guard_observe.sh`：cpu-hw-trip 保持原型，会写两个 CPU trip，退出时恢复；依赖 `/data/local/tmp/eta/trip_kprobe.sh`（见脚本头）。

`lmh_matrix.sh`：按步调度 `lmh_step.sh`，任一步中止即停止（步格式见脚本头）。

`real_load_observe.sh`：真实应用负载的只读记录，CPU/GPU 达 105°C 或电池达 45°C 时写警告（用法见脚本头）。

`charge_only_observe.sh`：只读充电记录器（设备端，用法见脚本头）。

`stale_observe.sh`：只读观察state.txt的ts_epoch与当前时间之差，检验WebUI 30秒过期阈值在真机长轮次下是否误报。

`xtctool dyntj-strip`：离线生成 `module/v3/thermal*/` 四套配置层载荷（删 `dynamic_ttj` 段，可选 `--strip-gpu`、`--strip-charge`，往返校验）；不安装、不重启 mi_thermald。读固定 SHA-256 的 mi_thermald ELF，ELF 变了会拒绝运行，须先按 safety-audit 第10项对新 ELF 重新审查编解码。`release zip` 默认打入这四套并核对 manifest 哈希，`--thermal-payload*` 可换候选目录。

有线充电节流段的删除（`--strip-charge`）只删已核验 schema 的 monitor/device=battery 与 sic/device=thermal_fcc_override 段，其余无线、BCL 等混合段逐字节保留；代码在 `tools/internal/thermalcfg`。

`xtctool load-thermal`：离线汇总 `lmh_step.sh` 输出（稳态温度、LMH 首次下降、各时间窗请求与时钟），不碰设备。

`trace_lmh_limits.sh`：Android短时独立trace实例，同时观察SCMI PERF普通/快速通道的LIMITS_SET和LEVEL_SET及LMH事件；20秒后保存并清理。不修改温控配置，不制造负载。

## 模块连续运行观察

`module_observe.sh`：Android持续只读采集，睡眠2秒，按type发现CPU/GPU/内部传感器，双读LMH；详情约每5轮和CPU异常转换时记录，写到新的证据目录。无负载、无sysfs或追踪控制写入。

`perf_requests_observe.sh`：在已创建的证据目录持续采集MSM性能请求、CPU策略、LMH前后读数，睡眠1秒。只读节点，按小时分输出文件。

`charge_ring_observe.sh`：在已创建的证据目录读取默认已启用的MCA充电缓冲和charge_info，睡眠2秒；不修改日志开关/等级。缓冲抽样不是完整事件流。

上述采集持续到停止、进程退出或重启，不自动删除证据。应留意存储占用。

`measure.sh`：Android 只读，测真实守护的 CPU 与 state.txt 更新最大间隔，用于 docs/daemon-v3.md 真机验收第2项（用法见脚本头）。

`xtctool quickcharge-gate`：对固定 SHA-256 本机 quickchg KO 的温度门控核心做有界 AArch64 执行，需要 aarch64-linux-gnu-objdump；不读写实时节点，不代替高温硬件验收。

`perflock_records_observe.sh`：Android 只读增量采集 `/proc/perflock_records`（原文时间为 UTC），每小时新文件，环覆盖时标记可能缺口。

## 策略工程原型（离线）

以下 `xtctool` 子命令都在 `tools/`（不随模块发布），用 `go -C tools run ./cmd/xtctool <子命令> ...` 运行。

`xtctool codec`：读取固定SHA-256原厂mi_thermald ELF作为数据，重建white-box解包，AES-CBC用Go标准库；同时严格核对legacy和明文源，映射控制文件按原字节保留。输出到新目录，派生材料不打印/写文件；不执行vendor ELF，不改属性。

`xtctool gpu-profile`：只移除已核验schema的专用GPU monitor段，所有混合保护段和其它明文原始字节保留；可用本机codec生成分离的加密配置候选。不安装/挂载/重载，没有开关/退出恢复胶水。

`xtctool perf-audit`：审计捕获XML的标量与变长payload，映射节点并按显式logical/physical cluster绑定与捕获频表预测。只写JSON报告，opaque payload不猜语义。

`xtctool perf-ui-cap`：在分离目录生成4个精确Canoe 0x11a0 UI提示的MAX删除候选，保留MIN/GPU/调度等资源与其它XML语义；不替换配置或重启服务。

`xtctool quickcharge-baa`：检查本机quickchg KO身份，执行真实BAA更新器核心后接温度门控；合成内存，显式分配/复制/释放/日志模拟函数，不打开/dev接口。各表12项，结果不构成高温实机验收。更新器的`allocationFailAt`可注入分配失败，命令行不注入。

离线正反例在 `tools/internal/thermalcfg`、`perfaudit`、`quickcharge` 三个包的 Go 测试里（BAA 回放一项需要 aarch64-linux-gnu-objdump，缺少时跳过）：`go -C tools test -count=1 ./internal/thermalcfg ./internal/perfaudit ./internal/quickcharge`。
