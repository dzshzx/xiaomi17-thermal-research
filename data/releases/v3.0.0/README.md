# v3.0.0 发布与线上资产原地部署（2026-11-06）

Go 守护 `xtcd` 的首个正式版（票 #17，方案与用户决定见 [daemon-v3.md](../../../docs/daemon-v3.md)）。正式资产 `xiaomi17_charge_thermal_v3.0.0.zip`（2829068 字节，441 条，SHA-256 `67d235c6d51e2aa74ccb621f2103deffd762ecaf84aa6c5554bc46c6447c5e62`，与 GitHub Release 的 digest 相同），tag v3.0.0 → 91475da；GitHub 工作流构建，原地部署，未重启手机。验收结果见 [safety-audit.md](../../../docs/safety-audit.md)「v3.0.0发布验收」，逐项过程见票 #17 评论。

## 与已验收候选的关系

- 真机验收用的是候选 v3-dirty-acb689bb（2026-10-30 部署，ZIP `50d70634…`，xtcd `acb689bb…`）。用 4cdc653 的源码在父提交 ae37b9b 上逐字节复现了这个 ZIP 和 xtcd，4cdc653 之后 module/v3 没有改动，所以手机上验收的就是发版的运行代码。
- 正式包与候选的 441 条中只有 xtcd 不同；两份 xtcd 大小相同（2818172 字节），`go version -m` 只差 vcs.revision、vcs.time、vcs.modified 三项。
