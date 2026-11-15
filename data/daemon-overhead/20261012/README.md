# 温控守护读取开销探索证据（v2 shell 守护，2026-10-12）

测量口径见 [daemon-overhead.md](../../../docs/daemon-overhead.md)。本目录是第一轮「只改两处读取」原型的证据；完整候选与隔离验证见 [continued/](continued/README.md)，候选原地部署后的真机读数见 [deployed/](deployed/README.md)，同逻辑随 v2.0.14 发布（[发布记录](../../releases/v2.0.14/README.md)）。

## 条件与结果

- 源码基线 56060c04e887584639b2166aea39a954051cc713；当时现役 run.sh `71128a65cd4f6bd4a8b126e38630346fe64cdbe5e2002dcd656f6024d55ddf23`，被提取的四个函数与基线逐字节相同；原型补丁 `read-path-prototype.patch`（原型 SHA-256 `6aeb8d2d7ec7d1975c70b5bb5d96730a5ba5da259d4108f1dc0431ba32edc349`）。
- CPU 时间为自身加已回收子进程的累计差分，CLK_TCK=100，未固定频率，计时样本均未运行 strace。
- 结论只覆盖所选读取片段：固定夹具中位数约 94.8%、实际节点只读约 86.7% 的 CPU 时间下降，不是完整守护或电池功耗比例。
- 优化前另有一次现场观察：124 秒守护自身加子进程单核 41.65%（设备 `/data/local/tmp/eta/power-analysis-20261012-1123`），不是原型效果。

## 文件

| 文件 | 内容 |
|---|---|
| summary.json | 最终计时分布、进程创建计数、原型哈希与范围 |
| grid.csv | 固定传感器副本，原生 mksh，每组 5 次、3 组；中间倒序 |
| live-grid.csv | 同函数直接读取实际节点，每组 5 次、正反次序；不写节点 |
| baseline-process.trace / combined-process.trace | 仅跟踪隔离回放进程的 clone/exec，不用于计时 |
| result-*.txt | 四组固定输入输出，原实现/原型一致 |
| differential-*.log | mksh、BusyBox ash 各 45 项差分 |
| safety.log / tj.log / webui.log | 隔离副本 114 项安全、94 项 Tj 及 WebUI 单元回归 |
| layer-bench.csv / layer-bench.err | 105 文件完整复制夹具的正常到期校验，单次 16.65 秒/24.68 CPU 秒 |
| explore.py / prepare_regression.py / prepare_layers.py | 一次性生成工具：提取只读函数、构建原型和复制夹具 |
| bench.sh / snapshot.sh / differential.sh / layer-bench.sh | Android 侧片段回放、只读传感器快照、差分及配置副本回放 |
| summarize.py | 汇总并验证 67→0 外部调用、输出等价、差分结果和原型身份 |

完整 run.sh 副本、传感器快照、四套配置载荷和初轮计时在设备 `/data/local/tmp/eta/daemon-overhead-20261012-1153`；脚本依赖这些原始输入，不能脱离原始目录独立运行。仓库里的 v2 测试脚本与 `module/v2/` 已删除。
