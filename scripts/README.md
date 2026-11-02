# scripts/ 索引

按用途分组。**先查这里再写新脚本**——避免同一用途出现多份实现。

## 检查与测试

`verify.sh` 一次跑完的各项可单独运行（研究原型回归六项的命令见 `docs/charge-permission-lease.md`、`docs/charge-shadow-lifetime.md`、`docs/charge-integration-matrix.md`、`docs/strategy-engineering.md`）：

```sh
bash scripts/check.sh            # 仓库守卫，默认按改动选节，--all 全跑，--quiet 只出结论
uv run --locked --script scripts/test_safety.py   # 守护状态机：充电/GPU/保险丝/清理分支
uv run --locked --script scripts/test_tj_layer.py # 配置层与芯片降频温度
uv run --locked --script scripts/test_daemon_overhead.py # 常态批量校验与读取兼容性
node scripts/test_webui_units.js # WebUI 语法与 pure 段换算
uv run --locked --script scripts/test_deploy_inplace.py # 隔离部署与回滚
(cd module/v3/daemon && go vet ./... && go test ./...)   # v3 Go 守护单元测试（本机架构）
uv run --locked --script scripts/test_daemon_parity.py  # v2 shell 与 v3 Go 守护逐轮对拍（自动构建本机版 xtcd）
```

`test_daemon_overhead.py`：30项临时文件回归，覆盖正常配置层批量校验的哈希调用数、ROM/载荷篡改、外来文件、所有权落盘失败、历史条目、待重启、工具空/部分确认；以及每轮变量版读取（含read_value、rval与cat的输出/返回值逐文件一致）、投票解析、频率查档、开机秒数与原写法的逐例对照，配置重载判断与每轮stat比较的随机序列对照，主循环命令替换白名单和状态文件键名顺序。设置`XTC_EXPORT_DIR`与`XTC_EXPORT_AS`时另把对照用例导出为手机可直接运行的脚本。不读取或写入真实sysfs，不启动守护。用法：`uv run --locked --script scripts/test_daemon_overhead.py`；低开销候选验收时与现有检查一并运行。

2026-10-12守护开销的一次性隔离工具登记于[data/daemon-overhead/20261012](../data/daemon-overhead/20261012/README.md)：提取读取函数、复制传感器/配置夹具、原生Shell回放与差分；只写实验目录，真实节点模式只读，不启动run.sh或操作现役守护。第二轮含完整主循环副本回放，仍不执行真实硬件写入。

| 脚本 | 用途 |
|---|---|
| `verify.sh` | **交付前离线检查**：check.sh、五项模块离线测试、v3 Go 守护的 gofmt/go vet/go test 与六项研究原型回归，任一失败即停；默认按改动选，`--all` 全跑，各步触发路径在脚本内声明、开头打印选中与跳过的步骤（改动集见 `changeset.sh`）；release.sh（`--all`）、CI（自动全跑）与合入前门禁（`.merge-gate.toml`）都调用它，`--quiet` 只出结论 |
| `test_daemon_parity.py`（场景表 `parity_scenarios.py`） | **v2 与 v3 守护逐轮对拍**：把 module/v2 的 run.sh 完整副本与本机构建的 xtcd 放在两棵相同的假目录树上，按步进协议逐轮前进并比较状态文件、日志与全部节点写入；只用临时目录。`--scenario 名` 选场景，`--keep` 保留目录，`--shell-only` 只跑 shell 侧 |
| `check.sh` | **仓库守卫**：拦写死节点路径 / shell 语法 / state.txt 单键 / 断链 / 版本漂移 / 产物入库 / CI 同步。CI 也跑 |
| `changeset.sh` | verify.sh 与 check.sh 共用的改动集选步：自 origin/HEAD 分叉点起含未提交的改动路径，`--all`、CI、改动集为空或含门禁脚本时全跑；`GATE_BASE=<ref>` 换基准 |
| `test_module.sh` | **设备实验**：隔离配置目录，仍会停止真机守护并写sysfs；执行前重新审查并取得授权 |
| `webui_mock_test.py` | WebUI 离线模拟页：注入模拟 KernelSU 桥接与真实命令输出，生成可操作页面与强制深色版；`?sc=` 切换充电/保护触发/配置层关闭等场景，写命令与提示记录在页面底部。用法 `uv run --locked --script scripts/webui_mock_test.py 采集目录 输出目录` |
| `deploy_inplace.sh` | 设备端原地部署模块 ZIP：校验哈希、备份并核对、逐文件覆盖并 cmp、全部一致才重启守护；任一复制或 cmp 失败不重启，按备份逐文件回滚并核对（退出码 1），回滚未确认时退出码 2 并保留备份。改安装目录，仅在用户要求时使用。用法 `sh deploy_inplace.sh ZIP SHA256` |
| `verify_by_scene.py`、`verify_sic.py`、`analyze_synth.py`、`compare_models.py` | 热控表与实际输出的离线比对 |

## 发布

| 脚本 | 用途 |
|---|---|
| `release.sh` | 发布流程入口；标签须不存在，失败按阶段核对。`--dry-run`仍fetch/构建，见docs/release-flow.md |
| `build_daemon.sh` | 构建 v3 守护二进制 `module/v3/xtcd`（arm64 静态、可重现；断言 Go 等于 `.go-version`，读回 `go version -m`）；`--host <路径>` 出本机架构版供离线测试。产物已忽略不入库 |
| `build_module_zip.py` | 打包模块 zip，默认 module/v3（先构建 xtcd，打包前核对它是 arm64 静态 ELF 并打印 SHA-256），`--module-dir module/v2` 打包冻结的 shell 回退版；读 `module.prop` 定版本命名 |
| `release_notes.py` | 从 CHANGELOG 抽取版本章节生成发布说明 |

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

`test_safety.py`：提取真实守护分支（含配置加载、安装器、CPU 上限写入），在临时文件中运行状态与故障用例（含真实 ctl.sh 写入）并验证 GPU 标定表入包；未声明的 stderr 判失败。不写 sysfs，不停止守护。`EXPORT_SHELL` 可导出 Android Shell 用例。夹具（从真实源码截取的片段）与用例表在同目录 `safety_cases/`，用例按原顺序分两段（彼此共用临时目录，顺序有意义）。

`test_deploy_inplace.py`：在临时目录运行真实`deploy_inplace.sh`（`XTC_DEPLOY_MOD`/`XTC_DEPLOY_WORK`指向临时目录，unzip 用 Python 替身，cp 包装只注入故障），覆盖正常部署、哈希不符、复制后不一致、复制失败、权限设置失败、回滚也失败、重启失败（退出码 3）；改部署脚本后运行。不碰真实模块目录。

`test_webui_units.js`：使用 Node 内置模块执行页面 JS 语法、换算与状态标签断言，核对页面键清单与本机构建的 `xtcd defaults` 一致，并截取真实的草稿/保存函数配合可控桥接 Promise 测保存竞态；DOM 只用最小替身，不替代真实页面验收。

`lmh_monitor.sh`：Android 只读 LMH 采集，按 type 区分两簇热点/GPU/阈值，LMH 前后采样与分项功耗。用法 `sh lmh_monitor.sh 输出目录 样本数 间隔秒`，不生成负载。

`pdp_evidence.py`：对固定SHA-256的PDP固件副本生成有界Thumb反汇编，并检查通知头/回调指针；不读取或写入运行时MMIO。参数：固件副本、输出目录。

`map_tsens.py`：只读解析保存的live DTB，输出TSENS控制器、thermal-sensors引用与传感器编号映射。用法：`uv run --locked --script scripts/map_tsens.py live.dtb 输出.json`。

`lmh_step.sh`：Android单步负载采集。绑核生成spin或sha负载，约40Hz记录两簇逐传感器温度、LMH上报、policy上下限与请求、dynTj，独立ftrace实例记录限值与请求事件，simpleperf每100ms记录每核cycles与instructions。可选`FIXF`固定policy6频率；`DYNTJ`保持dynTj，或`HWTRIP`直写cpu-hw-trip-0/1（二者互斥，80000–105000）；步结束及异常退出时恢复。安全检查为40Hz：电池45°C、USB接入或CPU传感器达到97°C中止，阈值高于95°C时中止线为目标+2°C、最高106°C。用法 `sh lmh_step.sh 输出目录 标签 核列表 spin|sha|idle 负载秒 [前置秒] [后置秒]`。

`trip_kprobe.sh`：Android只读kprobe，挂在dynamic_tj store、`thermal_zone_set_trip_temp`和`qcom_dynamic_hw_set_trip_temp`（含返回值）上，记录谁在何时写入哪个温度；`start reads`另挂`trip_point_temp_show`与dynamic_tj show读路径。用法 `sh trip_kprobe.sh start [reads]`，结束时 `sh trip_kprobe.sh stop 输出文件`，stop会删除探针和实例。

`trip_guard_observe.sh`：cpu-hw-trip保持原型。直写两个CPU trip为目标值，2Hz读回；被他人改写后按退避（默认6秒，10秒内再被改则加倍，最长64秒）再写一次，记录场景上下文，退出时恢复原值。CPU传感器达到`ABORT_TJ`（默认104000，上限106000）或电池47°C时恢复并退出。不写dynamic_tj。用法 `sh trip_guard_observe.sh 输出目录 秒数 目标毫摄氏度 [退避秒]`；依赖`/data/local/tmp/eta/trip_kprobe.sh`。

`lmh_matrix.sh`：按步调度`lmh_step.sh`，每步前等待两簇低于给定温度且电池低于43°C；整组开始前捕获一次恢复目标，任一步中止即停止。步格式 `标签:核列表:负载:秒[:固定频率kHz[:dynTj毫摄氏度[:hwtrip毫摄氏度]]]`。

`real_load_observe.sh`：真实应用负载的只读记录。按默认0.5秒采样两簇CPU、GPU、NSP最高温与机身/电池温度、CPU上限与请求、LMH上报、GPU频率与占用、各冷却设备state、电池电流电压电量与USB；simpleperf每秒记录每核cycles；每5秒记录前台应用及dynTj、cpu-hw-trip、GPU/NSP trip、mi_thermald、CPU上限的变化，CPU/GPU达105°C或电池达45°C时写警告。不写sysfs。用法 `sh real_load_observe.sh 输出目录 [最长秒数] [周期微秒]`，在输出目录建`STOP`文件提前结束。

`charge_only_observe.sh`：只读充电记录器（设备端），1秒采样电池/USB/CP/台账/屏幕状态，每10秒记全部台账生效行，可选环形日志；不写任何节点。用法 `sh charge_only_observe.sh 输出目录 [最长秒数]`，touch 输出目录/STOP 提前结束。

`stale_observe.sh`：只读观察state.txt的ts_epoch与当前时间之差，每秒一次，检验WebUI 30秒过期阈值在真机长轮次下是否误报；超过15秒的样本附layer与layer_reload写入gaps.txt，每60秒更新progress.txt，结束写summary.txt。用法 `sh stale_observe.sh 输出目录 [秒数]`（默认3600）。

`charge_band_summary.py`：把上述 samples.csv 按电池温度1°C档与亮/熄屏汇总电池端功率中位数，输出JSON。用法 `uv run --locked --script scripts/charge_band_summary.py samples.csv ...`。

`dyntj_strip_candidate.py`：离线生成配置层载荷。读固定SHA-256的mi_thermald ELF与`/odm/etc`原厂配置（ELF变了会拒绝运行，须先按safety-audit第10项对新ELF重新审查编解码），删除每个文件中`device=dynamic_ttj`的monitor段（各场景段名不同），其余字节保留，按原codec重新加密并校验往返；输出新目录与manifest.json。不安装、不重启mi_thermald。用法 `uv run --locked --script scripts/dyntj_strip_candidate.py ELF ODM_ETC 新输出目录`；正式载荷存于`module/v2/thermal/`，`--strip-gpu`输出存`thermal-nogpu/`，`--strip-charge`输出存`thermal-nochg/`，两项同时启用的输出存`thermal-nogpu-nochg/`。`build_module_zip.py`默认打入四套载荷并逐文件核对manifest哈希；`--thermal-payload*`可指定其他目录做候选。ROM升级导致`/odm/etc`哈希变化时需重新生成并替换四个目录。

`test_tj_layer.py`：离线测试run.sh配置层与芯片温度阈值逻辑（代码在其载入的run_layer.sh）（应用、幂等、原厂哈希不符、他人文件、Eclipse冲突、撤下只删本模块文件、模块目录消失、Tj保险触发与恢复、电池保险丝、外部改写纠正、配置回落）、芯片温度失读、撤下失败报错与重试、载荷输出哈希变化后的所有权迁移）及uninstall.sh撤下，全部在临时目录中运行。

`load_thermal_analyze.py`：离线分析上述输出，给出稳态温度与主导传感器、LMH首次下降、三个时间窗的请求/LMH上报/PMU时钟/IPC。用法 `uv run --locked --script scripts/load_thermal_analyze.py 根目录 步骤...`。

`trace_lmh_limits.sh`：Android短时独立trace实例，同时观察SCMI PERF普通/快速通道的LIMITS_SET和LEVEL_SET及LMH事件；20秒后保存并清理。不修改温控配置，不制造负载。

`pdp_window_trace.py`：固定PDP镜像的DVFS窗口、LLM来源6/20有界指令回放；使用合成内存，生成21个用例的路径与请求记录。用法 `uv run --locked --script scripts/pdp_window_trace.py 固件副本 输出目录`。

`pdp_plm_trace.py`：固定PDP镜像的PLM请求、两路汇总、通知门控和普通LEVEL_GET有界回放；含140项定向/固定种子组合检查，依赖`pdp_window_trace.py`解释器。用法 `uv run --locked --script scripts/pdp_plm_trace.py 固件副本 输出目录`。

`check_docs.py`：全仓Markdown本地链接、表格分行检查；`--self-test`用临时夹具验证断链和折叠表格会失败。由check.sh第4项调用。

## 模块连续运行观察

`module_observe.sh`：Android持续只读采集，睡眠2秒，按type发现CPU/GPU/内部传感器，双读LMH；详情约每5轮和CPU异常转换时记录，写到新的证据目录。无负载、无sysfs或追踪控制写入。

`perf_requests_observe.sh`：在已创建的证据目录持续采集MSM性能请求、CPU策略、LMH前后读数，睡眠1秒。只读节点，按小时分输出文件。

`charge_ring_observe.sh`：在已创建的证据目录读取默认已启用的MCA充电缓冲和charge_info，睡眠2秒；不修改日志开关/等级。缓冲抽样不是完整事件流。

上述采集持续到停止、进程退出或重启，不自动删除证据。应留意存储占用。

`module_incident_detect.py`：离线读取旧10秒module-monitor日志，检测目标之外的CPU上限及低净电池电流；返回1表示已观察到症状，0表示本数据未检出，不能用来证明因果或完整验收通过。

`replay_quickcharge_gate.py`：对固定SHA-256本机quickchg KO的温度门控核心做有界AArch64指令执行，读取捕获的NUL分隔温度表，使用合成驱动内存/显式读温度、日志、FG调用替身；各表10项断言。用法 `uv run --locked --script scripts/replay_quickcharge_gate.py KO副本 温度表副本 输出.json`，需要已安装的aarch64-linux-gnu-objdump。不读写实时节点，不代替高温硬件验收。

`perflock_records_observe.sh`：Android持续只读增量采集系统已有`/proc/perflock_records`，睡眠20秒，不开启记录/trace、不改属性，原文时间为UTC。输出到已存在的新证据目录；每小时新文件，环覆盖/重置时标记可能缺口。停止或重启结束，不自动删除历史。

## 策略工程原型（离线）

`xiaomi_thermal_codec.py`：读取固定SHA-256原厂mi_thermald ELF作为数据，重建white-box解包并使用已安装OpenSSL；同时严格核对legacy和明文源，映射控制文件按原字节保留。输出到新目录，派生材料不打印/写文件；不执行vendor ELF，不改属性。

`gpu_profile_candidate.py`：只移除已核验schema的专用GPU monitor段，所有混合保护段和其它明文原始字节保留；可用本机codec生成分离的加密配置候选。不安装/挂载/重载，没有开关/退出恢复胶水。

`perf_config_audit.py`：审计捕获XML的标量与变长payload，映射节点并按显式logical/physical cluster绑定与捕获频表预测。只写JSON报告，opaque payload不猜语义。

`perf_ui_cap_candidate.py`：在分离目录生成4个精确Canoe 0x11a0 UI提示的MAX删除候选，保留MIN/GPU/调度等资源与其它XML语义；不替换配置或重启服务。

`replay_quickcharge_baa.py`：检查本机quickchg KO身份，执行真实BAA更新器核心后接温度门控；合成内存，显式分配/复制/释放/日志替身，不打开/dev接口。各表12项，结果不构成高温实机验收。构造参数`allocation_fail_at`可注入分配失败（供replay_charge_permission_lease.py复用），命令行默认不注入。

`test_strategy_engineering.py`：43项离线正反例，涵盖codec已知明文oracle/异常、GPU段作用域和Perf标量/变长/候选资源。用法 `PYTHONDONTWRITEBYTECODE=1 uv run --locked --script scripts/test_strategy_engineering.py`；不操作设备控制节点。

## 充电有限许可（离线规范与真实指令组合）

`charge_permission_lease.py`：未来内核许可的纯Python规范模型；显式时钟/timer事件、传感器/限流确认、代际和停机ACK。不创建真实timer，不访问设备，不提供部署默认值。

`test_charge_permission_lease.py`：46项确定性故障/边界测试，含2000固定种子组合；不代替真实锁竞争或CP退出测试。

`replay_charge_permission_lease.py`：固定KO/表身份，真实BAA/门控指令与假设影子调度组合，两表各27项及700项原厂比较；分配失败和旧缓冲kfree证据。`--require-baa-contract`预期退出1，表示现有BAA独立路径违反合同。输出必须新目录，不打开真实接口。

`test_charge_lease_mutations.py`：临时副本植入五种故障，确保上述测试能失败；输出到新的JSON文件，不修改仓库实现。

## 充电影子表生命周期（离线）

`audit_charge_lifetime.py`：固定quickchg/smart ELF，逐指令核对字节、16固定锚点与5工作项映射，枚举直接调用和保守D偏移提示；不是完整CFG/别名/锁序证明。只读KO副本，输出到新目录。

`replay_charge_retained_alias.py`：实际门控/status核心指令与合成内存，证明切根后仍保留子表别名、同index新表未重绑；不free真实内存。`--require-root-only-contract`预期退出1。只写新JSON。

`charge_shadow_lifetime.py`：协作回收线性化模型，覆盖别名/读者/工作/BAA写者、stop/grace代际与上下文预条件；不实现真实锁/RCU/工作队列或CP读回。

`test_charge_shadow_lifetime.py`：37项，含720次序、静态解析/重定位优先级/错误字节拒绝；不为内核并发验收。

`test_charge_lifetime_mutations.py`：临时模型副本四种故障检查，要求测试级失败，源文件保持不变，输出新JSON。说明见docs/charge-shadow-lifetime.md。
