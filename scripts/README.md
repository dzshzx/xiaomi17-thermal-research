# scripts/ 索引

按用途分组。**先查这里再写新脚本**——避免同一用途出现多份实现。

## 检查与测试

`verify.sh` 一次跑完的各项可单独运行（研究原型回归的命令见 `docs/strategy-engineering.md`）：

```sh
bash scripts/guard.sh            # 仓库守卫，各节全跑，--quiet 只出结论
sh scripts/lint.sh               # 检查器、函数复杂度与代码文件行数上限
node scripts/test_webui_units.js # WebUI 语法与 pure 段换算
uv run --script scripts/test_deploy_inplace.py # 隔离部署与回滚
uv run --script scripts/test_webui_vd.py # 后台虚拟屏工具的解析函数
uv run --script scripts/test_load_thermal_analyze.py # LMH 负载分析脚本的 meta 解析与时间窗统计
(cd module/v3/daemon && go vet ./... && go test -count=1 ./...)   # Go 守护单元测试（本机架构；含安装与卸载脚本约定用例）与打包清单回归
```

2026-10-12守护开销的一次性隔离工具登记于[data/daemon-overhead/20261012](../data/daemon-overhead/20261012/README.md)：提取读取函数、复制传感器/配置夹具、原生Shell回放与差分；只写实验目录，真实节点模式只读，不启动run.sh或操作正在运行的守护进程。第二轮含完整主循环副本回放，仍不执行真实硬件写入。这些工具依赖的 shell 版 v2 源码已删除，只能在删除前的 Git 提交上复现。

| 脚本 | 用途 |
|---|---|
| `verify.sh` | **交付前离线检查**：guard.sh、lint.sh、WebUI、原地部署与打包清单测试、后台虚拟屏工具的解析函数、Go 守护的 gofmt/go vet/go test、温控策略工程研究原型与 LMH 负载分析脚本回归，任一失败即停；每次全跑；release.sh 与 CI 都调用它，`--quiet` 只出结论 |
| `check.sh` | **合入门禁入口**：`wt land` 跑它，即 verify.sh |
| `guard.sh` | **仓库守卫**：拦写死节点路径 / shell 语法 / WebUI 写死版本号。CI 也跑 |
| `lint.sh` | **检查器与上限**：Python 过 ruff check、shebang 与可执行位一致、函数认知复杂度上限 15（complexipy，不接受 `# noqa: complexipy`、基线快照与配置文件里的放宽）；Shell 脚本过 shellcheck（设备端脚本按 POSIX sh 查）；Go 守护过 staticcheck 与函数认知复杂度上限 30（测试也算，不接受 `gocognit:ignore`）；页面脚本与 Node 测试脚本过 eslint（行内 `eslint-disable` 不生效；页面脚本另按加载顺序拼成一份查未定义与未使用的名字）与 Biome 的函数认知复杂度上限 15（上限写在 `scripts/eslint/biome.json`，不接受 `biome-ignore`，仓里不许有别的 Biome 配置）；代码文件不超过 2000 行。`data/`、`references/`、`experiments/` 不查。工具经 uvx、`go run 包@版本` 与 `npm ci`（装进已忽略的 `scripts/eslint/node_modules/`）取，版本固定在脚本常量与 `scripts/eslint/package-lock.json` 里 |
| `webui_mock_test.py` | WebUI 离线模拟页：注入模拟 KernelSU 桥接与真实命令输出，生成可操作页面与强制深色版；`?sc=` 切换充电/保护触发/配置层关闭等场景，写命令与提示记录在不显示的 `#mockcmds`、`#mocktoast`（role=log）。用法 `uv run --script scripts/webui_mock_test.py 采集目录 输出目录` |
| `webui_agent.py` | WebUI 自动化：经 DevTools 协议读页面的无障碍树，按「角色 + 名字」点击、设值、读文字、截图，`audit` 核对无障碍约定，`script` 从标准输入批量执行。连无头 Chromium（`--endpoint tcp:主机:端口`）或真机模块页面（`--endpoint webview`，需 root 与管理器的 WebView 调试）。副作用：`click`、`set`、`key`、`eval` 真的操作页面，连真机时开关与保存会真的写配置；本身不启动浏览器、不碰模块文件。约定与示例见 docs/module-v2-webui.md「无障碍与自动化」 |
| `webui_vd.py` | 后台虚拟屏（附属小工具）：在手机上建一块看不见、不抢主屏焦点、带状态栏的虚拟屏，把管理器里已打开过的模块页面另开一份到上面，之后用 `webui_agent.py --endpoint webview` 操作，用户不用把页面留在前台。命令 `build`、`start`、`status`、`shot`、`tap`、`key`、`stop`，说明见脚本开头与 docs/module-v2-webui.md「后台虚拟屏」。在手机的 Debian 里运行（经 `sudo nsenter` 到 Android 一侧）。副作用：`/data/local/tmp/eta/vd` 下放 dex、命令管道与日志；启动一个 system 身份的常驻进程（`stop` 或到时自动退出，默认 30 分钟）；在管理器进程里多开一个页面实例（`stop` 时关掉）；带状态栏时系统在这块屏上放一份桌面与壁纸（随虚拟屏消失）；`build` 第一次会从 Google Maven 下载 D8（固定版本与哈希，缓存在 `~/.cache/xtc-webui-vd`）。不改模块与配置 |
| `vdisplay/VdHold.java` | `webui_vd.py` 推到手机上的程序源码（`app_process` 启动，全部用反射，编译不需要 android.jar）；构建产物在已忽略的 `vdisplay/build/` |
| `test_webui_vd.py` | `webui_vd.py` 里解析系统输出的纯函数用例（虚拟屏编号、页面 Intent、环境变量、屏幕尺寸）；不碰设备 |
| `gen_webui_icons.js` | 从本地的 COUI-Kit 克隆生成 `module/v3/webroot/icons.js`（清单在脚本里，填充与描边改为 `currentColor`，遇到渐变或残留色值即失败）。用法 `node scripts/gen_webui_icons.js <COUI-Kit 目录>`；只写这一个文件。图标的权利归属见 docs/module-v2-webui.md「页面文件与视觉规范」 |
| `deploy_inplace.sh` | 设备端原地部署模块 ZIP：模块目录是 v2 安装（有 run.sh）时拒绝；校验哈希、备份并核对、逐文件覆盖并 cmp、全部一致才重启守护；任一复制或 cmp 失败不重启，按备份逐文件回滚并核对（退出码 1），回滚未确认时退出码 2 并保留备份。改安装目录，仅在用户要求时使用。用法 `sh deploy_inplace.sh ZIP SHA256` |
| `verify_by_scene.py`、`verify_sic.py`、`analyze_synth.py`、`compare_models.py` | 热控表与实际输出的离线比对 |

## 发布

| 脚本 | 用途 |
|---|---|
| `release.sh` | 发布流程入口；该提交须已在GitHub托管机上跑通过ci.yml、标签须不存在，失败按阶段核对。`--dry-run`仍fetch/构建，见docs/release-flow.md |
| `check_hosted_ci.sh` | 当前提交（或给定提交）有没有在GitHub托管机上跑通过ci.yml；没有则退出1并给出补跑命令。release.sh打标签前调用 |
| `build_daemon.sh` | 构建 v3 守护二进制 `module/v3/xtcd`（arm64 静态、可重现；断言 Go 等于 `module/v3/daemon/go.mod` 的 `go` 行，读回 `go version -m`）；`--host <路径>` 出本机架构版供离线测试。产物已忽略不入库 |
| `go -C module/v3/daemon run ./cmd/release zip` | 打包 module/v3 为模块 zip（先构建 xtcd，打包前核对它是 arm64 静态 ELF 并打印 SHA-256，逐文件核对载荷哈希）；读 `module.prop` 定版本命名，`--suffix <标记>` 出候选包，`--no-build` 不重新构建，`--thermal-payload*` 换载荷目录（相对路径按仓根解析）。写 `module/release/`。源码在 `module/v3/daemon/cmd/release`，只在开发机与 CI 上运行，不进模块包 |
| `go -C module/v3/daemon run ./cmd/release notes <tag>` | 从 CHANGELOG 抽取版本章节生成发布说明，写到标准输出 |
| `module/v3/daemon/cmd/release` 的 `go test` | 打包清单回归：在临时目录用替身 xtcd 打包，断言 ZIP 条目正好是 `git ls-files module/v3` 推出的运行文件（去掉 daemon/ 与 CLAUDE.md，载荷 manifest.json 换成 manifest.txt，另加 xtcd）、权限与条目头正确、缺文件时拒绝打包；不构建 xtcd，不写 module/release/。随守护的 `go test` 运行，要带 `-count=1`：它读模块目录之外的文件，测试缓存不跟踪 |

## 采集（设备端）

| 脚本 | 用途 |
|---|---|
| `capture_scenes.sh`、`scan_scenes*.sh` | 遍历 `sconfig` 索引抓取场景策略 |
| `fq_watch.sh` | freq_qos 事件监视 |
| `hotwatch.sh`、`hold_study.sh` | 温度/限流保持行为观察 |
| `chargelog.sh`、`load_cpu.sh` | 充电过程记录、CPU 负载施加 |
| `gpu_load.sh` | GPU 负载施加与采样（原生 screencap\/screenrecord），含上限对照与 `gpu_clock_stats` 档位证据 |

## 标定

| 脚本 | 用途 |
|---|---|
| `cdef_map.sh` | 冷却设备 state ↔ 实际频率 的权威标定 |
| `calib_forceval.sh` | votable `force_val` 语义标定（**需低 SOC 才有区分度**） |

## 反汇编与分析

`elf_analysis.py`、`dump_symbols.py`、`extract_debugdata.py`、`mca_events.py`、
`mca_blocks.py`、`scan_dex.py`、`dex_*.py`、`db_*.py`、`read_*.py`、`find_*.py`、
`fn_of.py`、`seq.py`、`cipher_probe.py`、`parse_thermalxml.py`、`scenario_*.py`、
`*.awk`

## 实验（历史）

`expA_guardian*.sh`、`expD_orchestrator.sh`、`expE_orchestrator.sh` —— A/D/E 三组受控实验的
编排脚本。结果见 `experiments/`。

## 开机（设备端）

`boot/` —— 开机采集脚本，以及装机模块的配置与运行日志快照。

---

> 新工具先登记用途与副作用。一次性产物先列清理候选，完成汇报并获确认后处理；保留承担复现用途的历史实验。

## 安全状态机回归

守护状态机、配置层、芯片保护、ctl 与安装/卸载脚本的离线用例都在 `module/v3/daemon` 的 Go 测试里（与 shell 版用例的对应见 docs/daemon-v3.md「测试与对拍」）。

`test_deploy_inplace.py`：在临时目录运行真实`deploy_inplace.sh`（`XTC_DEPLOY_MOD`/`XTC_DEPLOY_WORK`指向临时目录，unzip 用 Python 替身，cp 包装只注入故障），覆盖正常部署、v2 安装拒绝、哈希不符、复制后不一致、复制失败、权限设置失败、回滚也失败、重启失败（退出码 3）；改部署脚本后运行。不碰真实模块目录。

`test_webui_units.js`：使用 Node 内置模块执行页面 JS 语法、换算与状态标签断言，核对 `index.html` 骨架的无障碍约定（可点击的都是有名字且不重名的按钮、开关与导航的属性、引用的 id 存在、图标清单一致），核对页面配置项清单与本机构建的 `xtcd defaults` 一致，并截取真实的草稿/保存函数配合可控桥接 Promise 测保存竞态，截取真实的桥接 `run()` 用假的 `ksu.exec` 与计时器测回调、Promise、JSON、超时与失败各条路径，截取降频点读数的渲染函数测文字与高亮；异步用例没有落定也算失败；DOM 只用最小替身，不替代真实页面验收。

`lmh_monitor.sh`：Android 只读 LMH 采集，按 type 区分两簇热点/GPU/阈值，LMH 前后采样与分项功耗。用法 `sh lmh_monitor.sh 输出目录 样本数 间隔秒`，不生成负载。

`pdp_evidence.py`：对固定SHA-256的PDP固件副本生成有界Thumb反汇编，并检查通知头/回调指针；不读取或写入运行时MMIO。参数：固件副本、输出目录。

`map_tsens.py`：只读解析保存的live DTB，输出TSENS控制器、thermal-sensors引用与传感器编号映射。用法：`uv run --script scripts/map_tsens.py live.dtb 输出.json`。

`lmh_step.sh`：Android单步负载采集。绑核生成spin或sha负载，约40Hz记录两簇逐传感器温度、LMH上报、policy上下限与请求、dynTj，独立ftrace实例记录限值与请求事件，simpleperf每100ms记录每核cycles与instructions。可选`FIXF`固定policy6频率；`DYNTJ`保持dynTj，或`HWTRIP`直写cpu-hw-trip-0/1（二者互斥，80000–105000）；步结束及异常退出时恢复。安全检查为40Hz：电池45°C、USB接入或CPU传感器达到97°C中止，阈值高于95°C时中止线为目标+2°C、最高106°C。用法 `sh lmh_step.sh 输出目录 标签 核列表 spin|sha|idle 负载秒 [前置秒] [后置秒]`。

`trip_kprobe.sh`：Android只读kprobe，挂在dynamic_tj store、`thermal_zone_set_trip_temp`和`qcom_dynamic_hw_set_trip_temp`（含返回值）上，记录谁在何时写入哪个温度；`start reads`另挂`trip_point_temp_show`与dynamic_tj show读路径。用法 `sh trip_kprobe.sh start [reads]`，结束时 `sh trip_kprobe.sh stop 输出文件`，stop会删除探针和实例。

`trip_guard_observe.sh`：cpu-hw-trip保持原型。直写两个CPU trip为目标值，2Hz读回；被他人改写后按退避（默认6秒，10秒内再被改则加倍，最长64秒）再写一次，记录场景上下文，退出时恢复原值。CPU传感器达到`ABORT_TJ`（默认104000，上限106000）或电池47°C时恢复并退出。不写dynamic_tj。用法 `sh trip_guard_observe.sh 输出目录 秒数 目标毫摄氏度 [退避秒]`；依赖`/data/local/tmp/eta/trip_kprobe.sh`。

`lmh_matrix.sh`：按步调度`lmh_step.sh`，每步前等待两簇低于给定温度且电池低于43°C；整组开始前捕获一次恢复目标，任一步中止即停止。步格式 `标签:核列表:负载:秒[:固定频率kHz[:dynTj毫摄氏度[:hwtrip毫摄氏度]]]`。

`real_load_observe.sh`：真实应用负载的只读记录。按默认0.5秒采样两簇CPU、GPU、NSP最高温与机身/电池温度、CPU上限与请求、LMH上报、GPU频率与占用、各冷却设备state、电池电流电压电量与USB；simpleperf每秒记录每核cycles；每5秒记录前台应用及dynTj、cpu-hw-trip、GPU/NSP trip、mi_thermald、CPU上限的变化，CPU/GPU达105°C或电池达45°C时写警告。不写sysfs。用法 `sh real_load_observe.sh 输出目录 [最长秒数] [周期微秒]`，在输出目录建`STOP`文件提前结束。

`charge_only_observe.sh`：只读充电记录器（设备端），1秒采样电池/USB/CP/台账/屏幕状态，每10秒记全部台账生效行，可选环形日志；不写任何节点。用法 `sh charge_only_observe.sh 输出目录 [最长秒数]`，touch 输出目录/STOP 提前结束。

`stale_observe.sh`：只读观察state.txt的ts_epoch与当前时间之差，每秒一次，检验WebUI 30秒过期阈值在真机长轮次下是否误报；超过15秒的样本附layer与layer_reload写入gaps.txt，每60秒更新progress.txt，结束写summary.txt。用法 `sh stale_observe.sh 输出目录 [秒数]`（默认3600）。

`charge_band_summary.py`：把上述 samples.csv 按电池温度1°C档与亮/熄屏汇总电池端功率中位数，输出JSON。用法 `uv run --script scripts/charge_band_summary.py samples.csv ...`。

`dyntj_strip_candidate.py`：离线生成配置层载荷。读固定SHA-256的mi_thermald ELF与`/odm/etc`原厂配置（ELF变了会拒绝运行，须先按safety-audit第10项对新ELF重新审查编解码），删除每个文件中`device=dynamic_ttj`的monitor段（各场景段名不同），其余字节保留，按原codec重新加密并校验往返；输出新目录与manifest.json。不安装、不重启mi_thermald。用法 `uv run --script scripts/dyntj_strip_candidate.py ELF ODM_ETC 新输出目录`；正式载荷存于`module/v3/thermal/`，`--strip-gpu`输出存`thermal-nogpu/`，`--strip-charge`输出存`thermal-nochg/`，两项同时启用的输出存`thermal-nogpu-nochg/`。`build_module_zip.py`默认打入四套载荷并逐文件核对manifest哈希；`--thermal-payload*`可指定其他目录做候选。ROM升级导致`/odm/etc`哈希变化时需重新生成并替换四个目录。

`load_thermal_analyze.py`：离线分析上述输出，给出稳态温度与主导传感器、LMH首次下降、三个时间窗的请求/LMH上报/PMU时钟/IPC。用法 `uv run --script scripts/load_thermal_analyze.py 根目录 步骤...`。

`test_load_thermal_analyze.py`：上一项的离线用例，meta.txt 解析用合成样本与 data/load-thermal 下留档的真实步骤，时间窗统计用合成的 trace 事件、计数器与采样行；只读仓里的文件，不碰设备。

`trace_lmh_limits.sh`：Android短时独立trace实例，同时观察SCMI PERF普通/快速通道的LIMITS_SET和LEVEL_SET及LMH事件；20秒后保存并清理。不修改温控配置，不制造负载。

`pdp_window_trace.py`：固定PDP镜像的DVFS窗口、LLM来源6/20有界指令回放；使用合成内存，生成21个用例的路径与请求记录。用法 `uv run --script scripts/pdp_window_trace.py 固件副本 输出目录`。

`pdp_plm_trace.py`：固定PDP镜像的PLM请求、两路汇总、通知门控和普通LEVEL_GET有界回放；含140项定向/固定种子组合检查，依赖`pdp_window_trace.py`解释器。用法 `uv run --script scripts/pdp_plm_trace.py 固件副本 输出目录`。

## 模块连续运行观察

`module_observe.sh`：Android持续只读采集，睡眠2秒，按type发现CPU/GPU/内部传感器，双读LMH；详情约每5轮和CPU异常转换时记录，写到新的证据目录。无负载、无sysfs或追踪控制写入。

`perf_requests_observe.sh`：在已创建的证据目录持续采集MSM性能请求、CPU策略、LMH前后读数，睡眠1秒。只读节点，按小时分输出文件。

`charge_ring_observe.sh`：在已创建的证据目录读取默认已启用的MCA充电缓冲和charge_info，睡眠2秒；不修改日志开关/等级。缓冲抽样不是完整事件流。

上述采集持续到停止、进程退出或重启，不自动删除证据。应留意存储占用。

`module_incident_detect.py`：离线读取旧10秒module-monitor日志，检测目标之外的CPU上限及低净电池电流；返回1表示已观察到症状，0表示本数据未检出，不能用来证明因果或完整验收通过。

`replay_quickcharge_gate.py`：对固定SHA-256本机quickchg KO的温度门控核心做有界AArch64指令执行，读取捕获的NUL分隔温度表，使用合成驱动内存/显式读温度、日志、FG调用替身；各表10项断言。用法 `uv run --script scripts/replay_quickcharge_gate.py KO副本 温度表副本 输出.json`，需要已安装的aarch64-linux-gnu-objdump。不读写实时节点，不代替高温硬件验收。

`perflock_records_observe.sh`：Android持续只读增量采集系统已有`/proc/perflock_records`，睡眠20秒，不开启记录/trace、不改属性，原文时间为UTC。输出到已存在的新证据目录；每小时新文件，环覆盖/重置时标记可能缺口。停止或重启结束，不自动删除历史。

## 策略工程原型（离线）

`xiaomi_thermal_codec.py`：读取固定SHA-256原厂mi_thermald ELF作为数据，重建white-box解包并使用已安装OpenSSL；同时严格核对legacy和明文源，映射控制文件按原字节保留。输出到新目录，派生材料不打印/写文件；不执行vendor ELF，不改属性。

`gpu_profile_candidate.py`：只移除已核验schema的专用GPU monitor段，所有混合保护段和其它明文原始字节保留；可用本机codec生成分离的加密配置候选。不安装/挂载/重载，没有开关/退出恢复胶水。

`perf_config_audit.py`：审计捕获XML的标量与变长payload，映射节点并按显式logical/physical cluster绑定与捕获频表预测。只写JSON报告，opaque payload不猜语义。

`perf_ui_cap_candidate.py`：在分离目录生成4个精确Canoe 0x11a0 UI提示的MAX删除候选，保留MIN/GPU/调度等资源与其它XML语义；不替换配置或重启服务。

`replay_quickcharge_baa.py`：检查本机quickchg KO身份，执行真实BAA更新器核心后接温度门控；合成内存，显式分配/复制/释放/日志替身，不打开/dev接口。各表12项，结果不构成高温实机验收。构造参数`allocation_fail_at`可注入分配失败，命令行默认不注入。

`test_strategy_engineering.py`：66项离线正反例，涵盖codec已知明文oracle/异常、GPU与有线充电段作用域、模块四套载荷之间正好差这两项删除、Perf资源串解析（含按留档perf-audit.json重建的1238条真实资源）与资源映射、BAA回放与留档的两份输出逐字节一致（需要已安装的aarch64-linux-gnu-objdump，缺少时这一项跳过）。用法 `PYTHONDONTWRITEBYTECODE=1 uv run --script scripts/test_strategy_engineering.py`；不操作设备控制节点。
