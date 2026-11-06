# v3.0.0 发布与线上资产原地部署

守护进程由 shell 改写为 Go 静态二进制 `xtcd`（票 #17，方案与用户决定见 [daemon-v3.md](../../../docs/daemon-v3.md)）。2026-11-06 用户在剩余四项验收里选了三项要验（WebUI、CPU 回差、芯片过热保护负载测试），无线充电不验、只读核对节点，并授权验完即发版、把正式包部署到手机。全部步骤已完成；手机没有重启，用户配置字节没有改动。

## 正式发布身份

| 项目 | 已确认值 |
|---|---|
| 版本 | v3.0.0 / 3000 |
| 发布提交 | 91475da4edeeefde3979dd194646415b2f3ae2d3 |
| annotated tag 对象 | 4f717a002bd3532ff6a73642567c6d60ed8ad546，解引用到上述发布提交 |
| GitHub CI | Release 42191781147 success，标签 v3.0.0，headSha 与标签一致；推送 CI 42191777800 success |
| Release | v3.0.0，正式版（非草稿、非预发布），已核实为 latest；发布时间 2026-11-06 17:02:31 +08:00 |
| ZIP | xiaomi17_charge_thermal_v3.0.0.zip，2829068 字节，441 条 |
| ZIP SHA-256 | 67d235c6d51e2aa74ccb621f2103deffd762ecaf84aa6c5554bc46c6447c5e62 |
| GitHub 资产 ID | 716539567（ZIP）、716539564（.sha256），上传者 github-actions[bot] |
| xtcd SHA-256 | 674c5edb2965ba16bfec7674a3cea2f66bd27e9aab94d3aab46670f0b4c6c490（go1.27.3，linux/arm64，CGO_ENABLED=0，vcs.revision=91475da，vcs.modified=false） |

[Release](https://github.com/dzshzx/xiaomi17-thermal-research/releases/tag/v3.0.0)；[线上构建](https://github.com/dzshzx/xiaomi17-thermal-research/actions/runs/42191781147)。

发布走 CI 分支：主 checkout 干净时 `release.sh --dry-run` 通过（完整离线门禁与构建），之后只推送 main 与标签，资产由工作流构建上传。下载的线上 ZIP 经 `.sha256` 校验，并与本机同提交构建逐字节相同。候选阶段的草稿预发布 v3.0.0-rc.ae37b9b（从未建标签）已删除。

## 与已验收候选的关系

- 真机验收用的是第二候选 v3-dirty-acb689bb（2026-10-30 17:02 部署，ZIP `50d70634…`，xtcd `acb689bb…`）。用 4cdc653 的源码在父提交 ae37b9b 上逐字节复现了这个 ZIP 和 xtcd，4cdc653 之后 module/v3 没有改动，所以手机上验收的就是发版的运行代码。
- 正式包与候选的 441 条中只有 xtcd 不同；两份 xtcd 大小相同（2818172 字节），`go version -m` 只差 vcs.revision、vcs.time、vcs.modified 三项。

## 手机原地部署

1. 正式 ZIP、`.sha256` 与 `scripts/deploy_inplace.sh`（SHA-256 `68acc729…`，与 10-30 两次部署相同）推到 `/data/local/tmp/eta/release-v300-20261106/`，手机端 `sha256sum -c` 通过。部署前读回：守护 PID 4623（xtcd `acb689bb…`），配置 `7c75b6aa…`，boot_id d8e39ae8-9133-44f9-a899-e770a2481eeb。
2. 17:03:52 以 root 执行 `sh deploy_inplace.sh <zip> 67d235c6…`（脱离 adb 会话运行）：`backup=/data/local/tmp/eta/module-backup-20261106-170352`（440 文件，含旧 xtcd `acb689bb…`），`copied=440 bad=0`，`restarted pid=15751`，退出码 0。覆盖期间旧守护没有记日志，配置层未被撤下。
3. 读回：`ctl.sh version` 为 v3.0.0/3000；`/proc/15751/exe` 与模块目录 xtcd 都是 `674c5edb…`；只有一个守护进程；ZIP 解包后 440 个文件与模块目录逐个 cmp 一致，模块目录没有 ZIP 以外的文件；配置 `7c75b6aa…`、权限 600 root:root 不变；state 为 ARMED、layer active/nogpu-nochg（105 文件）、tj armed、dynamic_tj/hwtrip/gpu_trip 105000、trip_bad=0；启动日志 discover `missing=0`；mi_thermald PID 18954 不变；boot_id 不变。
4. 60 秒运行观察（17:05）：状态更新 33 次、最大间隔 3 秒；守护自身 CPU 44 tick（约 0.67% 单核），子进程 0，7 个线程，VmRSS 7.9 MB。数字未控制屏幕与前台活动，不代表功耗。

回退：用上面的备份目录原地回滚到候选 acb689bb；回到 shell 版只走刷 v2.0.14 正式包加重启（原因见 [release-flow.md](../../../docs/release-flow.md)「安装与回退」）。

## 2026-11-06 剩余验收

连接方式：手机的 tailnet 节点由 FlClash 内嵌，入站连接到不了 Android 本机服务；由 Eta 在手机上跑 socat 主动连到本机，本机经这条反向中转用 adb 操作（root 为 `u:r:ksu:s0`）。结束后手机执行 `setprop service.adb.tcp.port -1; stop adbd; start adbd`，本机中转与 adb 服务已关。手机侧 17:07 读回 port=-1、adbd running；该次检查按行数统计 `/proc/net/tcp6` 里的 `:15B3`，把 adbd 重启时残留的非 LISTEN 连接也算了进去（tcp6 记 1）；Eta 17:10 复核 tcp/tcp6 都没有 `:15B3`、`ss -ltn` 没有 5555 LISTEN，手机上的 socat 任务在断线时已自行退出。这类检查应只统计状态 0A（LISTEN）的行。证据在手机 `/data/local/tmp/eta/v3-accept-20261106/`，未入库；用到的三个设备脚本（只读核对、CPU 回差、芯片保护负载）同在该目录 `scripts/`。

| 项 | 结果 |
|---|---|
| 开机时台账自然缺失（清单第 14 项） | 符合：11-04 至 11-06 共 4 次开机，都先记「保留原厂充电段（充电台账不可用）」，30 秒到 13 分钟后记「模块可以接管充电」；`limit failed` 每次开机 1 条 |
| 电池保险丝自然触发 | 符合：11-05 18:38:42（50.1°C）与 19:58:39（50.3°C）同一秒先 `dynamic_tj 105000 -> 95000 (fuse)` 再换 nogpu 载荷；20:08:25 按 120 秒 re-arm 换回 |
| 无线充电 | 未验（用户不使用）；`/sys/class/power_supply/wireless` 存在，online=0、type=Wireless |
| CPU 回差（清单第 9 项） | 符合：回差 2.0°C 段 360 秒内 72/167 个样本体感低于阈值 0.1°C，未出档；回差 0 的两段一低于阈值即出档（与 v2 相同）。配置原样换回 |
| WebUI（清单第 10 项） | 符合：用户在真实页面按 8 步验收全部符合；保存后配置只多 `RUNTIME_HYST=35`、`GPU_HYST=0` 两行，权限 600，守护 conf_sha 与新文件一致；之后原样换回 |
| 芯片过热保护（清单第 6 项后半） | 真机未触发：门槛临时 106°C，Scene 性能档（两簇上限 2899200/3648000）8 线程满载 60 秒，第 14 秒到 95°C，之后稳在 99.6–101.5°C、最高 102.0°C；Prime 簇周期性 3648000→3129600，固件把芯片压在门槛以下。配置原样换回，tj_guard 回 110000；测后用户切回均衡档（17:00 读回两簇上限 2496000/3129600） |

芯片过热保护的证据因此由三部分组成：触发判定的离线单测与 v2 对拍；「阈值退回 95000」的动作路径由电池保险丝真机触发走过（10-30 注入与 11-05 两次自然触发）；真机满载确认固件把芯片稳在约 101°C。真实温度越过门槛后触发这一点没有复现，门槛不能低于芯片目标阈值，再降须连目标阈值一起改，超出本次授权。

逐项过程与读回见票 #17 评论 [issuecomment-6681024844](https://github.com/dzshzx/xiaomi17-thermal-research/issues/17#issuecomment-6681024844) 及关票评论。
