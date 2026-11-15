# 低开销候选真机原地部署与读数（v2 shell 守护，2026-10-12）

候选即 [continued/](../continued/README.md) 的 overhead-f6562e70，13:29 原地部署（未重启手机，boot_id 不变），守护 PID 11990→6746；用户配置 SHA-256 `1a419f353db54fc8b6c226ec3bb38ff13bd9a86910f1a7200a49408cea004e7b` 不变。同逻辑后来随 v2.0.14 发布。

## 真实守护 CPU

采样器 `measure.sh` 2 秒间隔，只读已知守护 PID 及所需节点；合计为 `/proc/PID/stat` 中 utime+stime+cutime+cstime 的差分，CLK_TCK=100，100% 是一颗核持续运行。

| 窗口 | 时长 | 自身 CPU 秒 | 已回收子进程 CPU 秒 | 合计单核占用 |
|---|---:|---:|---:|---:|
| 部署前，PID 11990 | 121.49 s | 1.60 | 37.14 | 31.89% |
| 部署后，PID 6746 | 122.63 s | 2.00 | 13.35 | 12.52% |
| 部署后长窗 13:34–13:41 | 427.05 s | 6.30 | 40.56 | 10.97% |

不是频率固定的 A/B：部署前 Scene 上限 2.8992/3.648GHz，部署后 2.496/2.88GHz，温度和前台活动也不同；长窗期间另有只读验证与文档工作。三窗状态时间戳最大间隔都是 3 秒，长窗覆盖了一次周期校验。电池 I×V 均值 4.38/4.24W、电量计差分折算 5.91/5.61W，口径不同且情境不匹配，不相减当节电量。

## 文件

- `before.tsv`、`after.tsv`、`extended.tsv` 与对应 `*-start/end-time.txt`、`*-start/end.sha256`、`*-boot-id.txt`：三个窗口的采样与前后校验；`summary.json`：`analyze.py` 的汇总。
- `deploy.log`、`deploy.rc`、`installed-files.json`、`backup-SHA256SUMS`：部署输出、安装文件清单与部署前备份的逐文件哈希（备份已不在设备上）。
- `state.*.txt`、`trip-readback.txt`、`engine-deployment-excerpt.log`、`live-layer-validation.json`、`periodic-validation.json`、`extended-layer-record.tsv`、`reload-test.txt`、`final-validation.txt`、`repo-check.log`：读回与日志摘录。
- `measure.sh` 只读真实状态并写实验目录，不能当离线测试在其他设备盲跑。原始目录在设备 `/data/local/tmp/eta/daemon-overhead-deploy-20261012-1325`。
