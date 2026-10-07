#!/system/bin/sh
# 原地部署模块 ZIP（设备端，需 root；用户要求时使用，不重启手机）
# usage: deploy_inplace.sh <zip> <sha256>
# 校验 ZIP 的 SHA-256 -> 解包到临时目录 -> cp -a 备份模块目录到 /data/local/tmp/eta/module-backup-<时间>
# -> 逐文件覆盖（.sh 755，其余 644）并 cmp -> 删除载荷目录中 ZIP 未含的旧文件与 customize.sh -> ctl.sh restart。
# 不改用户配置；部署后由调用者读回 state.txt 与 engine.log。回滚：用备份目录同法覆盖后 restart。
set -e
Z="$1"; S="$2"
M=/data/adb/modules/xiaomi17_charge_thermal
got=$(sha256sum "$Z" | cut -d' ' -f1)
[ "$got" = "$S" ] || { echo "SHA mismatch $got"; exit 1; }
TS=$(date +%Y%m%d-%H%M%S)
T=/data/local/tmp/eta/unz-$TS
B=/data/local/tmp/eta/module-backup-$TS
mkdir -p "$T"
busybox unzip -q -o "$Z" -d "$T"
cp -a "$M" "$B"
echo "backup=$B"
cd "$T"
n=0; bad=0
for f in $(find . -type f | sed 's#^\./##'); do
  case "$f" in META-INF/*|customize.sh) continue;; esac
  mkdir -p "$M/$(dirname "$f")"
  cp -f "$f" "$M/$f"
  case "$f" in *.sh) chmod 755 "$M/$f";; *) chmod 644 "$M/$f";; esac
  cmp -s "$f" "$M/$f" || { echo "CMP FAIL $f"; bad=$((bad+1)); }
  n=$((n+1))
done
rm -f "$M/customize.sh"
echo "copied=$n bad=$bad"
# 删除模块目录中 zip 未含的旧载荷文件（仅 thermal*/ 子目录）
for d in thermal thermal-nogpu; do
  [ -d "$M/$d" ] || continue
  for f in "$M/$d"/*; do
    b=${f#$M/}
    [ -f "$T/$b" ] || { echo "stale $b"; rm -f "$f"; }
  done
done
rm -rf "$T"
sh "$M/ctl.sh" restart
