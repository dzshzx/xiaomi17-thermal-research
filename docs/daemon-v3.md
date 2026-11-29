# 守护 v3：Go 静态二进制（方案与决定）

## 当前结论速览

守护是纯 Go 静态二进制 `xtcd`（票 dzshzx/xiaomi17-thermal-research#17），源码在 `module/v3/`，对外文件接口与 shell 版相同。本页记录方案、决定与实现边界；进程模型、包划分、测试入口与构建见 `module/v3/AGENTS.md`；验收证据以票与 [safety-audit.md](safety-audit.md)「v3.0.0发布验收」为准，发布凭证见 [data/releases/v3.0.0](../data/releases/v3.0.0/README.md)。

真机上芯片过热保护未自然触发：满载被固件稳在约 101°C。无线充电未验。

## 用户决定

- 回差 `RUNTIME_HYST`、`GPU_HYST` 的默认值 20（2°C）是用户定的取值。
- 电脑侧分析与回放脚本保留 Python，不随守护改写成 Go。
- 电池保险丝默认 48.0°C（`FUSE_TEMP` 480）是用户定的取值。

已知风险：Go 运行时在 Android 内核上的线程、定时唤醒与 GC 行为未在本机量过。真机验收实测每轮 fork 数（目标 0）、CPU 时间与线程数。

## 三处行为变化（相对 v2）

1. 保险丝轮次：配置层切换（`layer_tick`）放在 `tj_step` 之后，保险丝触发当轮先把芯片阈值回 95000，再做可能阻塞约 10 秒的服务重启。v2 先切换配置层，实测两次晚 23 到 32 秒（原始记录在 Git 历史 83a239f:data/field-review/20261020/README.md「保险丝与曲线切换」）。
2. 未接电去重：有线 `power_supply/usb/online` 与无线 `power_supply/wireless/online` 都不是 1 时判为未接电（usb 节点读不到时按接电处理，保险丝不因读不到而失效）：不读 cp_master 三个节点，`tdie`、`cp_vbus`、`cp_ibus` 留空；放行与回原厂两条路径改为读出不同才写（限流路径见第 6 项）；保险丝已因 tdie 跳闸时继续读 CP，否则拔线后无法恢复。依据：v2 未接电时每轮仍写 WTR、读 cp_master 三节点，30 秒内引发 `cp_sysfs_show dev_driverdata is 0` 内核报错 36 条（原始记录在 Git 历史 83a239f:data/field-review/20261020/README.md「v2 shell 守护的开销构成」）。
3. 曲线回差：CPU 机身曲线与 GPU 曲线各加降温回差（`RUNTIME_HYST`、`GPU_HYST`），规则同芯片曲线：升温立即进档，降温按 T 加回差再判一次取更紧者、不超过当前档。回差 0 等于 v2。两条曲线的选档按“每档温度是上界”（与充电曲线相同，`curve.UpperIndex`/`UpperHyst`），记忆值是所在档的温度。依据：10-16 至 10-20 约 107 小时内 CPU 上限变化 669 次、GPU 456 次，相邻变化间机身温度常只差 0.1–0.3°C（原始记录在 Git 历史 83a239f:data/field-review/20261020/README.md「保险丝与曲线切换」）。

## 真机验收后追加的五处变化

首个候选真机验收与重启后的实机核对（票 #17 评论）发现的问题，修复如下；第 8 项是测试误触真机所需的隔离条件。编号接上节：

4. 载荷选择看模块能否接管充电：`CHG_STOCK_OFF=1` 时只有充电温控开启、电池温度可读、充电台账（`business-votable` 的 status、force_active、force_val）都在，才选去掉原厂充电段的 nochg 载荷；否则选保留原厂段的载荷（nogpu 或 base）。依据：用户重启后台账晚约 3 分钟才出现（debugfs 挂载点与 scene-daemon 启动同时出现，挂载方未确认），这期间若已去掉原厂段又无法限流，充电只剩 JEITA 与电池保险丝，实测电池到 48.1°C。代价：开机时台账未就绪会先换到保留原厂段的载荷，台账出现后再换回，每次换载荷重启一次 mi_thermald。未覆盖：开机后到 xtcd 启动前约 45 秒，mi_thermald 仍加载上次留下的载荷；WebUI 未改，此时充电段一行显示「接管未生效，系统充电温控仍在」。
5. 限流失败日志去重：连续失败只记第一条 `charge: limit failed; restoring original`，成功或走其他分支后，下一次失败再记一条。依据：台账晚挂载时每 2 秒一条，实测 2 分钟 40 条。
6. 未接电时限流路径也读出不同才写（WTR=0、force_val、force_active=1 三项），写后读取核对照旧；接电时照常每轮写。依据：电池达到 CHARGE_CURVE 第一档后，未接电时每轮写 WTR，内核每次报 `charger is not online`（真机 40 秒 20 对）。
7. boost 写后读取核对：改回 1 或关闭后读出不符时记 `boost: 改回 1 失败（读回 <值>，节点可能被设为只读）` 或 `boost: 关闭失败（…）`，同一情况只记一次。依据：Scene 把 boost 节点设为只读 0，v2 每次启动都记 `corrected 0 -> 1`，实际仍是 0。
8. 测试模式不碰宿主命令：设了 `XTC_SYSROOT` 或 `XTC_TOOLBIN` 时，`setprop`、`restorecon` 只执行 `XTC_TOOLBIN` 里的同名替身；没有替身就什么都不做，不会退化成按宿主 `PATH` 查找。真机（两者都没设）优先 `/system/bin` 下的绝对路径。依据见「验收记录」两次事故。

## 已知的非等价之处（实现时记录，真实节点不会出现或属刻意改进）

- 温度与曲线值按整数解析：`0123` 这类带前导零的读数在日志里显示 123，shell 原样显示；超出 int64 的读数按无效处理。
- 信号时机：shell 可能在一轮中途退出，Go 只在每轮开头的等待处响应信号，退出前把当前轮做完；启动段两者都不接管信号。
- 清单末行缺换行时 shell 的 `cat | sed` 会把两行粘在一起，Go 不复制这个毛病。
- ctl `restart` 识别守护按 argv[0] 等于模块目录下的 xtcd 且不是 ctl 子命令，engine.pid 内容须全是数字；二进制缺失的文案是「xtcd 不存在」。
- 配置变更按完整 mtime 比较（v2 只比秒）。

## 测试与对拍

- v2 时期的黑盒对拍脚本在 Git 历史 `e1ea330^:scripts/test_daemon_parity.py`；18 个场景曾逐轮全等。代码与测试注释里作移植出处点名的 shell 版文件（`module/v2/` 下的 run.sh、run_core.sh、run_layer.sh、ctl.sh）与 Python 用例（test_tj_layer.py、test_safety.py、safety_cases/、test_daemon_overhead.py）也都在 `e1ea330^`。
- 旧用例映射（原用例名写在各 Go 测试文件注释里）：
  - test_tj_layer 94 项：90 项在 `internal/layer` 测试；「非法阈值回落默认」「目标降低时保险随之有效」由 `internal/conf` 测试覆盖，「卸载撤下配置层」「卸载补做待恢复」在 `internal/layer/uninstall_test.go`（执行 module/v3 的真实脚本）。
  - test_daemon_overhead 30 项：前 22 项批量校验用例按结果断言在 layer 测试（哈希调用次数不移植）；其余 8 项是 shell 变量版读取与原写法的对照，对应 `internal/nodes` 的 ReadTemp/ReadValue 用例表。
  - test_safety 114 项：主循环分段用例在 `internal/engine`（保险丝、FUSE_CPU_KEEP、tdie、re-arm、运行曲线写入失败与交还重试、GPU、充电回差与零值档、adapter 钳位、台账缺失、boost、状态机、模块目录消失、锁接管）；ctl 用例与 restart 四个竞态场景在 `internal/ctl`；load_conf 由 `internal/conf` 测试覆盖，安装器三项（首装默认配置约定与 40/45/48°C 边界、升级保留配置字节）在 `internal/conf/install_test.go`；打包用例（核对 gpu_freq_table.conf 入包）由 `module/v3/daemon/cmd/release/zip_test.go` 覆盖。
- 真机：先把 Go 测试二进制交叉编译到 arm64 在手机的 Debian 里跑只读用例，再按 README「验收」与 safety-audit 台账逐项验收。每次部署前单独取用户授权。

## 验收记录

误触真机两次：手机上的 Debian 与手机共用内核与文件系统视图，能看见手机真实的 `/system`；电脑端 WSL 没有 `/system`，从不暴露这类问题。

1. `setprop` 原先固定走 `/system/bin/setprop`：在 Debian 里跑离线测试时，测试进程的 `ctl.restart mi_thermald` 落到了手机 init 上，mi_thermald 被重启两次（停约 5 秒后由 init 拉起）。
2. 改成「设了 XTC_SYSROOT 时只按 PATH 查」后，Debian 的 PATH 里没有 `/system/bin` 所以通过，但 Android 上隔离实例的 PATH 含 `/system/bin`，又把真实 mi_thermald 重启了一次。

最终规则见第 8 项，四个单测在 `internal/engine/sys_test.go`。

## 真机验收清单（候选阶段，每一步部署前取用户授权）

候选包由 `scripts/build_daemon.sh` 加 `go -C module/v3/daemon run ./cmd/release zip --suffix v3-<提交哈希>` 构建，文件名与 SHA-256 一起交付；部署走 `scripts/deploy_inplace.sh <zip> <sha256>`（不重启手机）或由用户在 KernelSU 管理器刷入。回退见 [release-flow.md](release-flow.md)「安装与回退」。

1. 守护存活与身份：`sh <模块目录>/ctl.sh version` 与所装包的版本一致（候选是 `v0.0.0-dev`）；`sh ctl.sh alive` 有 PID；`cat /proc/<pid>/cmdline` 的 argv[0] 是模块目录下的 xtcd 绝对路径；`ls /proc/<pid>/task | wc -l` 读取线程数。
2. 开销实测（票面要求）：`scripts/measure.sh <pid> 120` 的单核百分比与状态更新最大间隔；用 tracefs 临时实例对真实守护记录 120 秒内 sched_process_fork 次数（目标 0，mi_thermald 重启除外）；建实例、开关事件与清理的做法见 Git 历史 `a5d880b:data/daemon-overhead/20261020/trace_replay.sh`，把其中的回放命令换成等待 120 秒。
3. 启动日志：engine.log 的 start、discover（missing=0）、TJ_LAYER 行、layer applied、dynamic_tj 95000 -> 105000、armed；state.txt 的 layer=active、layer_set、tj_state=armed、trip_bad=0。
4. 配置层放置与撤下：`ctl.sh tj-off` 后两轮内 layer=off、/data/vendor/thermal/config 只剩他人文件、dynamic_tj=95000、mi_thermald PID 变化；`tj-on` 后恢复 active。
5. GPU 场景限频切换：`gpu-stock-on` / `gpu-stock-off` 看 layer_set 在 nochg 与 nogpu-nochg 之间切换并重启服务。
6. 芯片过热保护与恢复、电池保险丝换载荷：按 safety-audit 台账的既有方法（负载或自然高温）复核，核对顺序应为「阈值先回 95000，再重启服务」。
7. ROM 哈希不符退出：临时把 XTC_LAYER_ODM 指向改过的副本启动一次（隔离目录），看 skip:odm_mismatch 且目标目录不被写。
8. 未接电去重（需插拔）：拔线后 state 的 tdie、cp_vbus、cp_ibus 为空、usb=0，dmesg 不再每轮出现 WTR 写入报错（放行、回原厂、限流三条路径都看）；插线后恢复读数；放在无线充电板上时 tdie 有读数（wireless/online=1）；拔线前让 CP 保险丝跳闸的路径仍能按 CP 温度恢复。
9. 回差：体感在档位阈值附近波动时 engine.log 的 runtime/gpu 切换次数明显少于 `RUNTIME_HYST=0`；`RUNTIME_HYST=0` 时与 v2 一致。
10. WebUI：按 2026-10-30 WebUI 交回报告的八步在真实页面验收「降温缓冲」与保存链路（snapshot、apply、defaults 经 ctl.sh 转发）。
11. ctl restart：`ctl.sh restart` 后 PID 变化、锁接管正常、无残留实例；覆盖二进制后 restart 起的是新文件（`ctl.sh version` 与 ZIP 内一致）。
12. 退出清理：`kill -TERM <pid>` 后 nolimit=0、force_active=0、WTR=0、boost=1（节点被外部设为只读时除外）、dynamic_tj=95000、锁目录删除、日志有 exit 行；`kill -9` 后 `ctl.sh restart` 起新守护并接管过期的锁，放宽由新守护重新持有。restart 只在守护不响应 TERM、被它强杀之后才撤销放宽，守护已经不在时不撤销。
13. 时间戳：engine.log 与 state.txt 的 ts 为本地时间（与 `date` 一致）。
14. 第 4–7 项：开机或台账未就绪时 layer_set 为 nogpu、日志有「保留原厂充电段（充电台账不可用）」，台账出现后换回 nogpu-nochg；台账缺失期间 `limit failed` 只有一条；未接电且电池在限流档时 dmesg 没有守护线程的 WTR 写入；boost 被设为只读时日志是「改回 1 失败」而不是 `corrected`。
15. 测试隔离（第 8 项）：在手机的 Debian 里跑 `scripts/check.sh` 前后，手机 `pidof mi_thermald` 不变，dmesg 无新的 `ctl.restart`。
