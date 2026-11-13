# 守护 v3：Go 静态二进制（方案与决定）

## 当前结论速览

2026-10-30 用户裁定（票 dzshzx/xiaomi17-thermal-research#17）：`module/v2` 的 shell 守护改写为纯 Go 静态二进制 `xtcd`，源码在新建的 `module/v3/`，对外文件接口不变，版本定为 v3.0.0 / versionCode 3000。本页记录方案、裁定与实现边界；实现进度与验收证据以票与 [safety-audit.md](safety-audit.md) 为准。

2026-11-06 发布 v3.0.0/3000（标签提交 91475da，CI 42191781147，资产 SHA-256 `67d235c6…`），同日原地部署到手机；发布、部署与当天剩余验收见 [data/releases/v3.0.0](../data/releases/v3.0.0/README.md)，逐项结论见 [safety-audit.md](safety-audit.md)「v3.0.0发布验收」。验收历程：10-30 首个候选 v3-ae37b9b 原地部署并按下方清单验收，用户重启后读回也已记录，据此追加的五处变化见「真机验收后追加的五处变化」一节；第二个候选 v3-dirty-acb689bb（含第 4–8 项，ZIP `50d70634…`，xtcd `acb689bb…`）同日 17:02 部署，第 14、15 项读回见票 #17 评论 issuecomment-6519119475；11-06 在该候选上补验 WebUI、CPU 回差与芯片过热保护（真机未触发，满载被固件稳在约 101°C），开机台账自然缺失 4 次读回符合。无线充电未验。

## 用户决定（2026-10-30）

| 决定 | 内容 | 来源 |
|---|---|---|
| 源码布局 | 新建 `module/v3/` 为交付源（ctl.sh、webroot、四套载荷、module.prop，Go 源在 `module/v3/daemon/`，不含 run*.sh）；`module/v2/` 冻结为 shell 回退版，一行不动，v3 真机验收完成后按 v1 方式归档（2026-11-06 v3.0.0 发布后已从仓库删除） | 用户选推荐项 |
| 行为范围 | 第一版顺带修 safety-audit 第 10 项三处待改：保险丝轮次里配置层切换挪到 tj_step 之后；未接电时不写 WTR、不读 CP 节点；CPU/GPU 曲线加降温回差 | 用户选「顺带修全部三项」 |
| 回差 | 新配置项 `RUNTIME_HYST`、`GPU_HYST`，单位 0.1°C，默认 20（2°C），范围 0..50，0 等于 v2 行为；两项进 WebUI 可编辑 | 用户定默认 20；WebUI 暴露选推荐项 |
| 版本号 | v3.0.0，versionCode 3000；后续 v3.0.x 用 3001 起 | 用户授权升 major |
| ctl.sh 边界 | ctl.sh 改为只转发给 `xtcd ctl` 的轻量封装，apply/defaults/snapshot/校验/restart/alive 由 Go 实现，默认值单源 | 用户选「转发给 xtcd」 |
| Python 脚本 | 电脑侧分析、回放与构建脚本保留 Python | 票面，用户未否决 |

agent 拟、用户未否决的派生项：对拍用 xtcd 的测试专用 v2 兼容开关与 shell 逐轮全等；未接电判定看 `power_supply/usb/online`，CP 保险丝已跳闸时继续读 CP；只用 Go 标准库；Go 版本写在 `module/v3/daemon/go.mod` 的 `go` 行，本机与 CI 同读；ZIP 与 .sha256 仍是唯一发布资产。

## 进程模型

- `service.sh` 用 setsid 拉起 `$MODDIR/xtcd`。单进程，主循环一个 goroutine，TERM/INT/HUP 送进主循环做与 v2 相同的退出清理；`GOMAXPROCS(1)`。
- 单实例沿用 `$DATA/daemon.lock` mkdir 锁加 pid 文件。判定过期的锁时读 `/proc/<pid>/cmdline`：argv[0] 是模块目录下的 xtcd 且不是 `ctl` 子命令才算另一实例。
- 周期沿用「2 秒等待加工作耗时」，配置变更按 mtime 每轮检查（进程内 stat）。
- 常态每轮零子进程：sha256、载荷复制、/proc 扫描找 mi_thermald、uptime、时间戳、原子改名全在进程内。仍调外部命令的只有两处非每轮路径：`setprop ctl.restart mi_thermald`，放置载荷后的 `restorecon -RF`。`chattr -i` 用 ioctl，chown/chmod 用系统调用。
- 工具链：GOOS=linux、GOARCH=arm64、CGO_ENABLED=0、-trimpath、buildid 置空，不用 GOOS=android；零第三方依赖（`scripts/build_daemon.sh` 读回 `go version -m` 核对无 dep 行）。版本只写在 `module/v3/daemon/go.mod` 的 `go` 行，CI 的 setup-go 同读，构建脚本断言 `go env GOVERSION` 相等；本机的 Go 比它旧时 `go` 命令自己取这一版。
- 已知风险：Go 运行时在 Android 内核上的线程、定时唤醒与 GC 行为未在本机量过。真机验收读回每轮 fork 数（目标 0）、CPU 时间与线程数。

## 接口边界

- 文件接口不变：`config.conf`、`state.txt`（前 61 个字段与顺序与 v2 相同，新字段 `rt_hyst_th`、`gpu_hyst_th` 追加在末尾）、`engine.log`（时间戳加 `[run]` 前缀的文案不变）、`engine.pid`、`daemon.lock`、`layer.manifest`、`layer.pending`。
- ctl 命令集与输出文案沿用 v2 ctl.sh；`defaults` 多出两项（33 项）；`snapshot` 的 `cf.*` 同步 33 项。WebUI 的 `CONF_KEYS` 同步加两项，性能页与 GPU 区各加一个回差输入。
- 配置层：状态名 active / off / skip:* / error:*、所有权记录、待重启退避、layer.pending 落盘与新实例补做全部保留。
- 测试入口：`XTC_SYSROOT`（把 /sys、/dev、/proc、/odm、/data/vendor 挂到假目录）、`XTC_TOOLBIN`（外部命令替身目录；设置后 `setprop`/`restorecon` 只执行该目录下的同名文件，没有替身就不执行，绝不会落到宿主 `/system/bin`）、`XTC_DATA`、`XTC_MODDIR`、`XTC_LAYER_DST`、`XTC_LAYER_ODM`、`XTC_LAYER_PEER` 与 v2 相同；新增 `XTC_TICK_MS`、`XTC_MAX_TICKS`、`XTC_NODE_WAIT_S`。时间源读 sysroot 下的 `/proc/uptime`。对拍专用的 `XTC_V2_COMPAT`、`XTC_STEP_DIR` 随 v2 删除一并去掉（2026-11-06）。

## 三处行为变化（相对 v2）

1. 保险丝轮次：配置层切换（`layer_tick`）从 `tj_step` 之前挪到之后，保险丝触发当轮先把芯片阈值回 95000，再做可能阻塞约 10 秒的服务重启。v2 实测两次晚 23 到 32 秒。
2. 未接电去重：有线 `power_supply/usb/online` 与无线 `power_supply/wireless/online` 都不是 1 时判为未接电（usb 节点读不到时按接电处理，保险丝不因读不到而失效）：不读 cp_master 三个节点，`tdie`、`cp_vbus`、`cp_ibus` 留空；放行与回原厂两条路径改为读回不同才写（限流路径见第 6 项）；保险丝已因 tdie 跳闸时继续读 CP，否则拔线后无法恢复。
3. 曲线回差：CPU 机身曲线与 GPU 曲线各加降温回差（`RUNTIME_HYST`、`GPU_HYST`），规则同芯片曲线的 `tj_curve_eval`：升温立即进档，降温按 T 加回差再判一次取更紧者、不超过当前档。回差 0 等于 v2。v3.0.3 起两条曲线的选档改为“每档温度是上界”（与充电曲线相同，`curve.UpperIndex`/`UpperHyst`），回差仍按“T 加回差再判一次”，记忆值是所在档的温度。

## 真机验收后追加的五处变化（2026-10-30）

首个候选 v3-ae37b9b 真机验收与用户重启后的读回（票 #17 评论）发现以下问题，用户裁定四项都在 v3.0.0 修复；第五项是修复对拍误触真机所需的隔离条件。编号接上节：

4. 载荷选择看模块能否接管充电：`CHG_STOCK_OFF=1` 时只有充电温控开启、电池温度可读、充电台账（`business-votable` 的 status、force_active、force_val）都在，才选去掉原厂充电段的 nochg 载荷；否则选保留原厂段的载荷（nogpu 或 base），原因变化时记一次 `layer: 保留原厂充电段（<原因>）`，恢复时记 `layer: 模块可以接管充电，按 CHG_STOCK_OFF 移除原厂充电段`。依据：用户重启后台账晚约 3 分钟才出现（debugfs 挂载点与 scene-daemon 启动同时出现，挂载方未确认），这期间 v2 与首个候选都已去掉原厂段，又无法限流，充电只剩 JEITA 与电池保险丝，实测电池到 48.1°C。代价：开机时台账未就绪会先换到保留原厂段的载荷，台账出现后再换回，每次换载荷重启一次 mi_thermald。未覆盖：开机后到 xtcd 启动前约 45 秒，mi_thermald 仍加载上次留下的载荷；WebUI 未改，此时充电段一行显示「接管未生效，系统充电温控仍在」。
5. 限流失败日志去重：连续失败只记第一条 `charge: limit failed; restoring original`，成功或走其他分支后，下一次失败再记一条（v2 与首个候选台账晚挂载时每 2 秒一条，实测 2 分钟 40 条）。
6. 未接电时限流路径也读回不同才写（WTR=0、force_val、force_active=1 三项），读回校验照旧；接电时照常每轮写。依据：电池达到 CHARGE_CURVE 第一档后，未接电时每轮写 WTR，内核每次报 `charger is not online`（真机 40 秒 20 对）。
7. boost 写后读回：改回 1 或关闭后读回不符时记 `boost: 改回 1 失败（读回 <值>，节点可能被设为只读）` 或 `boost: 关闭失败（…）`，同一情况只记一次，不再记 `corrected` 或 `disabled`。依据：Scene 把 boost 节点设为只读 0，v2 与首个候选每次启动都记 `corrected 0 -> 1`，实际仍是 0。
8. 测试模式不碰宿主命令：`setprop`、`restorecon` 原来固定优先 `/system/bin` 下的绝对路径。现在设了 `XTC_SYSROOT` 或 `XTC_TOOLBIN` 时，只执行 `XTC_TOOLBIN` 里的同名替身；没有替身就什么都不做，不会退化成按宿主 `PATH` 查找。真机（两者都没设）规则不变。依据见下节两次事故；修复后对拍 18 个场景全等，而隔离实例在 Android 上跑也不再重启真实 mi_thermald。

`XTC_V2_COMPAT=1` 曾只供对拍（2026-11-06 随 v2 删除）：恢复 v2 的轮次顺序与每轮写 WTR、读 CP；回差由配置置 0；第 4–7 项全部按 v2 行为（第 8 项只影响测试模式的命令查找，真机分支不变）。

## 已知的非等价之处（实现时记录，真实节点不会出现或属刻意改进）

- 温度与曲线值按整数解析：`0123` 这类带前导零的读数在日志里显示 123，shell 原样显示；超出 int64 的读数按无效处理。
- 信号时机：shell 可能在一轮中途退出，Go 只在每轮开头的等待处响应信号，退出前把当前轮做完；启动段两者都不接管信号。
- 清单末行缺换行时 shell 的 `cat | sed` 会把两行粘在一起，Go 不复制这个毛病。
- ctl `restart` 识别守护按 argv[0] 等于模块目录下的 xtcd 且不是 ctl 子命令，engine.pid 内容须全是数字；二进制缺失的文案是「xtcd 不存在」。
- 配置变更按完整 mtime 比较（v2 只比秒）。

## 测试与对拍

- Go 表驱动单测：配置解析与回落、校验文案、曲线与档位、体感合成、频率换档、台账 status 解析、回差、状态机、配置层。
- 黑盒对拍（`scripts/test_daemon_parity.py`，2026-10-30 实现，2026-11-06 随 v2 删除，只在 Git 历史中）：造假 sysroot 与场景（温度序列、节点缺失、写失败、ROM 不符、外来文件、载荷切换），同一场景分别驱动 shell 完整主循环副本与 `XTC_V2_COMPAT=1` 的 xtcd，逐轮比较去掉时间戳的 state.txt 前 61 个字段、engine.log 事件序列、每个节点的写入值序列。shell 侧沿用 data/daemon-overhead/20261020/prepare_full2.py 的路径重定向做法。
- 旧用例映射（2026-10-30 实现时逐条移植，原用例名写在各 Go 测试文件注释里）：
  - test_tj_layer 94 项：90 项移植到 `internal/layer` 测试；「非法阈值回落默认」「目标降低时保险随之有效」由 `internal/conf` 测试覆盖，「卸载撤下配置层」「卸载补做待恢复」测的是 uninstall.sh（v3 未改；2026-11-06 随 v2 删除迁到 `internal/layer/uninstall_test.go`，执行 module/v3 的真实脚本）。
  - test_daemon_overhead 30 项：前 22 项批量校验用例按结果断言移植到 layer 测试（哈希调用次数不移植）；其余 8 项是 shell 变量版读取与原写法的对照，对应 `internal/nodes` 的 ReadTemp/ReadValue 用例表。
  - test_safety 114 项：主循环分段用例移植到 `internal/engine`（保险丝、FUSE_CPU_KEEP、tdie、re-arm、运行曲线写入失败与交还重试、GPU、充电回差与零值档、adapter 钳位、台账缺失、boost、状态机、模块目录消失、锁接管）；ctl 用例与 restart 四个竞态场景移植到 `internal/ctl`；load_conf 由 `internal/conf` 测试覆盖，安装器三项（首装默认配置约定与 40/45/48°C 边界、升级保留配置字节）2026-11-06 迁到 `internal/conf/install_test.go`；打包用例（核对 gpu_freq_table.conf 入包）改由 `scripts/test_build_module_zip.py` 覆盖，断言 ZIP 正好含 module/v3 的全部运行文件。
- 对拍结果（2026-10-30，本机）：`scripts/test_daemon_parity.py` 18 个场景（常态、升降温跨档、电池与 CP 保险丝、整机退让、未接电、充电跨档与钳位、台账缺失与晚挂载、ROM 不符、外来文件、热重载、冷却设备写失败、芯片保险、GPU 曲线、芯片曲线、boost 校核、模块目录消失、启动即 ROM 不符）逐轮全等，含退出清理。
- 误触真机的两次经过（2026-10-30，Eta）：`setprop` 原先固定走 `/system/bin/setprop`。
  1. 16:48 首次跑 verify.sh：对拍 1 PASS、17 FAIL。Eta 的 Debian 与手机共用内核与文件系统视图、能看见手机真实的 `/system`，于是测试进程的 `ctl.restart mi_thermald` 落到了手机 init 上——dmesg 记录两次重启，mi_thermald 停约 5 秒后由 init 自动拉起。电脑端 WSL 没有 `/system`，从未暴露这个隐患。
  2. 修成「设了 XTC_SYSROOT 时只按 PATH 查」之后，对拍在 Debian 上 18 PASS（Debian 的 PATH 里没有 `/system/bin`），但同一条规则在 Android 上无效：隔离实例的 PATH 就含 `/system/bin`，所以做第 4、5 项隔离回放时又把真实 mi_thermald 从 23782 换成 339（16:59:45）。现场随后核对无异常：dynamic_tj 105000、105 个配置文件与 nogpu-nochg 一致、xtcd 31834 未退出、配置未变。
  最终规则见第 8 项（`XTC_TOOLBIN`，无替身不执行），并加四个单测（`internal/engine/sys_test.go`）：真机分支优先 `/system/bin`；只设 sysroot 时 `tool` 返回不可执行；测试模式下即使 PATH 里有 `setprop` 也不执行；给了 `XTC_TOOLBIN` 时替身被调用且参数原样。对拍脚本同步设置 `XTC_TOOLBIN=<树>/bin`。
- `scripts/verify.sh` 已加 gofmt、go vet、go test；check.sh 第 1、2、3、9 项扩到 module/v3 与 Go 源。
- 真机：先把 Go 测试二进制交叉编译到 arm64 在 Eta 上跑只读用例，再按 README「验收」与 safety-audit 台账逐项验收。每次部署前单独取用户授权。

## 构建与发布

- `scripts/build_daemon.sh`：断言工具链、交叉构建 `module/v3/xtcd`（已忽略，不入库），读回 `go version -m` 核对平台、CGO、无依赖，打印 SHA-256；`--host <路径>` 出本机架构版供离线测试。
- `go -C module/v3/daemon run ./cmd/release zip` 默认打包 module/v3，核对 xtcd 是 arm64 静态 ELF 并打印其 SHA-256。
- CI（`.github/workflows/release.yml`）：setup-go 读 `module/v3/daemon/go.mod`，verify.sh 后构建二进制，核对 `vcs.revision` 等于标签提交且 `vcs.modified=false`，再打包发布。ZIP 与 .sha256 仍是唯一资产。
- `scripts/deploy_inplace.sh`：认 ZIP 根目录的 xtcd；xtcd 经同目录临时名 mv 覆盖（运行中的二进制直接 cp 会被内核拒绝）；模块目录里有 v2 的 run.sh 时拒绝部署，v2 升 v3 只走刷包加重启。

## 真机验收清单（候选阶段，每一步部署前取用户授权）

候选包由 `scripts/build_daemon.sh` 加 `go -C module/v3/daemon run ./cmd/release zip --suffix v3-<提交哈希>` 构建，文件名与 SHA-256 一起交付；部署走 `scripts/deploy_inplace.sh <zip> <sha256>`（不重启手机）或由用户在 KernelSU 管理器刷入。回退：`deploy_inplace.sh` 的备份目录，或刷回 v2.0.14 正式包。

1. 守护存活与身份：`sh <模块目录>/ctl.sh version` 为 v3.0.0/3000；`sh ctl.sh alive` 有 PID；`cat /proc/<pid>/cmdline` 的 argv[0] 是模块目录下的 xtcd 绝对路径；`ls /proc/<pid>/task | wc -l` 读回线程数。
2. 开销读回（票面要求）：`measure.sh <pid> 120` 的单核百分比与状态更新最大间隔；用 `data/daemon-overhead/20261020/trace_replay.sh` 的 tracefs 临时实例方法对真实守护记录 120 秒内 sched_process_fork 次数（目标 0，mi_thermald 重启除外）。
3. 启动日志：engine.log 的 start、discover（missing=0）、TJ_LAYER 行、layer applied、dynamic_tj 95000 -> 105000、armed；state.txt 的 layer=active、layer_set、tj_state=armed、trip_bad=0。
4. 配置层放置与撤下：`ctl.sh tj-off` 后两轮内 layer=off、/data/vendor/thermal/config 只剩他人文件、dynamic_tj=95000、mi_thermald PID 变化；`tj-on` 后恢复 active。
5. GPU 场景限频切换：`gpu-stock-on` / `gpu-stock-off` 看 layer_set 在 nochg 与 nogpu-nochg 之间切换并重启服务。
6. 芯片过热保护与恢复、电池保险丝换载荷：按 safety-audit 台账的既有方法（负载或自然高温）复核，读回顺序应为「阈值先回 95000，再重启服务」。
7. ROM 哈希不符退出：临时把 XTC_LAYER_ODM 指向改过的副本启动一次（隔离目录），看 skip:odm_mismatch 且目标目录不被写。
8. 未接电去重（新行为，需插拔）：拔线后 state 的 tdie、cp_vbus、cp_ibus 为空、usb=0，dmesg 不再每轮出现 WTR 写入报错（放行、回原厂、限流三条路径都看；限流路径的去重是第 6 项，首个候选不含）；插线后恢复读数；放在无线充电板上时 tdie 有读数（wireless/online=1）；拔线前让 CP 保险丝跳闸的路径仍能按 CP 温度恢复。
9. 回差（新行为）：体感在档位阈值附近波动时 engine.log 的 runtime/gpu 切换次数明显少于 v2 同条件；`RUNTIME_HYST=0` 时与 v2 一致。
10. WebUI：按 2026-10-30 WebUI 交回报告的八步在真实页面验收「降温缓冲」与保存链路（snapshot、apply、defaults 经 ctl.sh 转发）。
11. ctl restart：`ctl.sh restart` 后 PID 变化、锁接管正常、无残留实例；覆盖二进制后 restart 起的是新文件（`ctl.sh version` 与 ZIP 内一致）。
12. 退出清理：`kill -TERM <pid>` 后 nolimit=0、force_active=0、WTR=0、boost=1（节点被外部设为只读时除外）、dynamic_tj=95000、锁目录删除、日志有 exit 行；`kill -9` 后 `ctl.sh restart` 起新守护并接管过期的锁，放宽由新守护重新持有。restart 只在守护不响应 TERM、被它强杀之后才撤销放宽（与 v2 ctl.sh 同一结构），守护已经不在时不撤销。
13. 时间戳：engine.log 与 state.txt 的 ts 为本地时间（与 `date` 一致）。
14. 第 4–7 项（第二个候选起）：开机或台账未就绪时 layer_set 为 nogpu、日志有「保留原厂充电段（充电台账不可用）」，台账出现后换回 nogpu-nochg；台账缺失期间 `limit failed` 只有一条；未接电且电池在限流档时 dmesg 没有守护线程的 WTR 写入；boost 被设为只读时日志是「改回 1 失败」而不是 `corrected`。
15. 对拍隔离（第 8 项）：在 Eta 的 Debian 里跑 `scripts/test_daemon_parity.py` 前后，手机 `pidof mi_thermald` 不变，dmesg 无新的 `ctl.restart`；`scripts/verify.sh` 全项通过。
