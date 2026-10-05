#!/usr/bin/env bash
# 发布流程：校验版本一致性 -> 打包 zip -> 推送标签 -> 创建 GitHub Release（附 zip 与校验和）
#
# 用法:
#   scripts/release.sh              # 用 module/v2/module.prop 里的当前版本发布
#   scripts/release.sh --dry-run    # 只做校验与打包，不改动远端
#
# 前置: module/v2/module.prop 的 version 已 bump；CHANGELOG.md 已有对应章节；工作区干净。
set -euo pipefail

REPO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_DIR"

DRY_RUN=0
[ "${1:-}" = "--dry-run" ] && DRY_RUN=1

MODPROP=module/v2/module.prop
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

# 3. 已存在则拒绝
if git rev-parse "$TAG" >/dev/null 2>&1; then
  echo "ERR: 标签 $TAG 已存在（改 module.prop 版本号或删除旧标签）"; exit 1
fi

# 4. 同步远端：只要求 fast-forward（本地可领先，不可落后或分叉）
git fetch -q origin main
if ! git merge-base --is-ancestor origin/main HEAD; then
  echo "ERR: 本地 main 落后于 origin/main 或已分叉，先 pull/rebase"; exit 1
fi
AHEAD="$(git rev-list --count origin/main..HEAD)"
echo "OK: 可快进推送（本地领先 $AHEAD 个提交）"

# 5. 打包
python3 scripts/build_module_zip.py
ZIP="module/release/xiaomi17_charge_thermal_v${VER}.zip"
[ -f "$ZIP" ] || { echo "ERR: 未生成 $ZIP"; exit 1; }
( cd "$(dirname "$ZIP")" && sha256sum "$(basename "$ZIP")" > "$(basename "$ZIP").sha256" )
echo "OK: 已打包 $ZIP"

# 6. 提交产物
git add -A
if [ -n "$(git status --porcelain)" ]; then
  git commit -q -m "release: $TAG"
fi

if [ "$DRY_RUN" = 1 ]; then
  echo "== DRY-RUN: 跳过标签/推送/发布。产物: $ZIP"
  git reset -q --hard HEAD   # 演练不留改动
  exit 0
fi

git tag -a "$TAG" -m "$TAG"
echo "OK: 已创建标签 $TAG"

git push -q origin main
git push -q origin "$TAG"
echo "OK: 已推送 main 与 $TAG"

# 7. 生成 release notes（从 CHANGELOG 抽取该版本章节）
NOTES_FILE="$(mktemp)"
awk -v tag="$TAG" '
  $0 ~ "^## \\[" tag "\\]" {f=1; next}
  f && /^## \[/ {exit}
  f {print}
' CHANGELOG.md > "$NOTES_FILE"
{
  echo
  echo "---"
  echo
  echo "**安装包**：\`$(basename "$ZIP")\`（KernelSU / Magisk 通用，管理器 -> 模块 -> 从存储安装）"
  echo
  echo "**校验和**：见 \`$(basename "$ZIP").sha256\`"
  echo
  echo "**版本**：\`versionCode=$VCODE\`"
} >> "$NOTES_FILE"

gh release create "$TAG" \
  "$ZIP" "$ZIP.sha256" \
  --title "$TAG" \
  --notes-file "$NOTES_FILE" \
  --latest
rm -f "$NOTES_FILE"
echo "OK: GitHub Release $TAG 已发布"
gh release view "$TAG" --json tagName,name,isDraft,isPrerelease,assets \
  --template '{{.tagName}} latest={{.isLatest}}{{"\n"}}{{range .assets}}  {{.name}} ({{.size}} bytes){{"\n"}}{{end}}'
