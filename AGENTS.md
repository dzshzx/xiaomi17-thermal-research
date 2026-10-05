# AGENTS.md

面向在此仓库工作的 AI 会话。目标：让下一次会话从**一个现役答案**开始，而不是重新摸索。

## 这是什么

Xiaomi 17（pudding）的温控研究：充电温控 + 日常 CPU/GPU 降频的机制分析、受控实验，
以及一个可回滚的 KernelSU 模块。

## 怎么开始

1. 读 `README.md` 取结论摘要；读 `docs/README.md` 取文档索引与状态标注。
2. 多层文档（顶部有「当前结论速览」的）**只看速览**；正文是推理留档，可能含已被取代的结论。
3. 改模块前读 `docs/module-v2.md`；发布前读 `docs/release-flow.md`。

## 技术栈与运行环境

- 模块：KernelSU（sh）；设备端 `/data/adb/modules/xiaomi17_charge_thermal`，
  配置 `/data/adb/xiaomi_charge_thermal/config.conf`（守护每 2s 热重载）。
- 研究脚本：Python + shell（`scripts/`）；分析产物归档在 `data/`、`references/`。
- 仓库副本在 Debian 环境 `/workspace/repos/xiaomi17-thermal-research`；
  设备文件经 `/workspace/mounts/data/...` 互见。

## 目录约定

- `module/v2/` 是**当前**模块；`module/` 顶层是 v1.0.0 历史源码，不要基于它改。
- 构建产物**不入库**（`module/release/` 已 gitignore），分发以 GitHub Releases 为唯一来源。
- `docs/` 各篇顶部速览是唯一权威；正文留档；历史过程原文在 `docs/archive/`。
- 开机自启验证证据在 `data/boot-verify/`。

## 硬性约定

- **不要急于升版本号**：改动先在设备上落地验证 → 经用户确认 → 才升 `version`/`versionCode` 并发版。
- 多个小改动攒成一次发版，不要为每个小修小补单独占号。
- **WebUI 无法在普通浏览器端到端测试**（依赖 KernelSU 注入的桥接对象）：
  `scripts/webui_mock_test.py` 可做离线验证，但**真机验收不可省略**。
- 结论若被取代，**追加更正段**而不删原文，同时更新顶部速览。
- 写 `state.txt` 类状态文件时**每行只放一个 `key=value`**。

## 重启后必须动态解析（写死会静默失效）

| 项目 | 解析方式 |
|---|---|
| 冷却设备编号 | 按 `type` = `cpu-cluster0` / `cpu-cluster1` |
| 温度传感器 | 按 `type` 名称（如 `quiet_therm`） |
| 充电投票台账 | glob `/dev/*/*/business-votable/curr_max` |

## 当前状态

- 模块 **v2.0.7**，已装机运行，并通过两次真机重启验证（`boot_index` 352→353→354）。
- 待办：低 SOC 复测 `force_val` 停充语义；GPU 放宽（阶段 2）；曲线跨档迟滞。
