# 守护 v3：Go 静态二进制（方案与决定）

## 当前结论速览

2026-10-30 用户裁定（票 dzshzx/xiaomi17-thermal-research#17）：`module/v2` 的 shell 守护改写为纯 Go 静态二进制 `xtcd`，源码在新建的 `module/v3/`，对外文件接口不变，版本定为 v3.0.0 / versionCode 3000。本页记录方案、裁定与实现边界；实现进度与验收证据以票与 [safety-audit.md](safety-audit.md) 为准。本页写成时 v3 尚未上真机，module/v2 的 v2.0.14 仍是现役部署。

## 用户决定（2026-10-30）

| 决定 | 内容 | 来源 |
|---|---|---|
| 源码布局 | 新建 `module/v3/` 为交付源（ctl.sh、webroot、四套载荷、module.prop，Go 源在 `module/v3/daemon/`，不含 run*.sh）；`module/v2/` 冻结为 shell 回退版，一行不动，v3 真机验收完成后按 v1 方式归档 | 用户选推荐项 |
| 行为范围 | 第一版顺带修 safety-audit 第 10 项三处待改：保险丝轮次里配置层切换挪到 tj_step 之后；未接电时不写 WTR、不读 CP 节点；CPU/GPU 曲线加降温回差 | 用户选「顺带修全部三项」 |
| 回差 | 新键 `RUNTIME_HYST`、`GPU_HYST`，单位 0.1°C，默认 20（2°C），范围 0..50，0 等于 v2 行为；两项进 WebUI 可编辑 | 用户定默认 20；WebUI 暴露选推荐项 |
| 版本号 | v3.0.0，versionCode 3000；后续 v3.0.x 用 3001 起 | 用户授权升 major |
| ctl.sh 边界 | ctl.sh 变薄壳转发 `xtcd ctl`，apply/defaults/snapshot/校验/restart/alive 由 Go 实现，默认值单源 | 用户选「转发给 xtcd」 |
| Python 脚本 | 电脑侧分析、回放与构建脚本保留 Python | 票面，用户未否决 |

agent 拟、用户未否决的派生项：对拍用 xtcd 的测试专用 v2 兼容开关与 shell 逐轮全等；未接电判定看 `power_supply/usb/online`，CP 保险丝已跳闸时继续读 CP；只用 Go 标准库；`.go-version` 钉 1.27.3 由 mise 与 CI 同读；ZIP 与 .sha256 仍是唯一发布资产。

## 进程模型

- `service.sh` 用 setsid 拉起 `$MODDIR/xtcd`。单进程，主循环一个 goroutine，TERM/INT/HUP 送进主循环做与 v2 相同的退出清理；`GOMAXPROCS(1)`。
- 单实例沿用 `$DATA/daemon.lock` mkdir 锁加 pid 文件。陈旧锁判定读 `/proc/<pid>/cmdline`：argv[0] 是模块目录下的 xtcd 且不是 `ctl` 子命令才算另一实例。
- 周期沿用「2 秒等待加工作耗时」，配置变更按 mtime 每轮检查（进程内 stat）。
- 常态每轮零子进程：sha256、载荷复制、/proc 扫描找 mi_thermald、uptime、时间戳、原子改名全在进程内。仍调外部命令的只有两处非每轮路径：`setprop ctl.restart mi_thermald`，放置载荷后的 `restorecon -RF`。`chattr -i` 用 ioctl，chown/chmod 用系统调用。
- 工具链：GOOS=linux、GOARCH=arm64、CGO_ENABLED=0、-trimpath、buildid 置空，不用 GOOS=android；零第三方依赖（`scripts/build_daemon.sh` 读回 `go version -m` 核对无 dep 行）。版本由仓根 `.go-version` 钉住，`mise.toml` 与 CI 的 setup-go 同读，构建脚本断言 `go env GOVERSION` 相等。
- 已知风险：Go 运行时在 Android 内核上的线程、定时唤醒与 GC 行为未在本机量过。真机验收读回每轮 fork 数（目标 0）、CPU 时间与线程数。

## 接口边界

- 文件接口不变：`config.conf`、`state.txt`（前 61 个键与顺序与 v2 相同，新键 `rt_hyst_th`、`gpu_hyst_th` 追加在末尾）、`engine.log`（时间戳加 `[run]` 前缀的文案不变）、`engine.pid`、`daemon.lock`、`layer.manifest`、`layer.pending`。
- ctl 命令集与输出文案沿用 v2 ctl.sh；`defaults` 多出两键（33 键）；`snapshot` 的 `cf.*` 同步 33 键。WebUI 的 `CONF_KEYS` 同步加两键，性能页与 GPU 区各加一个回差输入。
- 配置层：状态名 active / off / skip:* / error:*、所有权记录、待重启退避、layer.pending 落盘与新实例补做全部保留。
- 测试入口：`XTC_SYSROOT`（把 /sys、/dev、/proc、/odm、/data/vendor 挂到假目录）、`XTC_DATA`、`XTC_MODDIR`、`XTC_LAYER_DST`、`XTC_LAYER_ODM`、`XTC_LAYER_PEER` 与 v2 相同；新增 `XTC_TICK_MS`、`XTC_MAX_TICKS`、`XTC_NODE_WAIT_S`、`XTC_V2_COMPAT`。时间源读 sysroot 下的 `/proc/uptime`，对拍用假时钟。

## 三处行为变化（相对 v2）

1. 保险丝轮次：配置层切换（`layer_tick`）从 `tj_step` 之前挪到之后，保险丝触发当轮先把芯片阈值回 95000，再做可能阻塞约 10 秒的服务重启。v2 实测两次晚 23 到 32 秒。
2. 未接电去重：有线 `power_supply/usb/online` 与无线 `power_supply/wireless/online` 都不是 1 时判为未接电（usb 节点读不到时按接电处理，保险丝不因读不到而失效）：不读 cp_master 三个节点，`tdie`、`cp_vbus`、`cp_ibus` 留空；放行与回原厂两条路径改为读回不同才写（限流路径每轮照写，与 v2 同）；保险丝已因 tdie 跳闸时继续读 CP，否则拔线后无法恢复。需插拔与无线充电实测。
3. 曲线回差：CPU 机身曲线与 GPU 曲线各加降温回差（`RUNTIME_HYST`、`GPU_HYST`），规则同芯片曲线的 `tj_curve_eval`：升温立即进档，降温按 T 加回差再判一次取更紧者、不超过当前档。回差 0 等于 v2。

`XTC_V2_COMPAT=1` 只供对拍：恢复 v2 的轮次顺序与每轮写 WTR、读 CP；回差由配置置 0。

## 已知的非等价之处（实现时记录，真实节点不会出现或属刻意改进）

- 温度与曲线值按整数解析：`0123` 这类带前导零的读数在日志里显示 123，shell 原样显示；超出 int64 的读数按无效处理。
- 信号时机：shell 可能在一轮中途退出，Go 只在每轮开头的等待处响应信号，退出前把当前轮做完；启动段两者都不接管信号。
- 清单末行缺换行时 shell 的 `cat | sed` 会把两行粘在一起，Go 不复制这个毛病。
- ctl `restart` 识别守护按 argv[0] 等于模块目录下的 xtcd 且不是 ctl 子命令，engine.pid 内容须全是数字；二进制缺失的文案是「xtcd 不存在」。
- 配置变更按完整 mtime 比较（v2 只比秒）。

## 测试与对拍

- Go 表驱动单测：配置解析与回落、校验文案、曲线与档位、体感合成、频率换档、台账 status 解析、回差、状态机、配置层。
- 黑盒对拍（`scripts/test_daemon_parity.py`，待实现）：造假 sysroot 与场景（温度序列、节点缺失、写失败、ROM 不符、外来文件、载荷切换），同一场景分别驱动 shell 完整主循环副本与 `XTC_V2_COMPAT=1` 的 xtcd，逐轮比较去掉时间戳的 state.txt 前 61 键、engine.log 事件序列、每个节点的写入值序列。shell 侧沿用 data/daemon-overhead/20261020/prepare_full2.py 的路径重定向做法。
- 旧用例映射（2026-10-30 实现时逐条移植，原用例名写在各 Go 测试文件注释里）：
  - test_tj_layer 94 项：90 项移植到 `internal/layer` 测试；「非法阈值回落默认」「目标降低时保险随之有效」由 `internal/conf` 测试覆盖，「卸载撤下配置层」「卸载补做待恢复」测的是 uninstall.sh（v3 未改，v2 测试继续覆盖）。
  - test_daemon_overhead 30 项：前 22 项批量校验用例按结果断言移植到 layer 测试（哈希调用次数不移植）；其余 8 项是 shell 变量版读取与原写法的对照，对应 `internal/nodes` 的 ReadTemp/ReadValue 用例表。
  - test_safety 114 项：主循环分段用例移植到 `internal/engine`（保险丝、FUSE_CPU_KEEP、tdie、re-arm、运行曲线写入失败与交还重试、GPU、充电回差与零值档、adapter 钳位、台账缺失、boost、状态机、模块目录消失、锁接管）；ctl 用例与 restart 四个竞态场景移植到 `internal/ctl`；load_conf 与安装器用例分别由 `internal/conf` 测试和 v2 测试覆盖；打包用例改在 build_module_zip 的 v2 路径上保留。
- 对拍结果（2026-10-30，本机）：`scripts/test_daemon_parity.py` 18 个场景（常态、升降温跨档、电池与 CP 保险丝、整机退让、未接电、充电跨档与钳位、台账缺失与晚挂载、ROM 不符、外来文件、热重载、冷却设备写失败、芯片保险、GPU 曲线、芯片曲线、boost 校核、模块目录消失、启动即 ROM 不符）逐轮全等，含退出清理。
- `scripts/verify.sh` 已加 gofmt、go vet、go test；check.sh 第 1、2、3、9 项扩到 module/v3 与 Go 源。
- 真机：先把 Go 测试二进制交叉编译到 arm64 在 Eta 上跑只读用例，再按 README「验收」与 safety-audit 台账逐项验收。每次部署前单独取用户授权。

## 构建与发布

- `scripts/build_daemon.sh`：断言工具链、交叉构建 `module/v3/xtcd`（已忽略，不入库），读回 `go version -m` 核对平台、CGO、无依赖，打印 SHA-256；`--host <路径>` 出本机架构版供离线测试。
- `scripts/build_module_zip.py` 默认打包 module/v3，核对 xtcd 是 arm64 静态 ELF 并打印其 SHA-256；`--module-dir module/v2` 打包冻结的 shell 回退版。
- CI（`.github/workflows/release.yml` 与 `ci/release.yml`）：setup-go 读 `.go-version`，verify.sh 后构建二进制，核对 `vcs.revision` 等于标签提交且 `vcs.modified=false`，再打包发布。ZIP 与 .sha256 仍是唯一资产。
- `scripts/deploy_inplace.sh`：认 ZIP 根目录的 xtcd；xtcd 经同目录临时名 mv 覆盖（运行中的二进制直接 cp 会被内核拒绝）；原地从 v2 升级时删除 run.sh、run_core.sh、run_layer.sh。

## 真机验收清单（候选阶段，每一步部署前取用户授权）

候选包由 `scripts/build_daemon.sh` 加 `build_module_zip.py --suffix v3-<提交哈希>` 构建，文件名与 SHA-256 一起交付；部署走 `scripts/deploy_inplace.sh <zip> <sha256>`（不重启手机）或由用户在 KernelSU 管理器刷入。回退：`deploy_inplace.sh` 的备份目录，或刷回 v2.0.14 正式包。

1. 守护存活与身份：`sh <模块目录>/ctl.sh version` 为 v3.0.0/3000；`sh ctl.sh alive` 有 PID；`cat /proc/<pid>/cmdline` 的 argv[0] 是模块目录下的 xtcd 绝对路径；`ls /proc/<pid>/task | wc -l` 读回线程数。
2. 开销读回（票面要求）：`measure.sh <pid> 120` 的单核百分比与状态更新最大间隔；用 `data/daemon-overhead/20261020/trace_replay.sh` 的 tracefs 临时实例方法对真实守护记录 120 秒内 sched_process_fork 次数（目标 0，mi_thermald 重启除外）。
3. 启动日志：engine.log 的 start、discover（missing=0）、TJ_LAYER 行、layer applied、dynamic_tj 95000 -> 105000、armed；state.txt 的 layer=active、layer_set、tj_state=armed、trip_bad=0。
4. 配置层放置与撤下：`ctl.sh tj-off` 后两轮内 layer=off、/data/vendor/thermal/config 只剩他人文件、dynamic_tj=95000、mi_thermald PID 变化；`tj-on` 后恢复 active。
5. GPU 场景限频切换：`gpu-stock-on` / `gpu-stock-off` 看 layer_set 在 nochg 与 nogpu-nochg 之间切换并重启服务。
6. 芯片过热保护与恢复、电池保险丝换载荷：按 safety-audit 台账的既有方法（负载或自然高温）复核，读回顺序应为「阈值先回 95000，再重启服务」。
7. ROM 哈希不符退出：临时把 XTC_LAYER_ODM 指向改过的副本启动一次（隔离目录），看 skip:odm_mismatch 且目标目录不被写。
8. 未接电去重（新行为，需插拔）：拔线后 state 的 tdie、cp_vbus、cp_ibus 为空、usb=0，dmesg 不再每轮出现 WTR 写入报错；插线后恢复读数；放在无线充电板上时 tdie 有读数（wireless/online=1）；拔线前让 CP 保险丝跳闸的路径仍能按 CP 温度恢复。
9. 回差（新行为）：体感在档位阈值附近波动时 engine.log 的 runtime/gpu 切换次数明显少于 v2 同条件；`RUNTIME_HYST=0` 时与 v2 一致。
10. WebUI：按 2026-10-30 WebUI 交回报告的八步在真实页面验收「降温缓冲」与保存链路（snapshot、apply、defaults 经 ctl.sh 转发）。
11. ctl restart：`ctl.sh restart` 后 PID 变化、锁接管正常、无残留实例；覆盖二进制后 restart 起的是新文件（`ctl.sh version` 与 ZIP 内一致）。
12. 退出清理：`kill -TERM <pid>` 后 nolimit=0、force_active=0、WTR=0、boost=1、dynamic_tj=95000、锁目录删除、日志有 exit 行；`kill -9` 后 `ctl.sh restart` 撤销残留放宽并起新守护。
13. 时间戳：engine.log 与 state.txt 的 ts 为本地时间（与 `date` 一致）。
