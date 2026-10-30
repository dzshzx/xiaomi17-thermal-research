#!/system/bin/sh
# 原地部署模块 ZIP（设备端，需 root；用户要求时使用，不重启手机）
# usage: deploy_inplace.sh <zip> <sha256>
# 校验 ZIP 的 SHA-256 -> 解包到临时目录 -> cp -a 备份模块目录到 <工作目录>/module-backup-<时间> 并逐文件核对
# -> 逐文件覆盖（.sh 与 xtcd 755，其余 644）并 cmp -> 删除载荷目录中 ZIP 未含的旧文件与 customize.sh -> ctl.sh restart。
# 任何复制或 cmp 失败：不重启守护，按备份把模块目录逐文件恢复并核对。
#   退出码 0 = 部署并已重启；1 = 未部署（校验\解包\备份失败，或失败后已回滚并核对一致）；
#   2 = 回滚未确认，模块目录可能是新旧混合，不要重启守护或手机，按输出的备份目录手动恢复；
#   3 = 文件已全部更新并核对，但守护重启未确认（新版本已在磁盘上，不是“未部署”）。
# 覆盖期间旧守护仍在运行：守护已在内存中，但它每轮会读取配置层载荷与清单，替换中途可能被判为
# 载荷不符而暂时撤下配置层（阈值回 95°C），重启或下一次复核后恢复。回滚成功后无需重启。
# 覆盖正在运行的 xtcd 二进制：cp -f 会先截断再写入，内核对运行中的程序文件返回 ETXTBSY；
# 为此 xtcd 先复制到同目录临时名再 mv 覆盖（新 inode，旧进程继续用旧 inode）。
# 不改用户配置；部署后由调用者读回 state.txt 与 engine.log。
# XTC_DEPLOY_MOD / XTC_DEPLOY_WORK 仅供离线测试（scripts/test_deploy_inplace.py）指向临时目录。
Z="$1"; S="$2"
M=${XTC_DEPLOY_MOD:-/data/adb/modules/xiaomi17_charge_thermal}
W=${XTC_DEPLOY_WORK:-/data/local/tmp/eta}
[ -n "$Z" ] && [ -n "$S" ] || { echo "usage: deploy_inplace.sh <zip> <sha256>"; exit 1; }
[ -d "$M" ] || { echo "模块目录不存在: $M"; exit 1; }
got=$(sha256sum "$Z" 2>/dev/null | cut -d' ' -f1)
[ "$got" = "$S" ] || { echo "SHA mismatch ${got:-unreadable}"; exit 1; }
TS=$(date +%Y%m%d-%H%M%S)
T=$W/unz-$TS
B=$W/module-backup-$TS
mkdir -p "$T" || { echo "无法创建临时目录 $T"; exit 1; }
busybox unzip -q -o "$Z" -d "$T" || { rm -rf "$T"; echo "解包失败，模块未改动"; exit 1; }
# ZIP 根目录必须就是本模块（嵌套一层目录的 ZIP 会把文件写进子目录、module.prop 不变却照样重启）
if [ ! -f "$T/xtcd" ] || ! grep -qx 'id=xiaomi17_charge_thermal' "$T/module.prop" 2>/dev/null; then
  rm -rf "$T"; echo "ZIP 结构不对：根目录没有本模块的 module.prop/xtcd，模块未改动"; exit 1
fi

files_of() { ( cd "$1" && find . -type f ) | sed 's#^\./##'; }
# $1 与 $2 两个目录的文件集合与内容完全一致才返回 0
same_tree() {
  [ -d "$1" ] && [ -d "$2" ] || return 1   # 任一目录不存在不能当作"空对空一致"
  for f in $(files_of "$1"); do cmp -s "$1/$f" "$2/$f" || return 1; done
  for f in $(files_of "$2"); do [ -f "$1/$f" ] || return 1; done
  return 0
}
cp -a "$M" "$B" 2>/dev/null && same_tree "$M" "$B" || { rm -rf "$T"; echo "备份未确认，模块未改动: $B"; exit 1; }
echo "backup=$B"

# 失败后按备份恢复：覆盖备份里的文件、删除备份里没有的文件，再整体核对
rollback() {
  [ -d "$B" ] || return 1   # 备份不见了：不能按"备份里没有"删光模块目录
  for f in $(files_of "$B"); do
    mkdir -p "$M/$(dirname "$f")"
    cp -af "$B/$f" "$M/$f" 2>/dev/null
  done
  for f in $(files_of "$M"); do [ -f "$B/$f" ] || rm -f "$M/$f"; done
  same_tree "$B" "$M"
}
fail() {
  echo "部署失败：$1；未重启守护"
  rm -rf "$T"
  if rollback; then
    echo "已回滚到部署前文件并逐文件核对一致（备份保留在 $B）"
    exit 1
  fi
  echo "回滚未确认：模块目录可能新旧混合。不要重启守护或手机，从 $B 手动恢复后核对"
  exit 2
}

n=0; bad=0
for f in $(files_of "$T"); do
  case "$f" in META-INF/*|customize.sh) continue;; esac
  mkdir -p "$M/$(dirname "$f")" || fail "无法创建目录 $(dirname "$f")"
  if [ "$f" = xtcd ]; then
    cp -f "$T/$f" "$M/.xtcd.new" && mv -f "$M/.xtcd.new" "$M/$f" || fail "复制 $f 失败"
  else
    cp -f "$T/$f" "$M/$f" || fail "复制 $f 失败"
  fi
  case "$f" in *.sh|xtcd) _mode=755;; *) _mode=644;; esac
  chmod "$_mode" "$M/$f" || fail "设置 $f 权限失败"
  cmp -s "$T/$f" "$M/$f" || { echo "CMP FAIL $f"; bad=$((bad+1)); }
  n=$((n+1))
done
echo "copied=$n bad=$bad"
[ "$bad" = 0 ] || fail "$bad 个文件复制后与 ZIP 不一致"
rm -f "$M/customize.sh"
# v2 的 shell 守护文件不在 v3 包里：原地升级时一并删除（与 clean.sh 的废弃清单一致）
for f in run.sh run_core.sh run_layer.sh; do
  [ -f "$M/$f" ] && [ ! -f "$T/$f" ] && { echo "stale $f"; rm -f "$M/$f" || fail "删除旧文件 $f 失败"; }
done
# 删除模块目录中 zip 未含的旧载荷文件（仅 thermal*/ 子目录）
for d in thermal thermal-nogpu thermal-nochg thermal-nogpu-nochg; do
  [ -d "$M/$d" ] || continue
  for f in "$M/$d"/*; do
    [ -f "$f" ] || continue
    b=${f#$M/}
    [ -f "$T/$b" ] || { echo "stale $b"; rm -f "$f" || fail "删除旧文件 $b 失败"; }
  done
done
rm -rf "$T"
sh "$M/ctl.sh" restart && exit 0
echo "文件已更新为新版本并核对一致，但守护重启未确认；备份保留在 $B。可再执行 sh $M/ctl.sh restart，或按备份恢复"
exit 3
