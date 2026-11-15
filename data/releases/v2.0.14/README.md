# v2.0.14 发布与线上资产原子部署（2026-10-12）

正式资产 `xiaomi17_charge_thermal_v2.0.14.zip`（1760277 字节，437 文件，SHA-256 `20bf52fabcdaf7d74e1d569e07f7b62cd237170c770eaa8e2b4404c77291c193`，与 GitHub Release 的 digest 相同），tag v2.0.14 → 5f5e7e4，run.sh `f6562e70…`。变更见 CHANGELOG v2.0.14；与已验收的 overhead-f6562e70 候选（见 `data/daemon-overhead/20261012/`）只差 module.prop。从 v3 回退到 v2 用的就是这个正式包（见 [release-flow.md](../../../docs/release-flow.md)「安装与回退」）。

用户要求用线上构建产物整目录原子替换本机模块，步骤已抽象进 release-flow.md「整目录原子替换」。本次 14:03:08 执行一次 `renameat2(RENAME_EXCHANGE)`，原模块目录 inode 2861055 与暂存目录 inode 2956565 互换，只重启守护（PID 6746→28612），未重启手机，用户配置字节不变。

## 安装后读数

- 61 条连续样本覆盖 122.49 秒，状态时间戳更新间隔最大 3 秒。
- 守护 CPU 合计 23.25 秒/122.49 秒，即单核 18.98%；前台活动与频率未控制，不与候选的 11% 窗口作同条件对比。
- 17 个 CPU/GPU/NSP 降频点与 dynamic_tj 为 105000，刷新率温控属性 52；105 个原厂、105 个载荷、105 个在用配置共 315 个哈希匹配。

## 文件

- 身份与来源：`online-provenance.json`、`latest-release.json`、`ci-run.json`、`ci-excerpt.log`、`local-build.json`、`check-status.txt`。
- 原子交换：`atomic-probe.json`（普通实验目录上的交换与回退探针）、`directory-prepare-summary.json`、`directory-files.sha256`（发布目录 436 个文件）、`exchange-intent.json`、`exchange-result.json`、`atomic_deploy.py`。`atomic_deploy.py` 绑定这一次的目录、版本与哈希，不是能对新版本重跑的通用安装器。
- 运行读回：`boot-before.txt`、`restart*`、`runtime*.txt`、`runtime.tsv`、`state.*.txt`、`trips.final.txt`、`engine-v2014.log`、`validation-summary.json`、`verify-runtime.sh`。

回退副本 `/data/adb/xtc-previous-v2014-20261012-1400` 与设备上的原始部署目录都已删除，留存的记录是本目录里的文件。
