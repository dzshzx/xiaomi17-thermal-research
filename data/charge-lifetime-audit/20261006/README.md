# 充电影子表与退出生命周期证据

2026-10-06（UTC+08:00），基线5f8efd7。权威说明：[生命周期接入审查](../../../docs/charge-shadow-lifetime.md)。

| 文件 | 范围 |
|---|---|
| summary.json、audit.json | 16固定指令锚点、5工作项映射、15140个指令字的ELF一致性核对和直接调用；有界静态证据，不是完整CFG/别名证明 |
| alias-local.json、alias-global.json | 真实门控及status核心指令：撤回根指针仍保留别名、同index新表未重绑；合成内存，两表各2项违反 |
| root-only-red.json | 根指针独立生命周期合同的失败复现，预期退出1 |
| mutations.json | 临时模型副本四种故障被检测，不向内核注入 |
| sources.json | 固定ACK6.12.93的一手API参考、哈希及窗口；明确不是设备6.12.69源，运行短commit查找404 |
| *.asm.txt | 选读完整函数：工作初始化、门控持久别名、status/parallel读者、VFC/停止/移除 |
| regression.txt | 37项生命周期/解析测试（含720次序）和原回归 |
| runtime-final.txt | 现役文件哈希、四项监控进程与新样本、模块状态及trace只读复核 |

完整函数输出、固定公开源文件和中间产物保留`/data/local/tmp/thermal_work/charge-lifetime-audit-20261006-170457/`。驱动原件仍在此前strategy-engineering目录，未修改。未释放真实内存、注册探针、加载KO、执行ioctl或发停机请求。
