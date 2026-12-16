# 充电受控实验（A / D / E）的结论

三组实验都在用户在场看护、可随时断电的条件下进行，唯一系统写入是运行时开关 `wired_thermal_remove` 的 1 → 0 往返。历史实验中的写入命令不是日常使用建议。各组的时间线、读数与条件见 `experiments/expA/EXP_A_RESULT.md`、`experiments/expD/EXP_D_RESULT.md`、`experiments/expE/EXP_E_RESULT.md`；工具登记见 [scripts/README.md](../scripts/README.md)。

## 结论

- A（灭屏快充置位）：remove=1 撤销 10 路热控投票，策略照常发升档请求但限流被抑制（`en=0`）；JEITA 仍在 44–45°C 动态降额（curr_max 10.17→8.14A）。
- D（6 进程负载 + 快充）：系统自身在重载下也容忍 die 瞬触约 84.5°C，模块 die 保险丝默认 85°C 合理。
- E（8 进程负载 + 亮屏）：`remove=1` 对亮屏档同样解除（全程 Awake 维持 5–6A）；高 SOC 时充电目标电流更低，die 在约 80°C 热平衡，电池线先触发。
- 跨实验：低 SOC / 重载时 die 先行；高 SOC 时电池先行。85°C 的 die 保险丝覆盖最坏情况，常规快充（die 峰值 77°C）不会误触。

## 做充电实验的红线与回滚

- 红线：电池 ≥45°C、CP die ≥65/85°C（按实验设定）、接口 ≥48°C、充电异常 → 立即还原并停止。
- 回滚：写 0（立即）→ 重启（开关 A 天然归零）→ 卸载模块。
- 负载加快充会把 CP die 推到系统自身容限边缘（约 85°C），手机上有重要数据未备份时不复现。
- 收尾核对：dmesg 的 `set wired thermal remove: 1/0`、CSV 里的电流/温度、votable 快照里的 `en` 状态三样对齐；确认 node=0、投票 `en=1`、无残留负载进程、`tracing_on=0`（如有用 kprobe）。

## 数据位置

D/E 的采样 CSV 也落在 `experiments/expA/` 目录（`expA_20261004_211558.*` 对应 D，`expA_20261004_214108.*` 对应 E），按文件名时刻对应；区域采样在 `experiments/expD/expD_zones.csv`、`experiments/expE/expE_zones.csv`，采样脚本在 `experiments/expD/expD_zones.sh`、`experiments/expE/expE_orchestrator.sh`。`votable_*.tar.gz` 是投票台账快照（`tar -xzf` 解出同名目录）。
