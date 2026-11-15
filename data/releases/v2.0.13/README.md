# v2.0.13 发布与安装（2026-10-08）

正式资产 `xiaomi17_charge_thermal_v2.0.13.zip`（SHA-256 `0b9a4f14c66dea7b12bc0820b981f4c71d6bf1681a1c1637f8c3e413bdb85dce`，与 GitHub Release 的 digest 相同），tag v2.0.13 → 87159a2。变更见 CHANGELOG v2.0.13。

这一版经 KernelSU 管理器安装（不是原地部署），需要重启：刷新率阈值属性在 `system.prop` 里，只在开机时加载（见 `module/v3/system.prop` 头注释）。重启后的刷新率实际效果仍未验收，记在 [safety-audit.md](../../../docs/safety-audit.md) 工程开放项第 1 项。
