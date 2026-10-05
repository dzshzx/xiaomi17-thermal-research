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
| 5 | 调 `scripts/build_module_zip.py` 打包，并生成 `.sha256` |
| 6 | 提交产物、创建附注标签 |
| 7 | 推送 `main` + 标签，`gh release create --latest` 附 zip/校验和，notes 从 CHANGELOG 提取 |

任一步失败即中止，不会留下半成品（打包在提交之前完成，失败时远端未被触碰）。

## 产物位置

- `module/release/xiaomi17_charge_thermal_v<版本>.zip` —— 刷入包（纳入版本控制，便于追溯与直取）
- `module/release/xiaomi17_charge_thermal_v<版本>.zip.sha256`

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

### 已知限制：需要 `workflow` scope

GitHub 规则：用 OAuth token 创建或更新 `.github/workflows/` 下的文件，
token 必须具备 `workflow` scope。当前 token scope 为 `repo,gist,read:org`，
**缺少 `workflow`**，因此推送 workflow 文件会被拒绝：

```
! [remote rejected] main -> main
  (refusing to allow an OAuth App to create or update workflow
   `.github/workflows/release.yml` without `workflow` scope)
```

为确保 `release.sh` 不受阻（它用 `git add -A`，会连带推送失败），
workflow 目前以**模板**形式存放于 `ci/release.yml`，未放在 `.github/workflows/` 下。

解决办法（二选一）：

```sh
# 方式一：为 token 加 scope（需在浏览器完成 device flow 授权）
gh auth refresh -h github.com -s workflow

# 方式二：在 GitHub 网页端手动创建
#   仓库 -> Add file -> Create new file
#   路径填 .github/workflows/release.yml
#   内容取自 ci/release.yml
```

授权完成后执行以下命令启用 CI：

```sh
mkdir -p .github/workflows && cp ci/release.yml .github/workflows/release.yml
git add .github && git commit -m "ci: 启用 GitHub Actions 自动发布" && git push
```

启用后 `ci/release.yml` 保留作为模板源，两者内容应保持一致。
