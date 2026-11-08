# v3.0.2 发布与线上资产原地部署

充电曲线选档规则改为“每档温度是这一档管到的最高温度”（用户 2026-11-08 提出并授权提交、发 patch 版、部署）。变更内容见 [CHANGELOG](../../../CHANGELOG.md) v3.0.1/v3.0.2 两节，实现语义见 [module-v2.md](../../../docs/module-v2.md)“充电”一节。手机没有重启，用户配置字节没有改动。

## 正式发布身份

| 项目 | 已确认值 |
|---|---|
| 版本 | v3.0.2 / 3002 |
| 发布提交 | 03eace8430f5cb177d7b9f43fd42601b02489682 |
| annotated tag 对象 | 52ad61625d824d75d2c5bfe86746a89aa22ce459，解引用到上述发布提交 |
| GitHub CI | Release 42449245535 success（headSha 与标签一致）；推送 CI 42449242969 success |
| Release | v3.0.2，正式版（非草稿、非预发布），发布时间 2026-11-08 13:04:16 +08:00 |
| ZIP | xiaomi17_charge_thermal_v3.0.2.zip，2830025 字节，441 条 |
| ZIP SHA-256 | bc0df2b3e1dfdee64bb461a50eb44e55bb22767b0c809b513e9031a3d5052324 |
| GitHub 资产 ID | 722945626（ZIP）、722945627（.sha256） |
| xtcd SHA-256 | f45f2904c508c77d244bee64792e162d5ac3c5dde6bcda4c436ea83c50c0144f（go1.27.3，vcs.revision=03eace8，vcs.modified=false） |

下载的线上 ZIP 经 `.sha256` 校验，并与本机同提交 `release.sh --dry-run` 构建逐字节相同。

## v3.0.1 标签

v3.0.1 标签（对象 4fe919db，解引用 00ee829）先推送，其上的推送 CI 42449109533 与 Release 42449112471 都失败，没有生成 Release。原因：`TestUnpluggedChargeDedup` 在 root 下跳过，本机门禁以 root 运行未覆盖；它的放行用例依赖旧规则“低于首档放行”。修正提交 6c7f90d 只改该测试（放行改用没有合法档位的曲线）；修正后以非 root 用户（uid 5000）在本机跑全部 Go 测试通过。仓库规则禁止删除标签，因此 v3.0.1 保留在失败提交上，以 v3.0.2 发布。v3.0.2 与 00ee829 相比只多该测试修正、版本号与 CHANGELOG。

教训：改动会触及 root 下跳过的测试时，发布前在本机以非 root 用户另跑一次 Go 测试（`go test -c` 后 `runuser -u <普通用户>` 执行）。

## 与已验收候选的关系

同日 12:58 已原地部署候选 v3.0.0_chband（ZIP `639a1acc…`，xtcd `5e6fd20a…`，构建自工作区）。正式包与候选的 441 条中只有三项不同：module.prop（版本号）、webroot/pure.js（一行缩进）、xtcd（大小相同，`go version -m` 只差 vcs.revision、vcs.time、vcs.modified）。候选与正式版之间没有 Go 运行代码变化。

## 手机原地部署

1. 正式 ZIP 与 `.sha256` 放到 `/data/local/tmp/eta/release-v302/`，手机端 `sha256sum -c` 通过；`deploy_inplace.sh` SHA-256 `68acc729…`（与 v3.0.0 部署相同）。部署前：守护 PID 29816（候选），配置 `ff45dfb4…`，mi_thermald 18954，boot_id d8e39ae8-9133-44f9-a899-e770a2481eeb。
2. 13:04:48 执行 `sh deploy_inplace.sh <zip> bc0df2b3…`：`backup=/data/local/tmp/eta/module-backup-20261108-130448`（候选），`copied=440 bad=0`，`restarted pid=4345`，退出码 0。
3. 读回：`ctl.sh version` 为 v3.0.2/3002；`/proc/4345/exe` 与模块目录 xtcd 都是 `f45f2904…`；只有一个守护进程；ZIP 解包后 440 个运行文件与模块目录逐个 cmp 一致（customize.sh 按约定不留在运行目录）；配置 `ff45dfb4…` 不变；state ARMED、layer active/nogpu-nochg、tj armed、dynamic_tj/hwtrip/gpu_trip 105000、trip_bad=0；mi_thermald PID 与 boot_id 不变。
4. 新规则读回：用户曲线 `350:6000 410:6000 430:6000 450:5000 470:4000`。候选部署后电池 43.6–43.8°C 时 `ch_mode=limit:5000`、`ch_band=4`（≤45°C 档，旧规则为 6000）；正式版部署后电池 46.8–47.2°C 时 `limit:4000`、`ch_band=5`；台账 `effective=DEBUG_FORCE_CLIENT v=` 与之相同。

## 未验

- 真实 KernelSU 页面：已于 2026-11-08 由用户在 SukiSU 真实页面验收（充电曲线保存与读回见 [v3.0.3](../v3.0.3/README.md)“真实页面验收”）。
- 首档以下按 JEITA/过流投票钳位：离线用例覆盖；真机需电池低于首档（当前曲线 35°C）且 JEITA 投票低于曲线值时才会出现，未观察到。
