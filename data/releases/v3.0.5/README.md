# v3.0.5 发布与线上资产原地部署

守护与 WebUI 的函数拆分（功能不变）加一处升级路径变更，内容见 [CHANGELOG](../../../CHANGELOG.md) v3.0.4、v3.0.5。用户 2026-11-12 确认页面验收通过、升一个 patch 版本并发布部署。手机没有重启，用户配置字节没有因部署改动。

## 正式发布身份

| 项目 | 已确认值 |
|---|---|
| 版本 | v3.0.5 / 3005 |
| 发布提交 | 8c7a3d505e0dc90e61ed5c2ce30969776ee83855 |
| annotated tag 对象 | 7514c89844be762dcfed6bf9a98caffbcf6ab6df，解引用到上述发布提交 |
| GitHub CI | Release 43134544857 success；推送 CI 43134336092 success（headSha 均为发布提交；这次推送 CI 跑在 GitHub 托管机 ubuntu-latest 上） |
| Release | v3.0.5，正式版（非草稿、非预发布），发布时间 2026-11-12 09:28:01 +08:00 |
| ZIP | xiaomi17_charge_thermal_v3.0.5.zip，2833618 字节，441 条 |
| ZIP SHA-256 | 66305d0e40fdd1e2cbc22fef67c2c12db97ac10c7fa648b82d25e4ea6d667daa |
| GitHub 资产 ID | 737592178（ZIP）、737592179（.sha256） |
| xtcd SHA-256 | 66203ff3d00ca64833a5f46097635621b08e8e60996e2219dad46b617ac334be（go1.27.3，vcs.revision=8c7a3d5，vcs.modified=false） |

下载的线上 ZIP 经 `.sha256` 校验，并与本机同提交 `release.sh --dry-run` 构建逐字节相同。

## v3.0.4 标签未发布

v3.0.4 的标签（tag 对象 f30ea76879b4add4c4d5f4b16a0b70ce6699799e，提交 6bf1a8fae987b81fe767831802e20e50041207a7）推送后，Release 工作流 43130930687 在“仓库守卫检查”失败，没有生成 Release：`scripts/lint.sh` 的 ruff check 报 39 条 EXE001（脚本带 shebang 但模式是 100644）。

ruff 的 EXE001、EXE002 在 WSL 上不执行。本机与推送 CI 的 runner 都在 WSL 上，同一提交的本机检查、空缓存重跑与推送 CI 43129973595 都通过；Release 工作流跑在 GitHub 托管机上才报出。把内核版本串换成非 WSL 的值、关掉 ruff 缓存后，本机复现出的 39 条与线上日志逐条相同。

修复在提交 e64863f、9bf7c93（39 个脚本补可执行位）与 1654bf6（`lint.sh` 加一步各平台结果相同的自查）。打 v3.0.5 标签前，修复提交与发布提交各在 GitHub 托管机上跑过一次完整的 `verify.sh`（ci.yml 运行 43132399072、43134336092，均成功）。仓库规则不允许删除标签，v3.0.4 标签留在远端。

## 与已验收候选的关系

08:24 已原地部署候选 v3.0.3_a6ccfc4（ZIP `a0730f31…`，xtcd `33f6052e…`，构建自页面拆分分支的提交 a6ccfc4，版本号仍是 v3.0.3/3003），用户在这份候选上做的页面验收。

部署正式包前在手机上把正式 ZIP 解到临时目录，与当时的模块目录逐文件比对：441 条中只有 module.prop（版本号）与 xtcd 不同（customize.sh 按约定不在运行目录）。两份 xtcd 大小相同（2883708 字节），`go version -m` 只差 vcs.revision、vcs.time。提交 a6ccfc4 到发布提交之间 `module/v3/` 只有 module.prop 的两行版本号不同。

## 手机原地部署

操作经本机 adb（反向中转，root）完成。

1. 正式 ZIP 与 `.sha256` 放到 `/data/local/tmp/eta/release-v305/`，手机端 `sha256sum -c` 通过；`deploy_inplace.sh` SHA-256 `35312d15…`。部署前：守护 PID 23680（候选），配置 `cd1ba1af…`，mi_thermald 15841，boot_id f509fe85-7974-41d1-b088-f82cb11a515d。
2. 09:29:46 执行 `sh deploy_inplace.sh <zip> 66305d0e…`：`backup=/data/local/tmp/eta/module-backup-20261112-092946`（候选），`copied=440 bad=0`，`restarted pid=11617`，退出码 0。
3. 读回：`ctl.sh version` 为 v3.0.5/3005；`/proc/11617/exe` 与模块目录 xtcd 都是 `66203ff3…`；只有一个守护进程；ZIP 解包后 440 个运行文件与模块目录逐个 cmp 一致，无多余文件；配置 `cd1ba1af…` 不变；state ARMED、layer active/nogpu-nochg、tj armed、hwtrip/gpu_trip 105000、trip_bad=0，日志记 `dynamic_tj 95000 -> 105000 (armed)`；mi_thermald PID 与 boot_id 不变。
4. 重启后按现有配置执行：机身 43.2°C 时 CPU 封顶 `p0=3513600 p6=4512000`（第 2 档），GPU `cap 1200000000`（第 1 档），电池 42.4°C 时充电 `limit:9000`。

候选部署（08:24:19，`backup=/data/local/tmp/eta/module-backup-20261112-082419` 为 v3.0.3 正式版，`copied=440 bad=0`，`restarted pid=23680`）前后 state 各键相同，只有读数与 `trip_fixes` 计数变化。

日志里的 `boost: 改回 1 失败（读回 0，节点可能被设为只读）` 在 11-09、11-10 的 v3.0.3 运行中已有，部署前后 `boost_enable=1 boost=0` 相同，不是这次带来的。

## 真实页面验收（2026-11-12）

用户在候选部署后于真实模块页面验收，并告知“页面没问题”。验收清单：表盘、卡片、曲线图与温度条的显示；三种档位面板的打开、滑块标签与“跟随”“交给系统”的禁用；保护或芯片面板改值保存后生效；保存未返回时切换面板不被关闭。

设备读回：守护在 08:44:23、08:44:37 两次记 `config reloaded`，配置哈希由 `a82ff9aa…` 变为 `cd1ba1af…`，与页面保存相符；写入方式没有另行确认。

## 设备端脚本

同一轮里 17 个设备端脚本按 shellcheck 整理（提交 9a0d1cc、a67bca9、8423be4、40d090a），在手机 `/system/bin/sh` 下的新旧对比见提交 2ccb10c 的说明：新旧 34 个文件语法通过；7 个只读观察脚本新旧各跑一遍，表头、字段数、行数、关键值、错误输出与退出码一致。

## 未验

- 守护拆分后的充电步进、芯片保险、配置层回滚等分支在真机上没有专门触发：离线用例与拆分前后的改错对照覆盖，真机只观察到常态下的充电限流切换与 CPU 第 2 档封顶。
- 会开 trace、施加负载或写硬件参数的设备端脚本（lmh_step、lmh_matrix、trip_guard_observe、cdef_map、hold_study、gpu_load、hotwatch 的主流程，load_cpu 的启动分支，trip_kprobe 的 start/stop）只做了语法检查。
