# v3.0.3 发布与线上资产原地部署

CPU、GPU 曲线选档改为与充电曲线（v3.0.2）相同的“每档温度是这一档管到的最高温度”（用户 2026-11-08 提出，确认提交、发 patch 版并部署）。变更内容见 [CHANGELOG](../../../CHANGELOG.md) v3.0.3，实现语义见 [module-v2.md](../../../docs/module-v2.md)“曲线语义”与 GPU 一节。手机没有重启，用户配置字节没有改动。

## 正式发布身份

| 项目 | 已确认值 |
|---|---|
| 版本 | v3.0.3 / 3003 |
| 发布提交 | 637db6798c95fc4625ea41792d579e1ab32d44c8 |
| annotated tag 对象 | 4ad61fbe5bc867de761aa1a5cfe6b4749d2a1f91，解引用到上述发布提交 |
| GitHub CI | Release 42450817074 success；推送 CI 42450813259 success（headSha 均为发布提交） |
| Release | v3.0.3，正式版（非草稿、非预发布），发布时间 2026-11-08 13:27:54 +08:00 |
| ZIP | xiaomi17_charge_thermal_v3.0.3.zip，2830602 字节，441 条 |
| ZIP SHA-256 | 0c26ff532b9b3c0100566a88714f4c6c652ddaf2187b572e542abf000fa5769d |
| GitHub 资产 ID | 722995815（ZIP）、722995814（.sha256） |
| xtcd SHA-256 | 8665bd6758afdc3c1e50cf020568056aa553ee144809da9d6c0ed1927dd8f04a（go1.27.3，vcs.revision=637db67，vcs.modified=false） |

下载的线上 ZIP 经 `.sha256` 校验，并与本机同提交 `release.sh --dry-run` 构建逐字节相同。打标签前在本机以非 root 用户（uid 5000）跑全部 Go 测试通过（v3.0.1 教训）。

## 与已验收候选的关系

同日 13:19 已原地部署候选 v3.0.2_upper（ZIP `a0f50afd…`，xtcd `8fb6b8f7…`，构建自工作区）。正式包与候选的 441 条中只有 module.prop（版本号）与 xtcd 不同；两份 xtcd 大小相同（2883708 字节），`go version -m` 只差 vcs.revision、vcs.time、vcs.modified。

## 手机原地部署

1. 正式 ZIP 与 `.sha256` 放到 `/data/local/tmp/eta/release-v303/`，手机端 `sha256sum -c` 通过；`deploy_inplace.sh` SHA-256 `68acc729…`。部署前：守护 PID 7912（候选），配置 `b2b59075…`，mi_thermald 18954，boot_id d8e39ae8-9133-44f9-a899-e770a2481eeb。
2. 13:28:22 执行 `sh deploy_inplace.sh <zip> 0c26ff53…`：`backup=/data/local/tmp/eta/module-backup-20261108-132822`（候选），`copied=440 bad=0`，`restarted pid=25555`，退出码 0。
3. 读回：`ctl.sh version` 为 v3.0.3/3003；`/proc/25555/exe` 与模块目录 xtcd 都是 `8665bd67…`；只有一个守护进程；ZIP 解包后 440 个运行文件与模块目录逐个 cmp 一致（customize.sh 按约定不在运行目录），无多余文件；配置 `b2b59075…` 不变；state ARMED、layer active/nogpu-nochg、tj armed、dynamic_tj/hwtrip/gpu_trip 105000、trip_bad=0；mi_thermald PID 与 boot_id 不变。
4. 新规则读回：机身 38.3°C，用户 CPU 曲线首档 `500:3628800/4608000`、GPU 曲线首档 `480:1200000000`，均按首档执行：`rt_desc=p0:3628800 p6:4608000`、`gpu_desc=cap 1200000000(s0)`，两簇与 GPU 冷却设备 state 均为 0（满频），`rt_hyst_th=500`、`gpu_hyst_th=480`。

用户配置 `b2b59075…` 于 13:09:36 写入（v3.0.2 部署之后，守护同秒记 `config reloaded`），充电曲线改为六档；写入方式未确认，不当作真实页面验收证据。

## 真实页面验收（2026-11-08）

用户在 SukiSU 真实模块页面完成 v3.0.2、v3.0.3 两次 WebUI 改动的验收，并告知“已验收”。设备读回：

- 13:09:36 充电曲线改为六档 `360:9000 390:8000 410:7000 430:6000 450:5000 470:4000`，守护同秒 `config reloaded`；用户确认为页面保存。
- 13:31:39 CPU 曲线改为 `440:3628800/4608000 460:3513600/4512000 480:3398400/4396800 590:3302400/4339200`，配置 `58297a70…`，权限 600 root；守护 13:31:41 `config reloaded`，state `conf_sha` 与文件一致；`rt_hyst_th=440`（机身 37.6°C 落在新首档 ≤44°C），`rt_desc=p0:3628800 p6:4608000`。
- 守护 PID 25555、mi_thermald 18954、dynamic_tj 105000、trip_bad=0 不变。

## 未验

- CPU/GPU 升档、降温缓冲在真机温度跨档时的切换：离线用例覆盖，验收时机身温度只在首档。
- 充电首档以下按 JEITA/过流投票钳位：离线用例覆盖，真机未出现。
