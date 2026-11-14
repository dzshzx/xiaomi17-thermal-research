# v3.0.8 发布与线上资产原地部署

页面脚本的结构改写，守护启动时补配置文件改用模块自带的默认配置，打包与发布说明改由 Go 工具生成，内容见 [CHANGELOG](../../../CHANGELOG.md) v3.0.8。用户 2026-11-14 确认发布并装到手机。手机没有重启，用户配置字节没有因部署改动。

## 正式发布身份

| 项目 | 已确认值 |
|---|---|
| 版本 | v3.0.8 / 3008 |
| 发布提交 | b81110bf29eb5c327d34ac3fce833181be1bd164 |
| annotated tag 对象 | 2d38086bf0452008fb2dd58e26ed3057e76c160f，解引用到上述发布提交 |
| GitHub CI | Release 43591120200 success；托管机 ci.yml 43590814661 success（打标签前手动触发）；推送 CI 43590804746 success（headSha 均为发布提交） |
| Release | v3.0.8，正式版（非草稿、非预发布），最新版标记在它上面，发布时间 2026-11-14 19:40:16 +08:00 |
| ZIP | xiaomi17_charge_thermal_v3.0.8.zip，2871665 字节，447 条 |
| ZIP SHA-256 | 6b2f996861f17c313259f0f0f097cd16df8d181556e11e5b6195031f9d65cc6d |
| GitHub 资产 ID | 747307026（ZIP）、747307025（.sha256） |
| xtcd SHA-256 | a6cae7b204d3d698ccc93b50fa181ded0e9d4855ada6da720cfde8297b9bf1b9（go1.27.3，vcs.revision=b81110b，vcs.modified=false） |

这一版由本机（WSL）运行 `scripts/release.sh` 发布，是打包工具换成 Go 的 `cmd/release` 之后的第一版。资产由本机构建后上传（上传者 dzshzx，11:40:14Z）；标签触发的发布工作流在托管机上按标签重新构建，日志记着 `xiaomi17_charge_thermal_v3.0.8.zip 远端: 6b2f9968…  本次构建: 6b2f9968…`，两台机器打出的包逐字节相同，工作流只更新了说明。下载的线上 ZIP 经 `.sha256` 校验，并与发布前本机 `release.sh --dry-run` 打的包逐字节相同。

## 与已验收候选的关系

页面改动在候选 `cogc-289b38f` 上于手机的真实页面复核，经过见 [safety-audit](../../../docs/safety-audit.md) 2026-11-14 一条。正式包部署后与候选逐个比对，只有 `module.prop`（版本号）与 `xtcd` 两个文件不同，页面文件逐字节相同；xtcd 的差别是正式包多了 `a866792`（配置缺失时复制模块的 config.default.conf），以及写进二进制的提交号。

## 手机原地部署

操作在手机上的 Debian 里以 root 进入 Android 一侧完成；`deploy_inplace.sh` 用到的 busybox 在 `/data/adb/ksu/bin`，执行前把它加进 PATH。

1. 线上 ZIP、`.sha256` 与 v3.0.8 标签里的 `deploy_inplace.sh`（SHA-256 `35312d15…`，与此前相同）放到 `/data/local/tmp/eta/release-v308/`，手机端 `sha256sum -c` 通过。部署前：守护 PID 23722（候选 `cogc-289b38f`），配置 `cd1ba1af…`，mi_thermald 6578，boot_id f509fe85-7974-41d1-b088-f82cb11a515d，state ARMED、layer active/nogpu-nochg。
2. 19:43:22 执行 `sh deploy_inplace.sh <zip> 6b2f9968…`：`backup=/data/local/tmp/eta/module-backup-20261114-194322`（候选 `cogc-289b38f`），`copied=446 bad=0`，`restarted pid=912`，退出码 0。
3. 读回：`ctl.sh version` 为 v3.0.8/3008；`/proc/912/exe` 与模块目录 xtcd 都是 `a6cae7b2…`；只有一个守护进程；ZIP 里除 customize.sh 外的 446 个文件与模块目录逐个 cmp 一致，模块目录没有多余文件；配置 `cd1ba1af…` 不变；mi_thermald 仍是 6578，boot_id 不变；state ARMED、layer active/nogpu-nochg、tj_target/hwtrip/gpu_trip 105000、trip_bad=0。
4. 重启后按现有配置执行：机身 32.7°C 时 CPU 封顶 `p0=3628800 p6=4608000`，GPU `cap 1200000000`，电池 31.7°C 时充电 `limit:8136`，日志记 `dynamic_tj 95000 -> 105000 (armed)`。日志里仍有 `boost: 改回 1 失败（读回 0，节点可能被设为只读）`，与部署前相同。

## 手机上的备份与正式包

2026-11-14 收尾时删除了 `/data/local/tmp/eta/` 下当天的两个模块备份：`module-backup-20261114-180839`（v3.0.7 正式包）与 `module-backup-20261114-194322`（候选 `cogc-289b38f`）；本页提到的这两个路径在手机上已不存在。删除后守护仍是 PID 912、ARMED，配置 `cd1ba1af…`，boot_id 不变。要回到旧版只能走管理器刷入 GitHub Release 上的正式包。正式包目录 `release-v307/`、`release-v308/`、虚拟屏工具的 `vd/` 与顶层的 `deploy_inplace.sh` 没有动。

## 未验

- 配置缺失时补配置的改动只有离线用例：手机上的配置文件一直在，部署没有走到这条路。
- 真实页面上这一轮只走过「取消系统按机身温度压充电」的关与开；其余保存路径的情况同 v3.0.7（见该版记录的「未验」）。
