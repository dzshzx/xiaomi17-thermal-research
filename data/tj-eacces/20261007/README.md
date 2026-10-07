# CPU 降频点写入返回 -13 的来源（2026-10-07）

## 结论

- **来源在固件，不在 Linux 权限**：`cpu-hw-trip-0/1` 的 `trip_point_0_temp` 写入路径为 `trip_point_temp_store` → `qcom_dynamic_hw_set_trip_temp` → `ops->set_param(ph, {cluster_id, temp}, "dyntj", OL_TJ_THRESHOLD, 8)`，即 QCOM SCMI vendor 协议发往 CPUCP。设备上的 `qti_dynamic_hw_trip.ko` 反汇编（`set_trip_temp.objdump.txt`）与参考源码 `references/lmh-mechanism/qti_dynamic_hw_trip.c` 一致：set_param 返回负值时打印 `Error to set dyntj ...` 并原样返回，不做其他判断。
- SCMI 核心把固件状态码映射为 errno（Linux v6.12 `drivers/firmware/arm_scmi/driver.c` 的 `scmi_linux_errmap`）：`SCMI_ERR_ACCESS`（-3，"Invalid access/permission denied"）→ `-EACCES`（-13）；`SCMI_ERR_RANGE` → `-ERANGE`（-34，即写 1105105 等超 105000 值时的返回）；忙是 `SCMI_ERR_BUSY` → `-EBUSY`（-16），与 -13 不同。设备内核 6.12.69 的这张表未单独取证，按 GKI 同版本推断一致。
- 因此 -13 表示 **CPUCP 固件拒绝了这次 dyntj 阈值设置**。拒绝条件在固件内部，本次未逆向。

## 已观察到的 -13（`eacces-kprobe-excerpt.txt`）

| 时间（kprobe 秒） | 写入者 | 值 | 上下文 | 结果 |
|---|---|---|---|---|
| 92356.2165 / .2167 | 守护重写 | 105000 ×2 | 退出相机（sconfig 15→0）后 0.46 秒，mi_thermald 刚下发 95000；CPU 约 70°C | 两个簇都 -13，0.70 秒后同值重写成功 |
| 92401.7958 | mi_thermald | 95000（第二个簇） | 双方每约 2 秒互写的第 23 轮；第一个簇 0.1 毫秒前成功 | 仅第二个簇 -13 |
| 92603.6007 / .6008 | 观察脚本中止恢复 | 95000 ×2 | 打开相机瞬间，CPU 传感器 104.7°C | 两个簇都 -13 |
| 开机约 64 秒（17:52 启动，dmesg 已轮转，仅有会话记录） | mi_thermald | 95000/96000 | 开机负载，芯片达 107.4°C | -13 |

其余 200 余次写入（含间隔 0.1 秒的连续写）均返回 0，因此不是简单的频率限制。-13 集中出现在场景切换、相机开关与开机初始化附近，重试通常在 1 秒内成功。

## 对模块的影响与处理

mi_thermald 只在 dynamic_tj 目标变化或自身重启时下发 trip，某个簇被拒后会一直停在旧值，dynamic_tj 读回却已是新值。旧版模块只核对 dynamic_tj，无法发现。tripfix 候选起：

- 持有期间逐个读回 17 个 trip（cpu-hw-trip-* 的 trip_point_0_temp，gpuss-*/nsphmx-* 的 trip_point_2_temp）；
- 不一致持续 6 秒（留给 mi_thermald 正常下发的约 2 秒）后由模块直写，直写失败按 6→60 秒退避；
- state.txt 增加 `trip_bad`、`trip_fixes`，WebUI 芯片页显示“17 个降频点是否都按设定生效”。

真机注入验证见 [data/tj-layer-acceptance/20261007](../../tj-layer-acceptance/20261007/README.md)。

## 文件

| 文件 | 内容 |
|---|---|
| `set_trip_temp.objdump.txt` | 设备 `qti_dynamic_hw_trip.ko` 中 `qcom_dynamic_hw_set_trip_temp` 反汇编（含重定位） |
| `ko.sha256` | 该模块文件的 SHA-256 |
| `eacces-kprobe-excerpt.txt` | 从 `data/trip-guard/20261007/` kprobe 记录中截取的 -13 事件及前后各 3 行 |
