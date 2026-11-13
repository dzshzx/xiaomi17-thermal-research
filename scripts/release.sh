#!/usr/bin/env bash
# 发布流程：校验版本一致性 -> 打包 zip -> 推送标签 -> 创建 GitHub Release（附 zip 与校验和）
#
# 用法:
#   scripts/release.sh              # 用 module/v3/module.prop 里的当前版本发布
#   scripts/release.sh --dry-run    # 只做校验与打包，不改动远端
#
# 前置: module/v3/module.prop 的 version 已 bump；CHANGELOG.md 已有对应章节；工作区干净；该提交已推送并在 GitHub 托管机上
#       跑通过 ci.yml（scripts/check_hosted_ci.sh）；本机 Go 工具链等于 module/v3/daemon/go.mod 的 go 行（build_daemon.sh 断言）。
set -euo pipefail

REPO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_DIR"

DRY_RUN=0
[ "${1:-}" = "--dry-run" ] && DRY_RUN=1

MODPROP=module/v3/module.prop
get() { sed -n "s/^$1=//p" "$MODPROP" | head -1; }
RAWVER="$(get version)"; VCODE="$(get versionCode)"
[ -n "$RAWVER" ] || { echo "ERR: 读不到 version"; exit 1; }
VER="${RAWVER#v}"          # 规范化：不带前缀，用于文件名与校验
TAG="v$VER"                # 标签统一带 v
[ -n "$VCODE" ] || { echo "ERR: 读不到 versionCode"; exit 1; }

echo "== 目标版本: $RAWVER -> 规范化 $VER (versionCode=$VCODE) tag=$TAG"

# 1. 版本一致性
if ! grep -q "^## \[$TAG\]" CHANGELOG.md; then
  echo "ERR: CHANGELOG.md 缺少 '## [$TAG]' 章节，先补更新日志"; exit 1
fi
echo "OK: CHANGELOG 有 $TAG 章节"

# 2. 工作区干净
if [ -n "$(git status --porcelain)" ]; then
  echo "ERR: 工作区不干净，先提交"; git status --short; exit 1
fi
echo "OK: 工作区干净"

# 3. 只能在 main 分支发布：标签打在 HEAD、推送的是本地 main，两者必须是同一个提交
BRANCH="$(git symbolic-ref -q --short HEAD || true)"
if [ "$BRANCH" != main ]; then
  echo "ERR: 当前不在 main 分支（${BRANCH:-分离头指针}），切到 main 再发布"; exit 1
fi
echo "OK: 当前分支 main"

# 4. 这个提交已在 GitHub 托管机上跑通过 ci.yml。发布工作流跑在托管机上，本机与推送 CI 的 runner 在 WSL 上，
#    同一个提交两边的检查结果可能不同；标签推上去撤不回，所以打标签前先要有一次托管机上的成功运行。
bash scripts/check_hosted_ci.sh

# 5. 已存在则拒绝（本地与远端都查）
if git rev-parse -q --verify "refs/tags/$TAG" >/dev/null 2>&1; then
  echo "ERR: 本地标签 $TAG 已存在（改 module.prop 版本号或删除旧标签）"; exit 1
fi
if [ -n "$(git ls-remote --tags origin "refs/tags/$TAG" 2>/dev/null)" ]; then
  echo "ERR: 远端标签 $TAG 已存在"; exit 1
fi

# 6. 同步远端：只要求 fast-forward（不可落后或分叉；经第 4 步，HEAD 已经推送过）
git fetch -q origin main
if ! git merge-base --is-ancestor origin/main HEAD; then
  echo "ERR: 本地 main 落后于 origin/main 或已分叉，先 pull/rebase"; exit 1
fi
AHEAD="$(git rev-list --count origin/main..HEAD)"
echo "OK: 可快进推送（本地领先 $AHEAD 个提交）"

# 7. 离线检查：任何一项失败都不打标签、不推送（标签推上去之后发布工作流还会再跑一遍，那时失败已撤不回）
echo "== 离线检查"
bash scripts/verify.sh --quiet

# 8. 构建守护二进制并打包（二进制须出自本提交且工作区干净，CI 对标签构建再核对一次）
bash scripts/build_daemon.sh
go -C module/v3/daemon run ./cmd/release zip
ZIP="module/release/xiaomi17_charge_thermal_v${VER}.zip"
[ -f "$ZIP" ] || { echo "ERR: 未生成 $ZIP"; exit 1; }
( cd "$(dirname "$ZIP")" && sha256sum "$(basename "$ZIP")" > "$(basename "$ZIP").sha256" )
echo "OK: 已打包 $ZIP"

# 9. 打包产物不入库：本地仅作临时构建输出，正式分发以 GitHub Release 资产为准
if [ -n "$(git status --porcelain)" ]; then
  echo "ERR: 打包过程改动了工作区（应保持干净）："
  git status --short
  exit 1
fi

if [ "$DRY_RUN" = 1 ]; then
  echo "== DRY-RUN: 跳过标签/推送/发布。产物: $ZIP"
  exit 0
fi

git tag -a "$TAG" -m "$TAG"
echo "OK: 已创建标签 $TAG"

git push -q origin main
git push -q origin "$TAG"
echo "OK: 已推送 main 与 $TAG"

# 10. 发布（CI 可能已先建好 Release：此时只更新说明，资产以 CI 按标签构建的为准）
NOTES_FILE="$(mktemp)"
go -C module/v3/daemon run ./cmd/release notes "$TAG" > "$NOTES_FILE"

if gh release view "$TAG" >/dev/null 2>&1; then
  echo "OK: Release $TAG 已存在（CI 已发布），只更新说明；资产保持 CI 构建版本"
  # --draft=false：草稿态无法设置 --latest（HTTP 422）；标签被删时 GitHub 会把 Release 转为草稿
  gh release edit "$TAG" --draft=false --notes-file "$NOTES_FILE" --latest
else
  gh release create "$TAG" "$ZIP" "$ZIP.sha256" \
    --title "$TAG" --notes-file "$NOTES_FILE" --latest
fi
rm -f "$NOTES_FILE"
echo "OK: GitHub Release $TAG 已发布"
gh release view "$TAG" --json tagName,name,isDraft,isPrerelease,assets \
  --template '{{.tagName}} latest={{.isLatest}}{{"\n"}}{{range .assets}}  {{.name}} ({{.size}} bytes){{"\n"}}{{end}}'
