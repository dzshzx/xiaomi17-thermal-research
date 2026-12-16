# xiaomi17-thermal-research 开发指南

## 文档与校验
- 版本看 `vX.Y.Z` tag（`module/v3/module.prop` 占位 `v0.0.0-dev`）；新文档登记 `docs/README.md`。
- 见 `docs/`：`module.md`、`safety-audit.md`、`lmh-mechanism.md`、`release-flow.md`（设备与发版）。
- 源码 `module/v3/AGENTS.md`；脚本 `scripts/README.md`；校验 `bash scripts/check.sh`（禁增 Python）。

## 硬性约束
- 动态发现：cdev/传感器按 `type`，votable `/dev/*/*/business-votable/curr_max`（`guard.sh` 拦）。
- 单位：CPU `kHz`、GPU `Hz`、`thermal_zone/temp` `m°C`、电池/CP tdie `0.1°C`。
- 共享节点：标定用 `freq_table.conf`/`gpu_freq_table.conf`；释放后不断言具体值，只断言不写回。
- 限流恢复：判限流读 `force_active`/`force_val`/`effective`；`scaling_min/max_freq` 改前捕获。
- 防误杀：测 `ctl.sh`/`xtcd` 设 `XTC_DATA`，调 `ctl.sh` 另设 `XTC_MODDIR`（防误杀真守护）。

## 授权与交付
- 清场、写硬件参数、施加负载、开固件日志与 trace 须分别说明并获维护者授权。
- 交付：隔离验证→候选 ZIP（`--suffix`）→刷入/`scripts/deploy_inplace.sh`；WebUI 验保存。
- 发版（须确认）：`gh workflow run release.yml --ref master -f bump=patch`。
