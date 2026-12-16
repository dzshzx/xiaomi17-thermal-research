# Xiaomi 17（pudding）温控研究

Xiaomi 17 充电与 CPU/GPU 温控机制研究，及可配置、可回退的 KernelSU 模块。
基准设备：SM8850/canoe，内核 6.12.69，系统 OS4.0.6.0.XPCCNXM。

## 安装与使用
- 正式包以 GitHub Releases 为准（`module/v3/module.prop` 占位），KernelSU 刷入 ZIP。
- 设备路径、候选包、安装与回退见 [release-flow.md](docs/release-flow.md)。
- 行为与默认配置见 [module.md](docs/module.md) 与 `module/v3/config.default.conf`。
- 守护方案见 [daemon-v3.md](docs/daemon-v3.md)；WebUI 见 [webui.md](docs/webui.md)。
- 验收与开放项见 [safety-audit.md](docs/safety-audit.md)。
- 源码在 `module/v3/`（守护 `module/v3/daemon/`），离线检查跑 `bash scripts/check.sh`。

## 文档与归档
- [文档索引](docs/README.md)：模块、ROM 策略、充电与社区对照的完整导航。
- [LMH 机制](docs/lmh-mechanism.md)：PDP/SCMI、PLM、DVFS 窗口与 dynTj 研究。
- [受控实验](docs/experiments.md)：A/D/E 充电实验结论与红线。
- [脚本索引](scripts/README.md)：检查、标定、采集与离线工具。
- [数据说明](data/README.md)：原始样本与归档来源（另见 [MANIFEST.md](MANIFEST.md)）。

## 约束与风险
- 曲线仅为请求上限，受 QoS、固件与硬件限制；保护须分别验证，软件保险丝非安全保证。
- 节点重启回内核默认，启用时按保留配置重施；历史实验写入命令非日常建议。
