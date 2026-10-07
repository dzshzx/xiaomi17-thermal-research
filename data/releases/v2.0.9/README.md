# v2.0.9 发布前验收证据（2026-10-07）

## 交付身份

- 验收候选：`xiaomi17_charge_thermal_v2.0.8_tjlayer-83f8e82b.zip`，SHA-256 `eafdc2f5e1ae6c870ff17ef2670749ea6705212921363d5d0d699ca99c3c2d78`。
- 候选与 v2.0.9 正式包的模块文件只差 module.prop 的 version/versionCode；载荷目录 `thermal/`、`thermal-nogpu/` 各 105 个文件，manifest.txt 记录原厂与输出哈希。
- 部署方式为原地覆盖文件后重启守护（未重启手机），每个文件 cmp 校验；部署前备份保留在设备 `/data/local/tmp/eta/module-backup-*`。
- 设备：Xiaomi 17（pudding），ROM OS4.0.0.32.XPCCNXM，KernelSU（SukiSU Ultra v4.2.0）。

## 文件

| 文件 | 内容 |
|---|---|
| `engine-excerpt.txt` | 18:40–18:53 守护日志中与配置层、芯片降频温度、重载有关的行 |
| `gpu-stockoff/cdev-watch.txt` | 去 GPU 段载荷生效后 0.25 秒间隔采样：uptime、GPU 冷却设备档位、gpuclk(MHz)、max_gpuclk(MHz)；期间冷启设置/相册/相机/浏览器并运行 GPU 负载 |
| `gpu-stockoff/gpu_load_*.log` | 同期 GPU 负载工具（screencap 合成 + 硬件编码）汇总 |

## 结论

1. **GPU 场景限频移除**：layer_set=nogpu 后 `/data/vendor/thermal/decrypt.txt`（mi_thermald 当前场景解密配置）无 MONITOR-GPU 与 dynamic_ttj 段。cdev-watch 603 个样本中档位 0 为 290、1 为 313；1 档对应用户 GPU 曲线 48°C 档（1100MHz），与守护日志 `gpu: cap 1100000000(s1)` 时间吻合。此前原厂 CLASS0-MONITOR-GPU 写入的 4/11 档未再出现。
2. **开关切换**：gpu-stock-on/off 双向各一次，layer_set 在 base/nogpu 间切换，mi_thermald 均重启，解密配置中 MONITOR-GPU 段相应出现/消失。
3. **tj-off/tj-on**：tj-off 后 105 个文件撤下，dynamic_tj、cpu-hw-trip、gpuss trip2 均回 95000，layer=off；tj-on 恢复 active/nogpu 与 105000。
4. **芯片过热保护**：18:43:46 冷启负载下芯片最高温达 107°C 持续 6 秒触发，dynamic_tj 退回 95000；18:49:26 满足 95°C 以下 60 秒后恢复 105000。此前 17:52 开机负载 107.4°C 也曾真实触发并恢复（同日更早候选）。
5. **WebUI**：用户在真实 SukiSU 模块页面验收重做后的页面。

## 未覆盖

- 电池保险丝期间换回 base 载荷、re-arm 后回到 nogpu 的真机时序（离线测试覆盖）。
- ROM 升级导致 /odm/etc 哈希不符时的 skip:odm_mismatch 真机路径。
- 开机约 64 秒 mi_thermald 写 95000/96000 返回 -13 的原因。
