# v3.0.6 发布与线上资产原地部署

两句 ctl 报错的用词由「键」改为「配置项」，另有文档与代码注释的用词调整，内容见 [CHANGELOG](../../../CHANGELOG.md) v3.0.6。用户 2026-11-12 确认发布，并确认原地部署到手机。手机没有重启，用户配置字节没有因部署改动。

## 正式发布身份

| 项目 | 已确认值 |
|---|---|
| 版本 | v3.0.6 / 3006 |
| 发布提交 | 6c9ee3c2281fe362aeba94f1ff783306c19c5570 |
| annotated tag 对象 | 0d1d2ea6e4d07e577c441056cfdf1319e9397204，解引用到上述发布提交 |
| GitHub CI | Release 43164891636 success；托管机 ci.yml 43164460119 success（打标签前手动触发）；推送 CI 43164438462 success（headSha 均为发布提交） |
| Release | v3.0.6，正式版（非草稿、非预发布），发布时间 2026-11-12 13:59:51 +08:00 |
| ZIP | xiaomi17_charge_thermal_v3.0.6.zip，2833571 字节，441 条 |
| ZIP SHA-256 | b649cfdda0836e5c9c074f983d65f778d61e337fbbc57570d5ff102be4c0a52b |
| GitHub 资产 ID | 738277419（ZIP）、738277421（.sha256） |
| xtcd SHA-256 | b4fa840adc5e99cf0153ec4a192a6beffd31e27335419bce55e4b426eb3c22ba（go1.27.3，vcs.revision=6c9ee3c，vcs.modified=false） |

下载的线上 ZIP 经 `.sha256` 校验，并与本机同提交 `release.sh --dry-run` 构建逐字节相同。

## 与 v3.0.5 的差异

`module/v3/` 在 v3.0.5 与 v3.0.6 两个标签之间，除注释与测试外只有三行不同，都是报错文字：

- `internal/conf/check.go`、`internal/ctl/ctl.go`：「键名只能是大写字母、数字和下划线」改为「配置项名只能是大写字母、数字和下划线」。
- `internal/ctl/conffile.go`：「重复的键 X」改为「重复的配置项 X」。

`webroot/app.js`、`webroot/pure.js` 各有一行注释不同。部署前在手机上把正式 ZIP 解到临时目录，与当时的模块目录逐文件比对：440 个运行文件中只有 module.prop、xtcd、webroot/app.js、webroot/pure.js 四个不同，模块目录里没有 ZIP 之外的文件。

这一版没有做候选验收。

## 手机原地部署

操作经本机 SSH 登录手机上的 Debian，再以 root 进入 Android 一侧完成；`deploy_inplace.sh` 用到的 busybox 在 `/data/adb/ksu/bin`，执行前把它加进 PATH。

1. 正式 ZIP、`.sha256` 与 `deploy_inplace.sh`（SHA-256 `35312d15…`，与 v3.0.5 部署时相同）放到 `/data/local/tmp/eta/release-v306/`，手机端 `sha256sum -c` 通过。部署前：守护 PID 11617（v3.0.5），配置 `cd1ba1af…`，mi_thermald 15841，boot_id f509fe85-7974-41d1-b088-f82cb11a515d，state ARMED、layer active/nogpu-nochg。
2. 14:01:52 执行 `sh deploy_inplace.sh <zip> b649cfdd…`：`backup=/data/local/tmp/eta/module-backup-20261112-140152`（v3.0.5 正式版），`copied=440 bad=0`，`restarted pid=26871`，退出码 0。
3. 读回：`ctl.sh version` 为 v3.0.6/3006；`/proc/26871/exe` 与模块目录 xtcd 都是 `b4fa840a…`；只有一个守护进程；ZIP 解包后 440 个运行文件与模块目录逐个 cmp 一致，无多余文件；配置 `cd1ba1af…` 不变；state ARMED、layer active/nogpu-nochg、tj_target 105000、hwtrip/gpu_trip 105000、trip_bad=0，日志记 `dynamic_tj 95000 -> 105000 (armed)`；mi_thermald PID 与 boot_id 不变。
4. 重启后按现有配置执行：机身 42.6°C 时 CPU 封顶 `p0=3628800 p6=4608000`，GPU `cap 1200000000`，电池 42.5°C 时充电 `limit:9000`。
5. 新文案：`sh ctl.sh set "fuse x" 1` 输出「配置项名只能是大写字母、数字和下划线」，命令被拒绝，配置哈希不变。

## 未验

- 「重复的配置项 X」这句报错没有在真机上触发（要先把配置文件写成同一项出现两次），只有离线用例。
- 页面没有重新验收：两个页面脚本只有注释不同。
