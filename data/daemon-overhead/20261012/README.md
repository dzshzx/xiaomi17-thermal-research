# 温控守护读取开销探索证据

日期：2026-10-12；说明与后续计划见[守护开销](../../../docs/daemon-overhead.md)。以下为第一轮仅读取原型的证据；后续完整候选overhead-f6562e70、批量校验及完整循环验证见[第二轮](continued/README.md)。随后经用户确认已原地部署，见[候选验收](deployed/README.md)；本轮代码与证据已随发布提交5f5e7e4及文档提交e0c9267推送，现役为[v2.0.14正式版](../../releases/v2.0.14/README.md)。以下保持第一轮实验范围。

## 来源

- 源码基线：56060c04e887584639b2166aea39a954051cc713，执行前由774ce7f快进。原有data/charge-soc未改。
- 现役run.sh：71128a65cd4f6bd4a8b126e38630346fe64cdbe5e2002dcd656f6024d55ddf23。被提取的四个函数与基线逐字节相同。
- 仅两处读取变更的原型：6aeb8d2d7ec7d1975c70b5bb5d96730a5ba5da259d4108f1dc0431ba32edc349；补丁read-path-prototype.patch。
- Android完整原始目录：/data/local/tmp/eta/daemon-overhead-20261012-1153。
- Linux同一目录挂载：/workspace/mounts/data/local/tmp/eta/daemon-overhead-20261012-1153。
- 当时的完整离线回归副本：/workspace/daemon-overhead-sandbox-20261012；2026-10-12 14:52经用户确认清理。原始生成工具、样本和被测代码副本仍在原始目录，重新运行须先按对应基线重建隔离环境。
- 先前的功耗观察：设备/data/local/tmp/eta/power-analysis-20261012-1123，包含124秒守护自身+回收子进程单核41.65%的现场样本；不是原型效果。

## 文件与范围

| 文件 | 内容 |
|---|---|
| summary.json | 最终计时分布、进程创建计数、原型哈希与范围 |
| grid.csv | 固定传感器副本，原生mksh，每组5次、3组；中间倒序 |
| live-grid.csv | 同函数直接读取实际节点，每组5次、正反次序；不写节点 |
| baseline-process.trace / combined-process.trace | 仅跟踪隔离回放进程的clone/exec，不用于计时 |
| result-*.txt | 四组固定输入输出，原实现/原型一致 |
| differential-*.log | mksh、BusyBox ash各45项差分 |
| safety.log / tj.log / webui.log | 隔离副本114项安全、94项Tj及WebUI单元回归 |
| layer-bench.csv / layer-bench.err | 105文件完整复制夹具的正常到期校验，单次16.65秒/24.68 CPU秒，返回active且无stderr |
| read-path-prototype.patch | 两处修改，未应用到仓库或现役源码 |
| explore.py / prepare_regression.py / prepare_layers.py | 此轮一次性生成工具：提取只读函数、构建原型和复制夹具；写入实验目录，不执行run.sh启动段 |
| bench.sh / snapshot.sh / differential.sh / layer-bench.sh | Android侧片段回放、只读传感器快照、差分及配置副本回放 |
| summarize.py | 对原始实验目录汇总并验证67→0外部调用、输出等价、差分结果和原型身份 |

完整run.sh副本、传感器快照、四套配置载荷和初轮计时保留在原始目录，不重复放入仓库。本目录摘要依赖这些原始输入，不声称可脱离原始目录独立运行全部脚本。

## 复现命令

先核对源码身份和共享路径。下列为本轮原始目录上的命令，不启动真实守护：

```sh
# Android：固定文件回放
O=/data/local/tmp/eta/daemon-overhead-20261012-1153
/system/bin/sh "$O/bench.sh" "$O/fixture" baseline combined 5
/system/bin/sh "$O/bench.sh" "$O/fixture" combined combined 5
/system/bin/sh "$O/differential.sh" "$O"
/data/adb/ksu/bin/busybox ash "$O/differential.sh" "$O"

# Android：完整配置副本的到期校验；只写副本
/system/bin/sh "$O/layer-bench.sh" "$O/layer-fixture"

# Debian：汇总，读取完整原始目录
python3 /workspace/mounts/data/local/tmp/eta/daemon-overhead-20261012-1153/summarize.py

# Debian：完整原型副本回归；绝不把XTC路径改为真实模块
cd /workspace/daemon-overhead-sandbox-20261012
uv run --locked --script scripts/test_safety.py
uv run --locked --script scripts/test_tj_layer.py
node scripts/test_webui_units.js
```

CPU时间为自身和已回收子进程累计差分，CLK_TCK=100；没有固定频率。结论只覆盖所选读取片段：固定夹具中位数约94.8%、实际节点只读约86.7%的CPU时间下降，不是完整守护或电池功耗比例。计时样本均未运行strace。

## 下一阶段

用户已选择先继续模块开销；NekoBox唤醒随后处理。模块还需完整状态输出、周期校验最长阻塞、真实守护运行和电量A/B；NekoBox计划包括只读核实设置/锁生命周期、无播放/无MCP的熄屏对照，以及代理连接和推送可靠性。详见专题计划；未执行VPN设置变更。
