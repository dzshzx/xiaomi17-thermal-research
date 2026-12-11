# xiaomi17-thermal-research 开发指南

## 文档与版本入口
- 当前版本以最新 `vX.Y.Z` tag 为准（`module/v3/module.prop` 保持占位 `v0.0.0-dev`）。导航见 `README.md` 与 `docs/README.md`（新增文档须登记）。
- 主参考文档：模块行为 `docs/module.md`、验收与遗留问题 `docs/safety-audit.md`、LMH 研究 `docs/lmh-mechanism.md`、发版流程 `docs/release-flow.md`、交付源码架构 `module/v3/AGENTS.md`。新增脚本先登记到 `scripts/README.md`。
- 带「当前结论速览」的研究文档先读速览；带日期的历史段落不作为当前行为依据。

## 检查与测试
- **合入前检查**：`bash scripts/check.sh`（函数复杂度超限必须拆分，不接受任何豁免，上限见 `scripts/gatelib.sh`）。
- **本地测试**：`cd module/v3/daemon && go test ./...`、`cd tools && go test -count=1 ./...`。仓内不新增 Python，仅保留 `scripts/python-allowlist.txt` 中的冻结脚本。

## 硬性约束
- **设备节点动态发现**：cdev 与传感器按 `type` 匹配，充电 votable 用 `/dev/*/*/business-votable/curr_max`；禁止写死编号或混淆目录名（`guard.sh` 拦截）。
- **单位统一**：CPU 频率为 `kHz`，GPU 频率为 `Hz`，`thermal_zone/temp` 为 `m°C`，电池温度与 CP tdie 为 `0.1°C`。
- **共享节点与观测**：标定表以 `freq_table.conf`、`gpu_freq_table.conf` 为源；共享节点释放后可能被 `mi_thermald` 改写，测试只断言模块不再写回，不断言释放后的具体值。判断限流须读 `force_active`/`force_val`/`effective`；`scaling_min/max_freq` 的恢复目标须在整组写入前捕获。
- **防误杀真实守护**：测试调用 `ctl.sh`/`xtcd` 必须显式设置 `XTC_DATA`，调用 `ctl.sh` 还须设置 `XTC_MODDIR` 指向测试副本（手机 Debian 与 Android 共用 `/proc`，默认路径会杀掉手机上运行的真实守护且无法拉起）。

## 两端开发与设备路径
- **手机 Debian**（`/data/local/zeta/debian/rootfs`）：进 Android root 用 `sudo nsenter -t 1 -m -r -w -- /system/bin/sh -c '<命令>'`；`/workspace` 与 Android `/data/local/tmp/eta` 为同一目录。负责采集、原地部署与硬件实验。
- **本机 WSL**：负责离线开发、测试与构建候选包；操作手机见 home-repo `agent-instructions/phone.md`。开工前先 `git fetch` 核对 `origin/master`，与本地有分歧时先汇报并保留对方提交。
- **常用路径**：模块 `/data/adb/modules/xiaomi17_charge_thermal`，配置 `/data/adb/xiaomi_charge_thermal/config.conf`，查状态 `sh <模块目录>/ctl.sh status`。Root 下读取应用数据须从 `/data_mirror/data_ce/null/0/` 只读复制。设备上的原始固件副本（`/data/local/tmp/eta/`、`/data/local/tmp/thermal_work/lmh-mechanism/firmware/`）是离线回放输入，勿删。

## 执行与发版边界
- 清场、写入硬件参数、施加负载、开启固件日志与 trace 观测须分别说明并获得维护者授权。
- 交付顺序：隔离验证 → 候选 ZIP（`--suffix` 带改动哈希）→ 维护者刷入或按要求原地部署（`scripts/deploy_inplace.sh`，见 `docs/release-flow.md`）。WebUI 改动须在真机验收保存链路。
- **发版**（维护者确认后在本机执行）：`gh workflow run release.yml --ref master -f bump=patch`（本机 runner 不在线时加 `-f hosted_gate=true`；升 `minor`/`major` 须确认，详见 `docs/release-flow.md`）。更新当下状态摘要时同步更新 `README.md` 与 `docs/README.md`。
