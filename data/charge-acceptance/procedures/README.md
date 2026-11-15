# 设备验收过程脚本（v2.0.8 shell 守护）

这些脚本产生了上级目录中的充电、总开关/GPU 及退出验收记录。它们会临时改配置或停止守护，属于设备实验；按 v2 shell 守护写成（如按 `run.sh` 识别进程后 TERM），对 v3 不能直接复用。复用前需重新审查设备状态、阈值、配置恢复与失败处理，并取得对应授权。

- charge_acceptance.sh：临时 5000mA 请求、关闭充电曲线、恢复配置。
- acceptance_next.sh：总开关、GPU 578MHz 与零值档。
- exit_acceptance.sh：准确识别 PID 后 TERM 并重启。

验收结果与覆盖边界见[验收台账](../../../docs/safety-audit.md)。
