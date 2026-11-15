# 高电量充电收流：设备树、同源驱动与实机（2026-10-10）

结论、不采用的提速动作与开放问题见 [charging-thermal.md](../../../docs/charging-thermal.md) 第 1、5、8 节。本页留采集条件、逆向细节与文件说明。

## 采集条件

- 时区 Asia/Shanghai。主轮内核环形日志覆盖 20:24:02–20:31:38（376 条电池日志、534 条快充调节日志），另有 27 组顺序 sysfs 读数；20:40 后另做一轮只读跟进（`tail-*` 文件）。
- 模块 v2.0.13（shell 守护）ARMED，layer=active/nogpu-nochg，充电请求 limit:18400；充电曲线 `400:18400 440:18400 475:2000`。配置 SHA-256 `d1137378f6a3a25391be3349d6ac95754c724b044a5e4c3b4dffff18a3a29ba4`，采集前后未变。没有改配置、充电开关或 sysfs 控制参数，没有施加负载，协议 PD_PPS。
- 功率为 `-CURRENT×VOLTAGE`（电池端净充入），不是充电器输出；未控制屏幕与整机负载。91% 那一行含 CP 退出前后两种路径，不能当成固定 SOC 功率档。
- 电池 device_name=BM6G、cell_vendor=atl、pack_vendor=3、cyclecount=377；系统 key_fast_charge_enabled=1，batteryantiaging 服务在运行（persist.vendor.batteryantiaging=1,2,3）。

## 逆向与表值

- 安装的 `/vendor/lib/modules/mca_strategy_quickchg.ko` 与 `references/disassembly/mca_strategy_quickchg.analysis.ko` SHA-256 相同：`5a6ecc2235540296c1adf1f2356e075f4797ca2f960d1ca1714a703e12911a18`。
- `mca_quick_charge_select_stage` 0x6150–0x61ec：读电压/电流三元组，比较电池电压与 curr_min，形成 2×行索引及奇偶阶段；末行电压扣减 D+680。
- `mca_quick_charge_regulation` 0x7040–0x709c：用 stage/2 取当前行，末行目标减 D+680，计算电压余量；0x729c–0x7304 奇数 stage 走电压目标比较，触线进入 0x739c 后的负 vstep 路径。
- `strategy_quickchg_smartchg_delta_fv_callback` 0xab54–0xaba8，0xab90 把投票值存到 D+680；现场 smart_fv 与 smartchg_delta_fv 有效值均为 20mV。
- quickchg monitor 里另有 charge_done 判定（内联块约 0x1f9c–0x2088，日志含 vterm/vbat/iterm/ibat/count，累计 5 次成立）；本轮 console 日志没有抓到能唯一判定 FFC 退出原因的那条。
- live DT buckchg `allow_start_ffc_batt_soc_para` 为 65535/95；monitor_workfunc 0x1654 起读 cycle、0x16c0 默认 95、0x1770 起检查温度与阶段。
- live DT `ffc_para_40_48` 三元组（mV/mA/mA）：4285/18400/12400；4345/12400/12204；4395/12204/10170；4495/10170/8136；4555/8136/2644。运行时表会被 BAA 更新，静态电流值不是本轮实际限值。
- BAA 解码：`/odm/etc/charger/BAA_config_common.json`、`BAA_config_pudding.json` 用同源 `libbaa_common.so`（SHA-256 `91726ff1d31b844d575831bf437f4edd3d475dd870b4f0216373fa9300d531f9`）内置材料解密，按原 IV 回加密与原密文逐字节一致；方法写在 `decode_baa_readonly.py` 头注释，内置材料不保存。旧缓存 `/data/vendor/batteryantiaging/BAA_config_final.json`、`BAA_battSpec.csv`（mtime 2026-08-24）的 cycle3 表为 FFC 4520、normal 4460mV。

## 文件

- `summary.json`、`fg.csv`、`regulation.csv`、`samples.csv`：统计与归一化数据（原始 `date -Ins` 的小数逗号已换成小数点）。
- `charge-kernel.log`：两轮环形日志去重合并；`transition-full.log`：20:30:30–42 路径切换附近日志。
- `details.log`、`state.start`/`state.end`、`config.start`、`config.end.sha256`、`identity.final.txt`、`start.txt`、`end.txt`：台账与身份。
- `capture.sh`、`summarize.py`：本轮写死路径的一次性采集与整理脚本，未登记为通用工具。
- `decode_baa_readonly.py`、`baa-codec-manifest.json`：BAA 只读解码与回加密核对；`tail-voltage-match.json`：循环档末行与现场目标的算术对照；`tail-identity-votes.txt`、`tail-baa-source-stat.txt`、`tail-config.start.sha256`、`tail-config.end.sha256`：跟进轮的身份、投票与配置校验。
- 设备原始目录：`/data/local/tmp/thermal_work/charge-soc-20261010-2027`（含同源驱动反汇编）、`charge-soc-20261010-2030`、`charge-tail-20261010-2040/`（原厂库、驱动、解码表、旧缓存、反汇编）。
