# 社区研究来源与阅读证据

综述：[Xiaomi社区研究对照](../../../docs/community-research.md)。日期2026-10-06（UTC+08:00）。

`sources.json`登记10个原始项目、远端HEAD、5份仅供阅读的源码快照及选读文件SHA-256。对未克隆项目只记录作者README/远端HEAD，不声称完整审计。第三方源码、模块和二进制均未执行/安装。

`local-debug-ctrl-store.asm.txt`及`local-risk-check.json`记录小米17原始驱动中充电调试命令调用持久化写函数的静态路径。它用于核对社区风险线索，未执行该命令，不推断所有机型共享分区编号/偏移或假值后果。

完整原始Git快照保留设备`/data/local/tmp/thermal_work/community-research-20261006/`。新增文件只写研究目录；原CPU/GPU、充电和perflock只读采集持续。

公开搜到的模块兼容说明属于作者声明，需要本机复核；未找到可复核的pudding/SM8850 MCA48°C门控成熟接管方案，不等于证明任何私有社区都不存在。
