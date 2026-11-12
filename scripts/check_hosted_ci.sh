#!/usr/bin/env bash
# 当前提交（或给定提交）有没有在 GitHub 托管机上跑通过 ci.yml：有则退出 0，没有则退出 1 并给出补跑命令。
#
# 发布工作流 release.yml 跑在 GitHub 托管机上，本机与推送 CI 的 runner 都在 WSL 上，同一个提交两边的
# 检查结果可能不同；标签推上去撤不回。release.sh 在打标签前调用本脚本。
#
# 用法: scripts/check_hosted_ci.sh [<commit>]
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

SHA="$(git rev-parse --verify "${1:-HEAD}^{commit}")"
IDS="$(gh run list --workflow ci.yml --commit "$SHA" --status success --limit 20 --json databaseId --jq '.[].databaseId')"
for id in $IDS; do
  # 托管机上的 job 不带 self-hosted 标签。
  hosted="$(gh api "repos/{owner}/{repo}/actions/runs/$id/jobs" \
    --jq '.jobs | length > 0 and all(.[]; (.labels | index("self-hosted")) == null)')"
  if [ "$hosted" = true ]; then
    echo "OK: 提交 ${SHA:0:7} 已在 GitHub 托管机上跑通过 ci.yml（运行 $id）"
    exit 0
  fi
done
{
  echo "ERR: 提交 ${SHA:0:7} 还没有在 GitHub 托管机上跑通过 ci.yml。"
  echo "     先把它推送到 origin 的 main，再运行: gh workflow run ci.yml --ref main -f gate_runner=github-hosted"
  echo "     等该运行成功后重试。"
} >&2
exit 1
