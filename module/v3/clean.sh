#!/system/bin/sh
# 清理历史版本遗留文件。
#
# 背景：通过 KernelSU 管理器刷 zip 安装时，管理器会先清空模块目录再解压，不会残留；
# 但**原地升级**（直接覆盖文件、热切换守护）会留下旧版本独有的文件。
# 本脚本把"已知废弃文件"清单化，由三处调用，保证升级路径也干净：
#   1. customize.sh —— 安装时
#   2. xtcd         —— 守护每次启动时（覆盖原地升级后重启的场景；v3 起由 Go 守护按同一清单清理）
#   3. ctl.sh clean —— 手动即时清理
#
# 维护约定：某文件被新版本取代后，把文件名加入 OBSOLETE_FILES，
# 并在 CHANGELOG 对应版本里注明"移除 X（由 Y 取代）"。清单只增不减。
#
# 注意：只删本清单内明确列出的文件，不做"删除所有不在 zip 里的文件"这类扫描——
# 模块目录还可能存在 KernelSU 自身的合法文件（disable / skip_mount / sepolicy.rule 等）。

SELFDIR="$(dirname "$0")"
[ -n "${1:-}" ] && SELFDIR="$1"

OBSOLETE_FILES="
status.sh
run.sh
run_core.sh
run_layer.sh
webroot/style.css
webroot/ui.js
"

removed=""
for f in $OBSOLETE_FILES; do
  [ -n "$f" ] || continue
  if [ -e "$SELFDIR/$f" ]; then
    if rm -f "$SELFDIR/$f" 2>/dev/null; then
      removed="$removed $f"
    fi
  fi
done

[ -n "$removed" ] && echo "cleaned:$removed"
exit 0
