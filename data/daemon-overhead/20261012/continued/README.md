# 低开销完整候选与第二轮隔离验证（v2 shell 守护，2026-10-12）

候选 `xiaomi17_charge_thermal_v2.0.13_overhead-f6562e70.zip`（1760277 字节，437 文件，SHA-256 `f81f6d289e1c5973f0166f20caa97b1cb518257a20e077d8cfb68483eced021b`，run.sh `f6562e70…`），基线 56060c04e887584639b2166aea39a954051cc713；同逻辑后来随 v2.0.14 发布。身份另见 `candidate.json`。

## 隔离回放结果

| 项目 | 原实现 | 最终候选 | 范围 |
|---|---:|---:|---|
| 正常定期校验实际用时中位数 | 14.10 s | 0.17 s | 三组 105 文件复制夹具，顺序反转；原范围 13.96–19.96s、候选 0.12–0.18s |
| 正常定期校验 CPU 中位数 | 20.53 s | 0.19 s | 自身+已回收子进程 |
| 普通主循环 CPU/轮中位数 | 1.608 s | 0.422 s | 三组各 5 轮完整主循环副本，不含 sleep 与启动 |
| 普通主循环每轮实际用时中位数 | 1.392 s | 0.388 s | 同上 |
| 含到期校验的一轮实际用时 | 24.48 s | 1.16 s | 各一次完整主循环副本 |

完整主循环副本的硬件路径全部重定向为普通文件，系统服务与进程控制有拒绝替身，未固定频率；只代表隔离回放，不是真实节点 CPU 或瓦数。最终 state.txt 除 ts/ts_epoch 外 59 个字段逐项相同。

现役 v2.0.13 只读观察（`existing-state.tsv`、`existing-summary.json`）：约 898 秒内状态更新间隔最大 23 秒、另一次 14 秒；与实验并行，不能当安静基线，也不能把每次长间隔唯一归因于校验函数。

## 文件

- `summary-final.json`、`full-grid.csv`、`layer-grid-final.csv`：回放计时；`overhead-regression.json`、`*-final.log`、`check-*.txt`：回归结果。
- `candidate.json`、`candidate.patch`：候选身份与改动；`state-baseline.txt`、`state-candidate.txt`：两份状态文件。
- `batch-red.log`、`batch-green.log`、`batch-final.log`、`test_batch.py`：批量校验的失败/通过对照（含 Toybox `sha256sum -c` 不读 stdin 却返回 0 的反例）。
- `native-*.log`、`temp-*.log`、`values-*.log`：手机 mksh 与 BusyBox ash 的原生用例；`prepare_*.py`、`snapshot-full.sh`、`observe-existing.sh`、`summarize_final.py`：一次性生成、采集与汇总脚本。
- `benchmark-inputs.sha256`：计时输入的哈希。原始目录在设备 `/data/local/tmp/eta/daemon-overhead-20261012-1218`。
