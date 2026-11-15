# 第二轮守护开销优化：去掉每轮子进程（v2 shell 守护，2026-10-20）

依据是[现场复核](../../field-review/20261020/README.md)：v2.0.14 守护单核 18.8%，CPU 的 87% 花在子进程上。思路是把主循环每轮路径上的「命令替换调用函数」改成「函数直接把结果写进变量」，并去掉每轮固定执行的外部命令；改动在提交 a275af4、64a2a97，逐项内容见 a275af4 的提交说明。测量口径见 [daemon-overhead.md](../../../docs/daemon-overhead.md)。

## 候选身份

`xiaomi17_charge_thermal_v2.0.14_overhead2-64a2a97.zip`，由提交 64a2a97 构建，1761764 字节、437 条，SHA-256 `4e6123a7c1d402758b306a72ba4b9ea638ca261ef9931ee2bcd386de47650010`，run.sh `633cb7cfb53d6b0e13858d5732097ea222351afd715fe3f0213b1350585d939b`；基线 c6330d3e3e71e3e826430ca499b235424a2de638。module.prop 仍是 v2.0.14，与 v2.0.14 只差 run.sh 与 index.html。身份另见 `candidate.json`。

## 完整主循环隔离回放

`prepare_full2.py` 以 10-12 留存的完整输入为模板生成基线与候选两份副本，硬件与配置路径都指向普通文件，不含两秒等待和启动段。手机上交替顺序各跑 6 次、每次 20 轮（`full-grid.csv`），未固定频率，手机同时在正常使用：

| 每轮 | 基线 v2.0.14 | 候选 |
|---|---:|---:|
| CPU 秒中位数（范围） | 0.441（0.200–0.482） | 0.043（0.017–0.057） |
| 实际用时中位数，秒（范围） | 0.413（0.205–0.449） | 0.044（0.021–0.060） |
| fork | 69.0 | 2.1 |
| exec | 15.0 | 2.1（date、mv 各 1；grep 每 15 轮 1 次） |

fork/exec 来自临时 tracefs 实例（`trace_replay.sh`，结束即删除实例），用 40 轮与 0 轮两次捕获相减去掉启动段（`trace-rounds.txt`）；真实守护每轮另有一次外部 `sleep`，回放不含。常温 20 轮后两份状态文件除 ts 外 59 个字段相同；`hot_variant.sh` 加热输入再跑 5 轮，609 个共同文件逐字节一致（`hot-variant-result.txt`）。`mutate.sh` 的 13 个变异全部被测试抓到（`mutate.log`）。

手机 mksh 与 BusyBox ash 各自生成夹具后，配置层/芯片阈值 92 项、安全分支 108 项、读取与解析对照 5 组全部通过（`native-*.log`）。两种 Shell 共用一套夹具会让后跑的那种因夹具已被改写而假失败（ash 曾错 9 项），每种 Shell 要单独生成夹具。

微基准（`bench2-output.txt`）：一次 `date`、`stat`、`mv`、`sleep`、`cut` 各约 3–8 毫秒 CPU，一次命令替换调用函数约 0.4–0.8 毫秒，内建读取和 `-nt` 接近 0。

## 真实守护部署前后

10-20 22:56 用 `scripts/deploy_inplace.sh` 原地部署，不重启手机。`measure.sh` 每秒用内建 read 读状态时间戳：

| 窗口 | 版本 | 时长 | 单核占用 | 状态最大间隔 |
|---|---|---:|---:|---:|
| 22:53 部署前 | v2.0.14 | 121.6 秒 | 12.37% | 3 秒 |
| 22:57 部署后 | 候选 | 122.1 秒 | 2.88% | 3 秒 |
| 22:59–23:06 部署后 | 候选 | 427.5 秒（含一次定期配置复核） | 2.98% | 3 秒 |

两段都是亮屏、未充电、机身约 38–41°C，前台活动与频率未固定；只说明真实守护占用明显下降，不是整机省电数字（系统当时无法挂起）。10-20 白天现场复核时 v2.0.14 为单核 17.2–18.8%。

## 文件

| 文件 | 内容 |
|---|---|
| `candidate.json` | 候选身份 |
| `prepare_full2.py`、`full-grid.csv` | 完整回放生成与计时 |
| `trace_replay.sh`、`tree_rounds.py`、`trace-rounds.txt` | fork/exec 捕获与每轮统计 |
| `hot_variant.sh`、`hot-variant-result.txt` | 加热输入下的输出一致性 |
| `prepare_native.py`、`native-*.log` | 手机两种 Shell 的导出用例与结果 |
| `mutate.sh`、`mutate.log` | 变异对照 |
| `bench2.sh`、`bench2-output.txt` | 外部命令与内建的单次开销 |
| `measure.sh`、`measure-*.txt` | 部署前后真实守护 CPU 与状态间隔 |
| `module-backup-20261020-225601.sha256` | 部署前备份（v2.0.14 发布目录）的逐文件 SHA-256；备份已删 |
| `overhead2-20261020-deleted.tsv` | 已删设备工作目录的顶层条目、文件数、字节数与汇总哈希 |

原始 trace、完整回放副本和夹具所在的设备目录 `/data/local/tmp/eta/overhead2-20261020/` 已删除；`prepare_*.py`、`hot_variant.sh`、`trace_replay.sh` 仍写着该路径，重跑须先用本目录脚本和对应提交的源码重建。
