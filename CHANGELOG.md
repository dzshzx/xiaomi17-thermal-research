# 更新日志

本项目版本号对应 KernelSU 模块版本；每个 release 附可刷入 zip。

## [v2.0.2] — 2026-10-05

修复 WebUI 面板不可用。这是用户实际使用时发现的问题，功能行为与 v2.0.1 一致。

### 修复
- **WebUI 面板全部状态字段为空**（仅"守护"一行显示）。根因是 `ksu.exec` 的 API 误用：
  它是**回调式**接口，签名为 `ksu.exec(command, optionsJsonString, callbackName)`，
  结果通过 `window[callbackName] = (errno, stdout, stderr) => {}` 返回；
  而 v2.0.0/v2.0.1 把它当作返回 Promise 的接口 `await ksu.exec(cmd)`，并多余地 `JSON.parse` 结果，
  导致除首个调用外的返回值全部为空。
  依据设备上可用模块 Yurikey 的实现（`webroot/js/version.js`）确证契约。
  现在改为标准回调式，并保留"若实现直接返回 Promise/JSON 字符串"的兼容分支。
- **`window.ksu` 改为调用时获取**，不再在建脚本时缓存 —— 桥接对象可能在页面脚本之后注入。
- **`state.txt` 每行只写一个键值**：原先把 `rt_enable`/`rt_active`/`rt_desc` 等写在同一个
  空格分隔的行里，而 WebUI 按行解析 `key=value`，每行只取到第一个键，
  导致「运行曲线」「充电曲线」「电池/die」等字段恒为空。
- 三个状态查询改为**各自独立**：任一失败不再中断其余字段渲染；失败时页面顶部显示具体错误。
- CP die 在未充电时恒为 0，改为显示 `—` 而非误导性的 `0.0°C`。
- `service.sh` 移除冗余的 PIDF 预检查（PIDF 可能过时，且与 `run.sh` 的 mkdir 原子锁重复）。
- 启动日志的版本号改为读 `module.prop`，避免硬编码过期。

### 验证方法
WebUI 依赖 KernelSU 注入的桥接对象，无法在普通浏览器中端到端测试。本轮采用两步验证：
1. **真实页面加载**（离线浏览器 `file://`）：确认 JS 无语法错误、错误分支按预期显示；
2. **注入模拟桥接**：按真实 `ksu.exec` 契约喂入实际命令输出，确认所有字段渲染正确。

## [v2.0.1] — 2026-10-05

升级路径清理 + CI 自动发布。功能行为与 v2.0.0 一致，无曲线/阈值变更。

### 新增
- **`clean.sh` 遗留文件清理机制**：把"已知废弃文件"清单化，由三处调用，保证
  **原地升级**（不经过管理器、直接覆盖文件）也能清理干净：
  1. `customize.sh` —— 刷 zip 安装时
  2. `run.sh` —— 守护每次启动时（覆盖升级后重启的场景）
  3. `ctl.sh clean` —— 手动即时清理
  只删清单内明确列出的文件，不做全目录扫描（模块目录还存在 KernelSU 自身的合法文件，
  如 `disable` / `skip_mount` / `sepolicy.rule`）。
- **GitHub Actions 自动发布配置**（模板 `ci/release.yml`）：推送 `v*` 标签后自动校验
  CHANGELOG、打包、生成校验和、创建/更新 Release；发布步骤幂等，本地 `release.sh`
  已发布过也能安全重跑（`--clobber` + `edit`）。
  **当前尚未启用**：token 缺 `workflow` scope，无法推送 `.github/workflows/` 下的文件，
  启用步骤见 `docs/release-flow.md`。在启用前，发布由 `scripts/release.sh` 完成。
- `scripts/release_notes.py`：从 CHANGELOG 抽取指定版本说明并追加安装包信息，本地与 CI 共用。

### 修复
- **守护单实例保护**：改用 `mkdir` **原子锁**（`$DATA/daemon.lock`，锁内记录持有者 PID）。
  此前用扫描 `/proc` cmdline 的方式判断，存在竞态——两个实例几乎同时启动时，
  先启动者的 `/proc` 条目 cmdline 可能尚未填充，导致双方都通过检查而并存。
  并发压测（同时启动 5 个实例）验证：全被拒绝并记日志，最终收敛为单实例。
- **`ctl.sh restart` 结束所有守护实例**：旧版本没有锁，可能残留多个，只杀 PIDF 记录的那个会漏。
  现在扫描并结束全部，等待真正退出（必要时 `kill -9`）。
- **`ctl.sh alive` / `restart` 不再只依赖 PIDF**：PIDF 过时或未及时写入时回退扫描 `/proc`
  （`find_daemon`），避免误报 dead。
- 扫描 `/proc` 时进程恰好退出导致 shell 报 `can't open .../cmdline`：改用
  `cat ... 2>/dev/null | tr`（原先 `tr < file` 的重定向错误不受命令级 `2>/dev/null` 抑制）。
- 锁的 `mkdir` 与写入 PID 之间存在窗口：检测到锁但 PID 文件为空时等待至多 10 秒再判定陈旧锁，
  避免把正在获取锁的实例误判为陈旧并抢占。

### 移除
- `status.sh`（v1.0 遗留，功能已被 `ctl.sh status` 完全取代，无任何引用）。
  已加入清理清单，升级后自动删除。

### 验证
| 项目 | 结果 |
|---|---|
| 清理机制 | 启动日志 `[run] clean:cleaned: status.sh`，文件确实被删除 ✓ |
| 单实例保护 | 并发启动 5 个实例 → 全部被拒（日志 `another instance alive`），收敛为 1 个 ✓ |
| restart 清残留 | 扫描并结束全部实例，返回新 PID，21 秒采样稳定单实例 ✓ |
| PIDF 过时 | 手动写入不存在的 PID → `alive` 回退扫描返回真实 PID ✓ |
| 功能回归 | `p0_max 3628800` / `p6_max 4608000`，曲线与充电曲线均正常 ✓ |

## [v2.0.0] — 2026-10-05

运行 + 充电双曲线温控。这是第一个可独立分发的版本。

### 新增
- **运行侧 CPU 频率曲线**（替代式）：写 `cpu_nolimit_temp` 豁免原厂 SS 表，
  由模块通过 `cpu-cluster0`/`cpu-cluster1` 冷却设备自行施加分级频率上限，成为唯一限频者。
  出厂默认 `420:3187200 460:2745600 500:2227200 540:1900800 570:0`（42°C 起逐级降，57°C 撤回原厂）。
- **体感温度自合成**：复现原厂 `VIRTUAL-SENSOR-FORMULA`（7 传感器加权 × 5 方位取最大）。
  实测该公式全设备仅在 `thermal-normal.conf` 定义一次、与场景无关，故硬编码内置。
- **充电侧电流曲线**：用 votable `curr_max` 的 `force_val` 覆盖选举值，
  自动钳位到 adapter 能力。出厂默认 `400:8000 450:5000 480:0`。
- **KernelSU WebUI 面板**（`webroot/`，`window.ksu.exec` 调 `ctl.sh`）：实时状态、
  曲线编辑 + 预设、运行/充电独立开关、保险丝调整、日志查看。**不监听任何端口**，天然仅本机可用。
- **配置热重载**：改 `config.conf` 后 2 秒内生效，无需重启。
- **`ctl.sh` 命令行工具**：`status / list / get / set / rt-curve / ch-curve / fuse / enable / log / alive / restart`。

### 保留
- 双保险丝（电池 48.0°C / CP die 85.0°C）+ 自动重新武装；触发时**同时**撤销运行曲线并恢复充电原厂。

### 修复（开发中实测抓到）
- 体感公式输出的 m°C 与 `battery/temp` 的 0.1°C 单位混用，导致算出 3598.6°C 直接命中撤回档。
- p6 冷即设备表 29 档、含 `4608000`/`4512000`（不在 `scaling_available_frequencies` 中）；
  按频率等价查表会让性能核多降一档，改为按同一 state 索引与 p0 同步。
- `trap` 缺 `exit`：`kill` 后守护仍继续循环，会遗留放宽状态。

### 已知问题
- `force_val` 的停充语义未钉死（标定时 SOC 98–99% 处于恒压段，无法区分"0=停充"与"0=无限制"），
  故"停充"一律用**回退原厂**实现。待低 SOC 复测。
- GPU 未纳入：满频档下 `cooling_device36` 仍被压在 5/17，官方 nolimits 场景同样不放 GPU。
- 曲线跨档未加迟滞（原厂 SS 表有 trig/clr 双阈值）。

### 实测
`body=35.5°C` → `p0_max 3628800` / `p6_max 4608000`（原厂 2745600 / 2438400）。

## [v1.0.0] — 2026-10-04

充电温控前端版本。
- 开机置 `wired_thermal_remove=1`，撤销该驱动全部 10 路热控投票。
- 保险丝：电池 48.0°C / CP die 85.0°C，自动重新武装，外部复位自动重置。
- 机制经实验 A / D / E 实证（跨过 41.4°C 崩落点、die 63.5→85.0°C/32s、亮屏限流同样解除）。
