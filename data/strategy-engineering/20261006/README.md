# 策略工程原型证据

对应[工程原型说明](../../../docs/strategy-engineering.md)。2026-10-06（UTC+08:00），基线0672dc7。全部为只读输入、离线输出与合成回放，未部署配置或改设备保护。

| 文件 | 作用与边界 |
|---|---|
| summary.json | 105文件编解码、17份独立明文oracle、GPU/Perf候选及测试范围 |
| codec-manifest.json | 每个源文件的编码类型/源哈希/明文哈希；区域控制文件不猜格式，原字节保留 |
| gpu-candidate-manifest.json | 102专用GPU段移除、32混合保护段保留，源/候选哈希及回环 |
| perf-audit.json | 137配置标量/变长资源、节点及频率预测；cluster绑定显式，payload语义保留未知 |
| perf-ui-candidate-manifest.json | 4个Canoe UI提示的8个CPU MAX删除候选，其它资源语义核验 |
| baa-local-replay.json、baa-global-replay.json | 真实BAA更新器与温度门控，各12项；合成内存/外部调用替身 |
| quick-baa-update.asm.txt、quick-register-callbacks.asm.txt | BAA可更新许可字段及其注册路径 |
| strategy-set-config.asm.txt、strategy-registration.asm.txt | 通用set_config槽与快充注册NULL参数的对应 |
| smart-ioctl.asm.txt、smart-baa-dispatch.asm.txt | 用户缓冲复制与关闭时校验/回调分开；未发送ioctl |
| whitebox-cbc.asm.txt、config-key-dispatch.asm.txt | white-box包裹材料到配置AES路径；不保存派生材料 |
| regression.txt、input-identities.json | 43项离线回归、本机输入身份 |

完整原始配置、105个加密候选、Perf XML候选和驱动副本保留设备`/data/local/tmp/thermal_work/strategy-engineering-20261006/`。仓库只归档manifest、必要指令、摘要和测试；不将候选配置标成可刷模块。

充电回放中55°C/80°C“允许”仅指一个门控在合成状态下的返回值；不能作为真实运行、安全阈值或其它保护解除的证明。当前未批准新许可温度，也未开实时追踪。
