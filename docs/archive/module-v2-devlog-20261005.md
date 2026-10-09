# module-v2 开发期记录（2026-10-05）

> 以下为 docs/module-v2.md 第 5、5b、6、8 节原文，整段迁入归档；现行实现合同见 [module-v2.md](../module-v2.md)，验收与开放项见 [safety-audit.md](../safety-audit.md)。

## 5. 开发期验证记录
| 项目 | 结果 |
|---|---|
| 干跑（隔离 DATA 目录） | discover 7 传感器 + 2 cdev 全命中，missing=0 |
| 曲线降档路径 | `100:2745600 200:1900800` → 写入 state=14，`p0_max` 随之下降 通过 |
| 配置热重载 | 改 config 后 2 秒内切换曲线并生效 通过 |
| trap 退出 | kill 后 `cpu_nolimit_temp` 归 0、cdev 归零、进程真正退出 通过 |
| 上线实测 | `body=355`(35.5°C) → nolimit 档：**p0_max 3628800 / p6_max 4608000**（原厂 2745600 / 2438400）通过 |
| v1.0 兼容 | 保险丝参数从旧 config 迁移保留 通过 |
| 隔离测试（15 项） | 曲线 / GPU 曲线 / 保险丝 / boost（含外部改动校核）/ 单实例锁 / 陈旧锁 全通过 |
| GPU 曲线线上实测 | `GPU_CURVE=300:578000000` -> cdev=8、`max_gpuclk=578000000` 稳定持有；外部改回 0 后 6 秒内被重写；关闭后 cdev=0 还原 |
| boost 校核线上实测 | 手工写 `boost=0` 后 **1 秒内**被写回 1，日志 `boost: corrected 0 -> 1` |

## 5b. 开发期修复记录

以下改动已在设备上验证，**尚未发版**（线上 `module.prop` 仍标 `v2.0.7`）。

| 项 | 内容 | 验证 |
|---|---|---|
| **曲线格式校验漏改（严重）** | `ctl.sh` 的 `rt-curve` 校验只允许 `数字/冒号/空格`，把双簇分隔符 `/` 判为非法 → **WebUI「保存运行曲线」对任何带 `/` 的曲线都返回退出码 1**。该缺陷自 v2.0.6 引入双簇格式起就存在，**活了 v2.0.6、v2.0.7 两个版本** | 设备实测：双簇可存（退出码 0）、单簇兼容、垃圾与注入仍被拒；新增测试第 10 节 |
| boost 外部改动校核 | `BOOST_ENABLE=1` 时主动校核 `boost` 节点，被外部改成 0 时写回 1（旧语义"信任系统默认"在该默认被改后不纠正） | 测试 5b + 线上实测 1 秒内纠正 |
| WebUI 版本运行时取 | 页头不再写死版本，改由 `ctl.sh version` 读 `module.prop`；`check.sh` 第 9 项机械拦回退 | 负例测试（塞回字面量即失败） |
| GPU 上限曲线 | `GPU_ENABLE`（默认 0）/`GPU_CURVE`/`GPU_WITHDRAW` + `gpu_freq_table.conf` + WebUI 卡片 | 测试第 9 节 + 线上实测 |

**教训（值得记住）**：

1. 第 1 项是"参数校验与格式演进"漏改造成的 —— **离线测试完全没覆盖 `ctl.sh` 的参数校验分支**，
   所以两个版本都没发现。凡改数据格式（如新增分隔符），必须同步检查**所有校验点**，
   并给校验本身补测试。
2. **测试脚本可以直接改到用户真实配置**：`ctl.sh` 的 `DATA` 默认指向真实数据目录，
   与 `run.sh` 不同（后者靠 `XTC_DATA` 隔离）。测试里直接 `sh "$CTL" ...` 时若漏传
   `XTC_DATA`，`set_kv` 就会写进真实 `config.conf`。
   实测因此冲掉了用户的三条曲线（运行/充电/GPU），已逐条恢复。
   修复：测试内统一用 `ctl(){ XTC_DATA="$T/data" sh "$CTL" "$@"; }`，
   并加一条兜底自检断言"写入确实落在隔离配置上"。
   **规律：凡在测试里调用模块脚本，都要显式传隔离数据目录。**
3. **共享节点不能断言具体值**：GPU 冷却设备由原厂 `mi_thermald` 持续按体感改写，
   模块退出后它会在数秒内接管（实测 4 秒内被写成 4）。
   断言"退出时 cdev == 0"必然偶发失败 —— 那是**测量问题，不是缺陷**。
   正确断言是"模块不再把它写回我们设的值"（连续采样均不回到目标 state）。

## 6. 开发期问题记录（当前开放项见验收台账）
1. **`force_val` 单位与停充语义未钉死**（高 SOC 无法区分），需低 SOC 复测。
2. 标定过程中曾观察到 `cpu_nolimit_temp=51000` 时 p0 上限仅 3033600（还原瞬间 3513600）——
   这两个值正是 PERFLOCKSD 写过的值。稳定运行后为 3628800，故判定为**过渡态**；但 PERFLOCKSD 仍是
   一个可能与本模块竞争 min 的未解参与者（只会让结果更保守，不影响安全性）。
3. GPU 已纳入为**可选曲线**（`GPU_ENABLE`，默认关闭），见 `docs/gpu-thermal.md` 与 2d 节。
   **阶段 2 侦察结论**：
   结论：上限就是冷却设备档位（`type=gpu` / `type=kgsl` 取较严者），写 `cur_state` 即可放宽且不会被回写；
   **此处原判断「官方 nolimits 同样不放 GPU」已证伪** —— nolimits 的 `trig 51000` 永不触发，
   实测 `cur_state` 停在 0（=1200MHz 满频）。真正压住 GPU 的是场景层（cgame 461MHz 等）与温度层（35°C 起 826MHz）。
4. 频繁跨档时的抖动未做迟滞（原厂 SS 表有 trig/clr 双阈值），当前每 2 秒采样一次，
   温度在阈值附近时可能来回切换。观察中，必要时加回差。

## 8. 早期安装与升级过程（现行操作见发布流程）

### 安装包
从 [GitHub Releases](https://github.com/dzshzx/xiaomi17-thermal-research/releases/latest) 取（**构建产物不入库**）：
`gh release download <tag>`，或用 `uv run --locked --script scripts/build_module_zip.py` 本地重新生成
（自动读取 `module.prop` 的版本号命名，输出到已 gitignore 的 `module/release/`）。

zip 根目录结构（KernelSU / Magisk 通用模块格式，无需 META-INF，共 11 个文件）：

```
module.prop  service.sh  action.sh  uninstall.sh  customize.sh
run.sh  ctl.sh  clean.sh  config.default.conf  freq_table.conf
webroot/index.html
```

### 刷入方式
KernelSU 管理器 → 模块 → **从存储安装** → 选择该 zip → 重启生效。
首次开机后由 `service.sh`（late_start service）拉起守护。

`customize.sh` 在安装阶段执行：创建 `/data/adb/xiaomi_charge_thermal`；
**若已有 config.conf 则保留不动**，仅在缺失时写入 `config.default.conf`。因此重复刷入不会丢配置。

### 2026-10-05早期原地升级快照
本机是**原地升级**而来，不是通过刷 zip：v1.0 已装在
`/data/adb/modules/xiaomi17_charge_thermal`，2026-10-05 11:35 直接替换文件并热切换守护。
KernelSU 已正确识别（`ksud module list` 中 `id=xiaomi17_charge_thermal` / `versionCode=2000`）。
v1.0 完整备份在 `/data/local/tmp/thermal_work/v2/backup_v1`。

### 回滚
```sh
# 方式一：恢复 v1.0（停守护后覆盖回备份）
sh /data/adb/modules/xiaomi17_charge_thermal/ctl.sh restart   # 或先 kill engine.pid
cp -a /data/local/tmp/thermal_work/v2/backup_v1/. /data/adb/modules/xiaomi17_charge_thermal/

# 方式二：在 KernelSU 管理器里卸载模块（uninstall.sh 会自动撤销曲线并恢复原厂保护）

# 方式三：临时关掉，不卸载
sh /data/adb/modules/xiaomi17_charge_thermal/ctl.sh enable 0
```
任意情况下，`cpu_nolimit_temp` 与 `wired_thermal_remove` 都会在重启后归零回到原厂行为。
