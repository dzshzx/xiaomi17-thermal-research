# v2.0.9 发布前验收证据（2026-10-07）

正式资产身份以 GitHub Release v2.0.9 为准（tag v2.0.9 → 846e63d）。验收在候选 `xiaomi17_charge_thermal_v2.0.8_tjlayer-83f8e82b.zip`（SHA-256 `eafdc2f5e1ae6c870ff17ef2670749ea6705212921363d5d0d699ca99c3c2d78`）上完成，它与正式包只差 module.prop 的 version/versionCode；原地覆盖后重启守护，未重启手机。环境：ROM OS4.0.0.32.XPCCNXM，KernelSU（SukiSU Ultra v4.2.0），v2 shell 守护。验收结论见 CHANGELOG v2.0.9 与 [safety-audit.md](../../../docs/safety-audit.md)。

| 文件 | 内容 |
|---|---|
| `engine-excerpt.txt` | 18:40–18:53 守护日志中与配置层、芯片降频温度、重载、芯片过热保护触发（18:43:46，107°C 持续 6 秒）与恢复有关的行 |
| `gpu-stockoff/cdev-watch.txt` | 去 GPU 段载荷生效后 0.25 秒间隔采样：uptime、GPU 冷却设备档位、gpuclk(MHz)、max_gpuclk(MHz)；期间冷启设置/相册/相机/浏览器并运行 GPU 负载。603 个样本只有 0、1 两档，原厂 CLASS0-MONITOR-GPU 写的 4/11 档未再出现 |
| `gpu-stockoff/gpu_load_*.log` | 同期 GPU 负载工具（screencap 合成 + 硬件编码）汇总 |
