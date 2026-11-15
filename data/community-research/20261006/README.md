# 社区研究来源与阅读证据

综述：[Xiaomi社区研究对照](../../../docs/community-research.md)。日期 2026-10-06（UTC+08:00）。

`sources.json` 登记 10 个原始项目、远端 HEAD、5 份仅供阅读的源码快照及选读文件 SHA-256。对未克隆项目只记录作者 README/远端 HEAD，不声称完整审计。第三方源码、模块和二进制均未执行/安装。

`local-debug-ctrl-store.asm.txt` 及 `local-risk-check.json` 记录小米 17 原始驱动中充电调试命令调用持久化写函数的静态路径。它用于核对社区风险线索，未执行该命令，不推断所有机型共享分区编号/偏移或假值后果。

完整原始 Git 快照保留在设备 `/data/local/tmp/thermal_work/community-research-20261006/`。
