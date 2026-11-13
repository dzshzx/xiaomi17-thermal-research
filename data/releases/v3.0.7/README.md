# v3.0.7 发布与线上资产原地部署

WebUI 重写（ColorOS 风格，四页并为三页，无障碍节点，文案理顺）与两个页面自动化工具，内容见 [CHANGELOG](../../../CHANGELOG.md) v3.0.7。用户 2026-11-13 确认推送与发布，随后确认把正式包原地部署到手机。手机没有重启，用户配置字节没有因部署改动。

## 正式发布身份

| 项目 | 已确认值 |
|---|---|
| 版本 | v3.0.7 / 3007 |
| 发布提交 | eefb0ee5949bafc4a76ae019f1f1b8a534196e1d |
| annotated tag 对象 | 5c3f242f0a341b491294c011698ae2205c678616，解引用到上述发布提交 |
| GitHub CI | Release 43408674059 success；托管机 ci.yml 43408380503 success（打标签前手动触发）；推送 CI 43408380143 success（headSha 均为发布提交） |
| Release | v3.0.7，正式版（非草稿、非预发布），最新版标记在它上面，发布时间 2026-11-13 18:23:18 +08:00 |
| ZIP | xiaomi17_charge_thermal_v3.0.7.zip，2852965 字节，447 条 |
| ZIP SHA-256 | e64ba0b3c469baacc15c68b7dbe78b3acc7582e8cd2bea68352d5a088eb19549 |
| GitHub 资产 ID | 743215179（ZIP）、743215177（.sha256） |
| xtcd SHA-256 | 6598e18a6713ab62a471ee0e9bab23076cc774367b968ebf20ba1fee05389548（go1.27.3，vcs.revision=eefb0ee，vcs.modified=false） |

这一版由本机（手机上的 Debian）运行 `scripts/release.sh` 发布：资产是本机构建后上传的（上传者 dzshzx，10:23:16Z），随后标签触发的发布工作流在托管机上重新构建，日志里记着比对结果：`xiaomi17_charge_thermal_v3.0.7.zip 远端: e64ba0b3…  本次构建: e64ba0b3…`（10:24:39Z），两边构建一致，工作流只更新了说明。下载的线上 ZIP 经 `.sha256` 校验，并与本机同提交构建逐字节相同。发布前先在本机把 v3.0.6 标签重新构建了一遍，得到的 ZIP 与当时的线上资产 `b649cfdd…` 相同，确认这台机器的构建可以复现托管机的结果。

## 与已验收候选的关系

候选 `xiaomi17_charge_thermal_v3.0.6_webui-coui-b5fb243.zip`（SHA-256 `c2f8d548fb58650b1de6047a1446f3a130631ee1285f537c0a2ade2fd5b0be7f`）2026-11-13 18:07 经用户确认原地部署到手机（`backup=/data/local/tmp/eta/module-backup-20261113-180755`，`copied=446 bad=0`，守护 PID 10698，xtcd `882aaf9f…`），随后在带状态栏的后台虚拟屏上复核，范围与未覆盖项记在 CHANGELOG v3.0.7 的「验证」一节。

正式 ZIP 与这个候选逐条比对：两边都是 447 条，文件集合相同，只有 `module.prop`（版本号）与 `xtcd` 两个文件不同。`git diff b5fb243 v3.0.7 -- module/v3` 只有 `module.prop` 一个文件，xtcd 的差别来自写进二进制的提交号。

## 手机原地部署

操作在手机上的 Debian 里以 root 进入 Android 一侧完成；`deploy_inplace.sh` 用到的 busybox 在 `/data/adb/ksu/bin`，执行前把它加进 PATH。

1. 从 Release 下载的 ZIP、`.sha256` 与 `deploy_inplace.sh`（SHA-256 `35312d15…`，与 v3.0.6 部署时相同）放到 `/data/local/tmp/eta/release-v307/`，手机端 `sha256sum -c` 通过。部署前：守护 PID 10698（候选 `b5fb243`），配置 `cd1ba1af…`，mi_thermald 28841，boot_id f509fe85-7974-41d1-b088-f82cb11a515d，state ARMED、layer active/nogpu-nochg。
2. 18:31:45 执行 `sh deploy_inplace.sh <zip> e64ba0b3…`：`backup=/data/local/tmp/eta/module-backup-20261113-183145`（候选 `b5fb243`），`copied=446 bad=0`，`restarted pid=2161`，退出码 0。
3. 读回：`ctl.sh version` 为 v3.0.7/3007；`/proc/2161/exe` 与模块目录 xtcd 都是 `6598e18a…`；只有一个守护进程；ZIP 解包后 446 个运行文件与模块目录逐个 cmp 一致，无多余文件；配置 `cd1ba1af…` 不变；mi_thermald 仍是 28841；state ARMED、layer active/nogpu-nochg、tj_target 105000、hwtrip/gpu_trip 105000、trip_bad=0，日志记 `dynamic_tj 95000 -> 105000 (armed)`。
4. 重启后按现有配置执行：机身 33.6°C 时 CPU 封顶 `p0=3628800 p6=4608000`，GPU `cap 1200000000`，电池 32.9°C 时充电 `limit:8136`。日志里仍有 `boost: 改回 1 失败（读回 0，节点可能被设为只读）`，与部署前相同。

## 候选阶段的两次配置改动（都已恢复）

- 18:02:22 试后台虚拟屏工具时，一次点偏的触摸关掉了「CPU 上限」（`RUNTIME_ENABLE=0`），18:05:43 经页面改回；期间 CPU 上限没有生效。
- 复核保存链路时页面把缺省的 `GPU_HYST=20` 写进了配置；助手确认只多这一行后直接从配置文件里去掉（没有事先问用户，事后已报告），哈希回到 `cd1ba1af…`。

## 未验

- 正式包部署后页面没有重新验收：与候选相比页面文件逐字节相同。
- 预设、添加与删除档位、降温缓冲、过热交还的保存只在离线模拟页上走过；真实页面上走过的保存是开关、充电曲线一档、CPU 与 GPU 曲线各一档、电池与芯片保护的对话框。
- 虚拟屏上底部手势条不占位、状态栏图标是浅色，这两处的观感只能在用户自己的屏幕上看；用户本人还没有回报在自己屏幕上的确认。
- 真实页面上有一次对话框里的点击没有生效（GPU 档位没改回），之后 `webui_agent.py` 的点击改为等位置稳定，同一串操作重做三次都生效；原因没有直接证实。

## 手机上的备份与候选包（已删除）

2026-11-13 部署正式包后，按用户的要求删除了 `/data/local/tmp/eta/` 下当天的五个模块备份（`module-backup-20261113-164507`、`-165221`、`-171014`、`-180755`、`-183145`）与候选包 `cand.zip`；本页与 CHANGELOG 里提到的这些路径在手机上已不存在。删除后守护仍是 PID 2161、ARMED，配置 `cd1ba1af…`。要回到旧版只能走管理器刷入 GitHub Release 上的正式包。正式包目录 `release-v307/`、虚拟屏工具的 `vd/` 与顶层的 `deploy_inplace.sh` 没有动。

