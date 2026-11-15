# v3.0.8 发布与线上资产原地部署（2026-11-14）

页面脚本结构改写、守护启动时补配置改用模块自带的默认配置、打包与发布说明改由 Go 工具 `cmd/release` 生成，变更见 CHANGELOG v3.0.8。

| 项目 | 值 |
|---|---|
| 版本 | v3.0.8 / 3008，tag v3.0.8 → b81110bf29eb5c327d34ac3fce833181be1bd164 |
| ZIP | `xiaomi17_charge_thermal_v3.0.8.zip`，2871665 字节，447 条，SHA-256 `6b2f996861f17c313259f0f0f097cd16df8d181556e11e5b6195031f9d65cc6d`（与 GitHub Release 的 digest 相同） |
| xtcd SHA-256 | `a6cae7b204d3d698ccc93b50fa181ded0e9d4855ada6da720cfde8297b9bf1b9`（go1.27.3，vcs.revision=b81110b）；部署后 `/proc/<pid>/exe` 应与它相同 |

本机（WSL）`scripts/release.sh` 构建上传，托管机按标签重建逐字节相同。经手机 Debian 进 Android 一侧用 `deploy_inplace.sh` 原地部署，未重启手机，用户配置字节不变。部署前后的模块备份已从手机删除，回到旧版只能用管理器刷 GitHub Release 上的正式包。

## 与已验收候选的关系

页面改动在候选 `cogc-289b38f` 上于手机的真实页面复核。正式包部署后与候选逐个比对，只有 `module.prop`（版本号）与 `xtcd` 不同，页面文件逐字节相同；xtcd 的差别是正式包多了 `a866792`（配置缺失时复制模块的 config.default.conf），以及写进二进制的提交号。

## 未验

- 配置缺失时补配置的改动只有离线用例：手机上的配置文件一直在，部署没有走到这条路。
- 真实页面上这一轮只走过「取消系统按机身温度压充电」的关与开；其余保存路径同 v3.0.7（见该版记录的「未验」）。
