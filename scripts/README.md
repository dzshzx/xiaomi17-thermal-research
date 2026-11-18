# scripts/ 索引

按用途分组。**先查这里再写新脚本**——避免同一用途出现多份实现。各脚本的完整用法、参数与退出码见脚本开头的注释。

## 检查与测试

门禁 `check.sh` 一次跑完的各项可单独运行（研究原型回归的命令见 `docs/strategy-engineering.md`）：

```sh
bash scripts/guard.sh            # 仓库守卫，各节全跑
sh scripts/lint.sh               # 检查器、函数复杂度与代码文件行数上限
node scripts/test_webui_units.js # WebUI 语法与 pure 段换算
(cd module/v3/daemon && go vet ./... && go test -count=1 ./...)   # Go 守护单元测试（本机架构；含安装与卸载脚本约定用例）与打包清单回归
(cd tools && go vet ./... && go test -count=1 ./...)   # 研究与 WebUI 工具：原地部署、策略工程原型、LMH 负载分析、WebUI 工具（-run 选包内用例，如 -run TestDeployInplace）
```

| 脚本 | 用途 |
|---|---|
| `check.sh` | **门禁**：交付前离线检查的唯一清单，任一失败即停；合入（`wt land`）、推送 CI（ci.yml）与发版工作流（release.yml）都调用它 |
| `python-allowlist.txt` | **Python 允许清单**：仓里留下的 Python 只能是这里列出的文件或目录前缀下的文件（`data/` 与 `scripts/frozen/` 两个目录），check.sh 的 `python_allowlist` 一项核对。这些脚本冻结不动；新工具用 Go 写成 xtctool 的子命令 |
| `guard.sh` | **仓库守卫**：拦写死节点路径 / shell 语法 / WebUI 写死版本号。CI 也跑 |
| `gatelib.sh` | **门禁共用函数与常量**：check.sh、lint.sh 读入的检查函数（Python 允许清单、Go 版本断言、豁免标记、`go run` 取检查器）与工具版本、上限；与别的仓逐字节相同，由同步命令 gate-sync 写入，不单独改。无副作用 |
| `lint.sh` | **检查器与上限**：ruff、shellcheck、staticcheck、eslint 与各语言的函数认知复杂度上限（不接受 `# noqa: complexipy`、`gocognit:ignore`、`biome-ignore`、行内 `eslint-disable`，仓里不许有别的 Biome 配置）；代码文件行数上限；`data/`、`references/`、`experiments/`、`scripts/frozen/` 不查。工具版本与上限固定在 `gatelib.sh` 与 `scripts/eslint/package-lock.json` |
| `xtctool webui-mock` | WebUI 离线模拟页：注入模拟 KernelSU 桥接与真实命令输出，生成可操作页面与强制深色版；`?sc=` 切换场景，写命令与提示记录在不显示的 `#mockcmds`、`#mocktoast`（role=log） |
| `xtctool webui-agent` | WebUI 自动化：经 DevTools 协议读页面的无障碍树，按「角色 + 名字」点击、设值、读文字、截图，`audit` 核对无障碍约定，`script` 从标准输入批量执行。连无头 Chromium（`--endpoint tcp:主机:端口`）或真机模块页面（`--endpoint webview`，需 root 与管理器的 WebView 调试）。副作用：`click`、`set`、`key`、`eval` 真的操作页面，连真机时开关与保存会真的写配置；本身不启动浏览器、不碰模块文件。约定与示例见 docs/webui.md「无障碍与自动化」 |
| `xtctool webui-vd` | 后台虚拟屏（附属小工具）：在手机上建一块看不见、不抢主屏焦点的虚拟屏，把管理器里已打开过的模块页面另开一份到上面，之后用 `xtctool webui-agent --endpoint webview` 操作。在手机 Debian 的仓库 checkout 里运行（经 `sudo nsenter` 到 Android 一侧），说明见 `xtctool webui-vd --help` 与 docs/webui.md「后台虚拟屏」。副作用：`/data/local/tmp/eta/vd` 下放 dex、命令管道与日志；启动一个 system 身份的常驻进程（`stop` 或到时自动退出，默认 30 分钟）；在管理器进程里多开一个页面实例（`stop` 时关掉）；带状态栏时系统在这块屏上放一份桌面与壁纸（随虚拟屏消失）；`build` 第一次会从 Google Maven 下载 D8（固定版本与哈希，缓存在 `~/.cache/xtc-webui-vd`）。不改模块与配置 |
| `vdisplay/VdHold.java` | `xtctool webui-vd` 推到手机上的程序源码；构建产物在已忽略的 `vdisplay/build/` |
| `gen_webui_icons.js` | 从本地的 COUI-Kit 克隆生成 `module/v3/webroot/icons.js`；只写这一个文件。图标的权利归属见 docs/webui.md「视觉规格」 |
| `deploy_inplace.sh` | 设备端原地部署模块 ZIP（校验、备份、逐文件覆盖并核对，失败按备份回滚）。改安装目录，仅在用户要求时使用 |

## 发布

| 脚本 | 用途 |
|---|---|
| `build_daemon.sh` | 构建 v3 守护二进制 `module/v3/xtcd`；`--host <路径>` 出本机架构版供离线测试。产物已忽略不入库 |
| `go -C module/v3/daemon run ./cmd/release zip` | 打包 module/v3 为模块 zip，写 `module/release/`；`--version X.Y.Z` 把版本写进包里的 module.prop 并读回核对（不改仓库文件），参数见 `module/v3/daemon/cmd/release/main.go` 包注释 |
| `go -C module/v3/daemon run ./cmd/release version [--bump patch]` | 按最高的纯 vX.Y.Z tag 算下一版，HEAD 已带纯 tag 时沿用它（续跑没发完的版本），打印版本、tag、versionCode、基线与 HEAD 的版本 tag；只读 git |
| `go -C module/v3/daemon run ./cmd/release notes [--since <上一版tag>] <tag>` | 生成 Release 正文（源提交、上一版以来改到 module/v3/ 的提交、安装包信息），写到标准输出；只读 git |
| `module/v3/daemon/cmd/release` 的 `go test` | 打包清单回归：断言 ZIP 条目正好是 `git ls-files module/v3` 推出的运行文件；不构建 xtcd，不写 module/release/。随守护的 `go test` 运行 |

## 采集（设备端）

| 脚本 | 用途 |
|---|---|
| `capture_scenes.sh`、`scan_scenes*.sh` | 遍历 `sconfig` 索引抓取场景策略 |
| `collect.sh` | 循环抓 mi_thermald 每次切场景时写出的明文 `decrypt.txt`，写到 `/data/local/tmp/thermal_work/scenes/` |
| `fq_watch.sh` | freq_qos 事件监视 |
| `hotwatch.sh`、`hold_study.sh` | 温度/限流保持行为观察 |
| `chargelog.sh`、`load_cpu.sh` | 充电过程记录、CPU 负载施加 |
| `gpu_load.sh` | GPU 负载施加与采样（原生 screencap\/screenrecord），含上限对照与 `gpu_clock_stats` 档位证据 |
| `perf_probe.sh` | 日常温控对抗探针：把 policy0/policy6 上限写高、GPU 冷却设备写 0，施加 6 进程负载 100 秒并每秒采样，结束还原原值。会写 CPU/GPU 上限并施加负载 |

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

一次性研究脚本与快照，冻结不改：不新增、不修改，`lint.sh` 不查；Python 都在允许清单的 `scripts/frozen/` 一行下。新工具用 Go 写成 xtctool 的子命令。

- 热控表与实际输出的离线比对：`compare_models.py`、`seq.py`、`verify_sic.py`，用法见 docs/thermal-verify.md；`analyze_synth.py` 见 docs/daily-thermal.md。
- 反汇编与分析：`extract_debugdata.py`、`dump_symbols.py`（docs/mithermald-analysis.md）、`mca_events.py`（docs/mca-events.md）、`find_const3.py`（docs/scenario-ids.md）、`scenario_*.py`（docs/scenario-matrix.md）。本机反汇编 vendor 模块用 `references/disassembly/*.analysis.ko`（如 `aarch64-linux-gnu-objdump`）。手机端可用 MT 管理器 MCP 的原生 ELF 分析：把 `.ko` 作为 `lib/arm64-v8a/*.so` 条目放进一个 APK 工作区，再用 `mt_apk_native_inspect`、`disassemble`、`xref` 查符号与反汇编。
- 受控实验（设备端，放在 `experiments/` 下）：`experiments/expD/expD_orchestrator.sh`、`experiments/expE/expE_orchestrator.sh` 是 D/E 两组充电受控实验的编排脚本（等 USB 上线、起负载、建 `arm_trigger` 让守护写 `wired_thermal_remove=1`、等红线还原后收尾）。写开关的守护脚本在 Git 历史 a5d880b:scripts/frozen/expA_guardian_v05.sh。结果见各自目录的 `EXP_*_RESULT.md` 与 docs/experiments.md。
- 开机（设备端）：`boot/` —— 开机采集脚本，以及装机模块的配置与运行日志快照（来源见 MANIFEST.md）。

`pdp_evidence.py`：对固定SHA-256的PDP固件副本生成有界Thumb反汇编，并检查通知头/回调指针；不读取或写入运行时MMIO。参数：固件副本、输出目录。

`map_tsens.py`：只读解析保存的live DTB，输出TSENS控制器、thermal-sensors引用与传感器编号映射。用法：`uv run --script scripts/frozen/map_tsens.py live.dtb 输出.json`。

`pdp_window_trace.py`：固定PDP镜像的DVFS窗口、LLM来源6/20有界指令回放；使用合成内存，生成21个用例的路径与请求记录。用法 `uv run --script scripts/frozen/pdp_window_trace.py 固件副本 输出目录`。

`pdp_plm_trace.py`：固定PDP镜像的PLM请求、两路汇总、通知门控和普通LEVEL_GET有界回放；含140项定向/固定种子组合检查，依赖`pdp_window_trace.py`解释器。用法 `uv run --script scripts/frozen/pdp_plm_trace.py 固件副本 输出目录`。

`charge_band_summary.py`：把 `charge_only_observe.sh` 的 samples.csv 按电池温度1°C档与亮/熄屏汇总电池端功率中位数，输出JSON。用法 `uv run --script scripts/frozen/charge_band_summary.py samples.csv [samples.csv ...]`（脚本开头注释里的路径仍是 `scripts/`）。

`module_incident_detect.py`：离线读取旧10秒module-monitor日志，检测目标之外的CPU上限及低净电池电流；返回1表示已观察到症状，0表示本数据未检出，不能用来证明因果或完整验收通过。

---

> 新工具先登记用途与副作用。一次性产物先列清理候选，完成汇报并获确认后处理；保留承担复现用途的历史实验。

## 安全状态机回归

守护状态机、配置层、芯片保护、ctl 与安装/卸载脚本的离线用例都在 `module/v3/daemon` 的 Go 测试里（与 shell 版用例的对应见 docs/daemon-v3.md「测试与对拍」）。

`tools/internal/deploytest`：Go 测试在临时目录经子进程运行真实`deploy_inplace.sh`，覆盖正常部署、拒绝、校验与复制失败、回滚失败、重启失败各路径；改部署脚本后运行 `go -C tools test -count=1 ./internal/deploytest`。不碰真实模块目录（`XTC_DATA`、`XTC_MODDIR` 指向临时目录）。

`test_webui_units.js`：使用 Node 内置模块执行页面 JS 语法、换算与状态标签断言，核对 `index.html` 骨架的无障碍约定、页面配置项清单与本机构建的 `xtcd defaults` 一致，截取真实的保存与桥接函数测竞态、回调与超时；DOM 只用最小替身，不替代真实页面验收。

`lmh_monitor.sh`：Android 只读 LMH 采集，按 type 区分两簇热点/GPU/阈值，LMH 前后采样与分项功耗，不生成负载。

`lmh_step.sh`：Android单步负载采集。绑核生成spin或sha负载，约40Hz记录两簇逐传感器温度、LMH上报、policy上下限与请求、dynTj，独立ftrace实例记录限值与请求事件，simpleperf记录每核cycles与instructions。可选`FIXF`固定policy6频率；`DYNTJ`保持dynTj，或`HWTRIP`直写cpu-hw-trip-0/1（二者互斥，80000–105000）；步结束及异常退出时恢复。安全检查为40Hz：电池45°C、USB接入或CPU传感器达到97°C中止，阈值高于95°C时中止线为目标+2°C、最高106°C。

`trip_kprobe.sh`：Android只读kprobe，挂在dynamic_tj store、`thermal_zone_set_trip_temp`和`qcom_dynamic_hw_set_trip_temp`（含返回值）上，记录谁在何时写入哪个温度；`start reads`另挂`trip_point_temp_show`与dynamic_tj show读路径。用法 `sh trip_kprobe.sh start [reads]`，结束时 `sh trip_kprobe.sh stop 输出文件`，stop会删除探针和实例。

`trip_guard_observe.sh`：cpu-hw-trip保持原型。直写两个CPU trip为目标值，2Hz读回；被他人改写后按退避再写一次，退出时恢复原值。CPU传感器达到`ABORT_TJ`（默认104000，上限106000）或电池47°C时恢复并退出。不写dynamic_tj。用法 `sh trip_guard_observe.sh 输出目录 秒数 目标毫摄氏度 [退避秒]`；依赖`/data/local/tmp/eta/trip_kprobe.sh`。

`lmh_matrix.sh`：按步调度`lmh_step.sh`，每步前等待两簇低于给定温度且电池低于43°C；整组开始前捕获一次恢复目标，任一步中止即停止。步格式 `标签:核列表:负载:秒[:固定频率kHz[:dynTj毫摄氏度[:hwtrip毫摄氏度]]]`。

`real_load_observe.sh`：真实应用负载的只读记录（两簇CPU、GPU、NSP、机身与电池温度、上限与请求、LMH上报、冷却设备state、电池与USB；每5秒记前台应用与各阈值变化），CPU/GPU达105°C或电池达45°C时写警告。不写sysfs。用法 `sh real_load_observe.sh 输出目录 [最长秒数] [周期微秒]`，在输出目录建`STOP`文件提前结束。

`charge_only_observe.sh`：只读充电记录器（设备端），1秒采样电池/USB/CP/台账/屏幕状态，每10秒记全部台账生效行；不写任何节点。用法 `sh charge_only_observe.sh 输出目录 [最长秒数]`，touch 输出目录/STOP 提前结束。

`stale_observe.sh`：只读观察state.txt的ts_epoch与当前时间之差，检验WebUI 30秒过期阈值在真机长轮次下是否误报。

`xtctool dyntj-strip`：离线生成配置层载荷。读固定SHA-256的mi_thermald ELF与`/odm/etc`原厂配置（ELF变了会拒绝运行，须先按safety-audit第10项对新ELF重新审查编解码），删除每个文件中`device=dynamic_ttj`的monitor段，其余字节保留，按原codec重新加密并校验往返。不安装、不重启mi_thermald。正式载荷存于`module/v3/thermal/`，`--strip-gpu`输出存`thermal-nogpu/`，`--strip-charge`输出存`thermal-nochg/`，两项同时启用的输出存`thermal-nogpu-nochg/`；用法 `go -C tools run ./cmd/xtctool dyntj-strip 原厂ELF ODM目录 新输出目录 [--strip-gpu] [--strip-charge]`。`go -C module/v3/daemon run ./cmd/release zip`默认打入这四套并逐文件核对manifest哈希，`--thermal-payload*`可换成其他目录做候选。ROM升级导致`/odm/etc`哈希变化时需重新生成并替换四个目录。

有线充电节流段的删除（`--strip-charge`）只删已核验 schema 的 monitor/device=battery 与 sic/device=thermal_fcc_override 段，其余无线、BCL 等混合段逐字节保留；代码在 `tools/internal/thermalcfg`。

`xtctool load-thermal`：离线分析上述输出，给出稳态温度与主导传感器、LMH首次下降、三个时间窗的请求/LMH上报/PMU时钟/IPC。用法 `go -C tools run ./cmd/xtctool load-thermal 根目录 步骤目录...`，JSON 写到标准输出。离线用例在 `tools/internal/loadthermal`，只读仓里的文件，不碰设备。

`trace_lmh_limits.sh`：Android短时独立trace实例，同时观察SCMI PERF普通/快速通道的LIMITS_SET和LEVEL_SET及LMH事件；20秒后保存并清理。不修改温控配置，不制造负载。

## 模块连续运行观察

`module_observe.sh`：Android持续只读采集，睡眠2秒，按type发现CPU/GPU/内部传感器，双读LMH；详情约每5轮和CPU异常转换时记录，写到新的证据目录。无负载、无sysfs或追踪控制写入。

`perf_requests_observe.sh`：在已创建的证据目录持续采集MSM性能请求、CPU策略、LMH前后读数，睡眠1秒。只读节点，按小时分输出文件。

`charge_ring_observe.sh`：在已创建的证据目录读取默认已启用的MCA充电缓冲和charge_info，睡眠2秒；不修改日志开关/等级。缓冲抽样不是完整事件流。

上述采集持续到停止、进程退出或重启，不自动删除证据。应留意存储占用。

`measure.sh`：Android只读，按PID读真实守护一段时间内的CPU（自身加已回收子进程，CLK_TCK=100）与state.txt的`ts_epoch`更新间隔，每秒用内建read读一次`/data/adb/xiaomi_charge_thermal/state.txt`，不启动外部命令。用法 `sh measure.sh <PID> [秒数，默认120]`，输出单核百分比与状态更新最大间隔。用于docs/daemon-v3.md真机验收第2项。

`trace_replay.sh`：Android临时tracefs实例（`/sys/kernel/tracing/instances/eta_fork2`）记录一个进程树的sched_process_fork/exec/exit，结束即关事件、删除实例。被追踪的命令固定为`/data/local/tmp/eta/overhead2-20261020/full-<baseline|candidate>.sh <轮数> 0`，`trace-<v>.txt`与`trace-<v>.meta`写在同一目录；这些回放副本属于v2 shell守护的隔离回放，现在没有对应输入，docs/daemon-v3.md真机验收第2项按它的建实例、开关事件与清理步骤对真实守护计数。会开trace，不写温控节点。

`xtctool quickcharge-gate`：对固定SHA-256本机quickchg KO的温度门控核心做有界AArch64指令执行，读取捕获的NUL分隔温度表，使用合成驱动内存/显式读温度、日志、FG调用替身；各表10项断言。用法 `go -C tools run ./cmd/xtctool quickcharge-gate KO副本 温度表副本 输出.json`，需要已安装的aarch64-linux-gnu-objdump。不读写实时节点，不代替高温硬件验收。

`perflock_records_observe.sh`：Android持续只读增量采集系统已有`/proc/perflock_records`，睡眠20秒，不开启记录/trace、不改属性，原文时间为UTC。输出到已存在的新证据目录；每小时新文件，环覆盖/重置时标记可能缺口。停止或重启结束，不自动删除历史。

## 策略工程原型（离线）

以下 `xtctool` 子命令都在 `tools/`（Go 模块，不随模块发布），从仓库 checkout 里用 `go -C tools run ./cmd/xtctool <子命令> ...` 运行，相对路径按敲命令时所在目录解析。

`xtctool codec`：读取固定SHA-256原厂mi_thermald ELF作为数据，重建white-box解包，AES-CBC用Go标准库；同时严格核对legacy和明文源，映射控制文件按原字节保留。输出到新目录，派生材料不打印/写文件；不执行vendor ELF，不改属性。

`xtctool gpu-profile`：只移除已核验schema的专用GPU monitor段，所有混合保护段和其它明文原始字节保留；可用本机codec生成分离的加密配置候选。不安装/挂载/重载，没有开关/退出恢复胶水。

`xtctool perf-audit`：审计捕获XML的标量与变长payload，映射节点并按显式logical/physical cluster绑定与捕获频表预测。只写JSON报告，opaque payload不猜语义。

`xtctool perf-ui-cap`：在分离目录生成4个精确Canoe 0x11a0 UI提示的MAX删除候选，保留MIN/GPU/调度等资源与其它XML语义；不替换配置或重启服务。

`xtctool quickcharge-baa`：检查本机quickchg KO身份，执行真实BAA更新器核心后接温度门控；合成内存，显式分配/复制/释放/日志替身，不打开/dev接口。各表12项，结果不构成高温实机验收。更新器的`allocationFailAt`可注入分配失败，命令行不注入。

离线正反例在 `tools/internal/thermalcfg`、`perfaudit`、`quickcharge` 三个包的 Go 测试里（66 项，子测试名沿用原用例名）：codec已知明文oracle/异常、GPU与有线充电段作用域、模块四套载荷之间正好差这两项删除、Perf资源串解析（含按留档perf-audit.json重建的1238条真实资源）与资源映射、合成Perf XML快照的审计与UI候选金样（XML逐字节、JSON按值）、BAA回放与留档的两份输出按值一致（需要已安装的aarch64-linux-gnu-objdump，缺少时这一项跳过）。用法 `go -C tools test -count=1 ./internal/thermalcfg ./internal/perfaudit ./internal/quickcharge`；不操作设备控制节点。
