# 发布流程

版本号以 `module/v2/module.prop` 为唯一来源，`versionCode` 单调递增（v2.0.0 = 2000）。
每个 release 附一个可刷入 zip 与 sha256 校验和。

## 标准流程

```sh
# 1. 改代码 / 更新 module/v2/module.prop 的 version 与 versionCode
# 2. 在 CHANGELOG.md 顶部加 "## [vX.Y.Z] — YYYY-MM-DD" 章节
# 3. 提交
git add -A && git commit -m "..."

# 4. 一键发布（校验 -> 打包 -> 推送标签 -> 创建 Release）
scripts/release.sh

# 只演练不改动远端
scripts/release.sh --dry-run
```

`scripts/release.sh` 会依次校验并执行：

| 步骤 | 检查 / 动作 |
|---|---|
| 1 | `CHANGELOG.md` 必须有 `## [<tag>]` 章节 |
| 2 | 工作区必须干净（无未提交改动） |
| 3 | 标签不得已存在 |
| 4 | 本地 `main` 必须与 `origin/main` 一致 |
| 5 | 调 `scripts/build_module_zip.py` 打包到 `module/release/`（已 gitignore），并生成 `.sha256` |
| 6 | 确认打包未改动工作区（产物不入库），创建附注标签 |
| 7 | 推送 `main` + 标签，`gh release create --latest` 附 zip/校验和，notes 从 CHANGELOG 提取 |

任一步失败即中止，不会留下半成品（校验都在推送之前完成，失败时远端未被触碰）。

## 产物位置

`module/release/xiaomi17_charge_thermal_v<版本>.zip` 与同名 `.sha256` —— 这是**临时构建输出**，
已被 `.gitignore` 排除，**不入库**。正式分发以 GitHub Release 资产为准
（云端已有完整历史，本地重复保留没有意义且会污染仓库）。

需要重新取用时：直接 `gh release download <tag>`，或重新跑一次构建脚本。

zip 根目录结构（KernelSU / Magisk 通用，无需 META-INF）：

```
module.prop  service.sh  action.sh  uninstall.sh
run.sh  ctl.sh  customize.sh  config.default.conf  webroot/index.html
```

## 版本号约定

- `versionCode` = `主*1000 + 次*100 + 修*10`（v2.0.0 = 2000，v2.1.0 = 2100）
- 破坏性变更（如更换限频杠杆、配置键改名）才进主版本，并在 CHANGELOG 里写明迁移方式

## 关于 GitHub Actions

当前 token 只有 `repo`/`gist`/`read:org` 三个 scope，**没有 `workflow`**，
因此无法向仓库推送 `.github/workflows/*`。CI 自动打包与发布暂不可用，
发布由本地 `scripts/release.sh` 完成（可复现，脚本本身纳入版本控制）。

若之后需要 CI：给 token 加 `workflow` scope，再加一个 tag 触发的 workflow，
复用 `scripts/build_module_zip.py` 打包并 `gh release upload` 即可。

## 分发到设备

```sh
# 构建后推到手机 Download（需 Debian 环境可见 /workspace/mounts）
cp module/release/xiaomi17_charge_thermal_v<版本>.zip \
   /workspace/mounts/data/local/tmp/
# Android 侧再落到用户可见目录
cp /data/local/tmp/xiaomi17_charge_thermal_v<版本>.zip /storage/emulated/0/Download/
```

刷入：KernelSU 管理器 → 模块 → 从存储安装 → 选择 zip → 重启。

## 回滚

```sh
# 临时停用（保留文件与配置）
sh /data/adb/modules/xiaomi17_charge_thermal/ctl.sh enable 0

# 恢复旧版文件（示例：回 v1.0）
cp -a /data/local/tmp/thermal_work/v2/backup_v1/. \
      /data/adb/modules/xiaomi17_charge_thermal/

# 或卸载模块（uninstall.sh 会撤销曲线并恢复原厂保护）
```

`cpu_nolimit_temp` 与 `wired_thermal_remove` 在重启后都会归零，回到原厂行为。

## CI 自动发布

`.github/workflows/release.yml` 在以下情况触发：

- 推送 `v*` 标签（正常路径）
- 手动 `workflow_dispatch`（可指定标签，留空则用 `module.prop` 当前版本）

流程：校验 CHANGELOG 章节 → `build_module_zip.py` 打包 → 生成 `.sha256` →
`release_notes.py` 生成说明 → 幂等创建/更新 Release（`--latest`）。

**与本地 `release.sh` 的关系**：两条路径产出相同（打包脚本确定性，zip 字节一致），
且发布步骤都幂等（存在则 `upload --clobber` + `edit`），因此谁先执行都不会冲突。
本地脚本适合无 CI 或需要即时发布时使用。

### CI 状态：已启用并实测通过

2026-10-05 已为 token 添加 `workflow` scope（`gh auth refresh -h github.com -s workflow`），
workflow 推送至 `.github/workflows/release.yml`。

`ci/release.yml` 保留作为模板源，两者内容应保持一致（改动时记得同步复制）。

#### 版本解析规则
按优先级取值，并强制与 `module.prop` 一致：

1. 手动 `workflow_dispatch` 输入的 `tag`
2. tag 推送触发时实际推送的标签（`github.ref_name`）
3. 回退：`module/v2/module.prop` 的 `version`

解析出的版本若与 `module.prop` 不一致则**直接失败**，防止打出错配的包
（例如标签 v2.0.2 但 module.prop 还是 2.0.1）。

#### 实测记录（2026-10-05）

| 场景 | 结果 |
|---|---|
| `workflow_dispatch`（指定 v2.0.1） | 全 12 步 success 通过 |
| tag 推送（`event=push`） | 版本解析 `标签: v2.0.1  module.prop: 2.0.1`，全步 success 通过 |
| 幂等更新（Release 已存在） | 上传资产 `--clobber` + 更新说明 + `--latest` 通过 |
| 草稿态 Release | `--draft=false` 转为正式 通过 |
| 构建可复现性 | CI 构建产物与本地构建 **sha256 完全一致**（`c6daba3a…`）通过 |

#### 调试中修掉的两个问题（均为实跑暴露）

1. **`sha256sum *.zip > *.zip.sha256` 报 `ambiguous redirect`**
   `module/release/` 里同时存在历史版本的 `.zip` 与 `.zip.sha256`，
   glob 会展开出多个文件名，Bash 不允许重定向到多目标。
   → 改为显式文件名 `sha256sum "$ZIP" > "$ZIP.sha256"`。

2. **草稿态 Release 无法设置 `--latest`**：`HTTP 422: Latest release cannot be draft or prerelease`
   触发条件：手动建过草稿，或**标签被删除时 GitHub 会把已发布 Release 自动转为草稿**。
   → 幂等分支改为 `gh release edit --draft=false --notes-file … --latest`
   （对非草稿 Release 是无副作用的空操作）。

> 历史记录：在此之前 token 只有 `repo,gist,read:org`，推送 workflow 文件会被拒绝：
> ```
> ! [remote rejected] main -> main
>   (refusing to allow an OAuth App to create or update workflow
>    `.github/workflows/release.yml` without `workflow` scope)
> ```
> 那时用模板 + 手动复制的替代方案，避免 `release.sh` 的 `git add -A` 被卡死。
