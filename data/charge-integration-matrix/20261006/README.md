# 充电影子表接入覆盖矩阵证据

2026-10-06（UTC+08:00），基线e4c483e。权威说明：[接入覆盖矩阵](../../../docs/charge-integration-matrix.md)。

| 文件 | 范围 |
|---|---|
| matrix.json | 固定quickchg全部.text对#3064/#3080/#3088的穷举：20个访问点、3个别名写入、5个工作项、stop取消锚点、remove调用、4处kfree、BAA经ops槽72的可达路径及smart_charge三处派发；10行矩阵每行绑定模型API，adapter_status全部not_implemented |
| regression.txt | 15项绑定测试（含4族24种释放次序） |
| mutations.json | 5项模型故障（忽略别名/读者/worker/写者、允许VFC自取消）及1项矩阵证据篡改在临时副本中被检测 |

脚本：scripts/charge_integration_matrix.py（采集）、scripts/test_charge_integration_matrix.py（绑定测试，MATRIX环境变量可指向新矩阵）。驱动原件仍在strategy-engineering目录，构建日志在`/data/local/tmp/thermal_work/charge-integration-matrix-20261006/`。未加载KO、注册探针、修改驱动或执行任何运行时操作。
