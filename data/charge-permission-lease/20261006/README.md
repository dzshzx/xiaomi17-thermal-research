# 充电有限许可隔离证据

2026-10-06（UTC+08:00），基线524e250。说明见[充电有限许可合同](../../../docs/charge-permission-lease.md)。

| 文件 | 范围 |
|---|---|
| summary.json | 46项模型测试、2000固定种子组合、5项测试变异、两表各27项真实指令组合回放 |
| baa-contract-red.json | BAA独立路径违反有限截止和有效期；复现命令预期退出1 |
| local-replay.json、global-replay.json | 原厂更新器/门控真实指令与新假设调度器分层；各700项原厂行为比较 |
| mutation-tests.json | 五种故障变异都被检测；在临时副本运行，不修改仓库实现 |
| runtime-compatibility.txt | 内核配置、局部符号可见性、模块及现场哈希的只读检查；未注册探针 |
| *.asm.txt | 选读六个完整函数的静态指令和重定位；不代表全驱动路径穷尽 |
| regression.txt | 交付前隔离回归输出 |

真实KO SHA-256及两张表SHA-256随回放报告记录；输入副本保留原strategy-engineering与control-paths设备目录。完整本轮输出保留`/data/local/tmp/thermal_work/charge-permission-lease-20261006-163751/`。

许可时钟、影子选择、停机确认和并发序列都是新模型假设，不是现有驱动已经提供的能力。测试温度/电流没有写入设备，也不作为部署建议。
