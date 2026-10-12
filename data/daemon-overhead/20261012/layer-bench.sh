#!/system/bin/sh
D=$1
case "$D" in /data/local/tmp/eta/daemon-overhead-*/layer-fixture) ;; *) exit 2;; esac
SELFDIR="$D/mod"; DATA="$D/data"; TM="$D/tm"
XTC_LAYER_DST="$D/dst"; XTC_LAYER_ODM="$D/odm"; XTC_LAYER_PEER="$D/no-peer"
log() { echo "$*" >> "$D/log"; }
setprop() { echo UNEXPECTED_setprop >&2; return 1; }
chattr() { :; }; restorecon() { :; }; chown() { :; }
# ============ 配置层（mi_thermald 覆盖目录） ============
# 两套载荷，均由原厂 /odm/etc 解码后裁剪、其余字节不变，各带 manifest.txt（文件名 原厂SHA-256 载荷SHA-256）：
#   thermal/              只删 device=dynamic_ttj 段
#   thermal-nogpu/        另删专用 GPU monitor 段（device=gpu）；BCL 等混合保护段保留
#   thermal-nochg/        另删原厂按机身温度压充电的段（monitor/device=battery 与 sic/device=thermal_fcc_override）；无线充电段保留
#   thermal-nogpu-nochg/  同时删 GPU 段与充电段
# 载荷集名：base | nogpu | nochg | nogpu-nochg
# 只在原厂文件逐一匹配、目标目录为空或只含本模块文件时写入；从不覆盖或删除他人文件。
# 应用时把两套清单合并存到数据目录，模块目录消失或卸载时仍能按哈希撤下自己的文件。
# 数据目录清单同时保留目标目录中仍存在的旧载荷条目：载荷升级（输出哈希变化）后旧文件仍认作本模块所有，
# 被新载荷覆盖或撤下后才从清单中去掉。
LAYER_DST=${XTC_LAYER_DST:-/data/vendor/thermal/config}
LAYER_ODM=${XTC_LAYER_ODM:-/odm/etc}
LAYER_PEER=${XTC_LAYER_PEER:-/data/adb/modules/Eclipse}
LAYER_MAN="$DATA/layer.manifest"
LAYER=off; LAYER_SET=""
sha_of() { sha256sum "$1" 2>/dev/null | cut -d' ' -f1; }
thermald_restart() {
  _old=$(pidof mi_thermald 2>/dev/null)
  setprop ctl.restart mi_thermald 2>/dev/null
  _w=0
  while [ $_w -lt 20 ]; do
    sleep 0.5; _w=$((_w+1))
    _new=$(pidof mi_thermald 2>/dev/null)
    [ -n "$_new" ] && [ "$_new" != "$_old" ] && return 0
  done
  return 1
}
LAYER_SETS="base nogpu nochg nogpu-nochg"
layer_set_dir() { case "$1" in base|'') echo "$SELFDIR/thermal" ;; *) echo "$SELFDIR/thermal-$1" ;; esac; }
layer_mod_manifests() { # 模块目录中现有的载荷清单
  _u=""
  for _m in "$SELFDIR/thermal/manifest.txt" "$SELFDIR/thermal-nogpu/manifest.txt" "$SELFDIR/thermal-nochg/manifest.txt" "$SELFDIR/thermal-nogpu-nochg/manifest.txt"; do
    [ -f "$_m" ] && _u="$_u $_m"
  done
  echo $_u
}
layer_manifests() { # 所有权依据：模块清单 + 数据目录记录（含尚未撤下的旧载荷）
  _u=$(layer_mod_manifests)
  [ -f "$LAYER_MAN" ] && _u="$_u $LAYER_MAN"
  echo $_u
}
layer_owned() { # 目标目录中哈希与任一清单的载荷哈希一致的文件名（每个文件只列一次）
  _ms=$(layer_manifests); [ -n "$_ms" ] || return 0
  {
    cat $_ms 2>/dev/null | sed 's/^/M /'
    for _f in "$LAYER_DST"/*; do
      [ -f "$_f" ] || continue
      echo "D ${_f##*/} $(sha_of "$_f")"
    done
  } | awk '$1=="M" {own[$2" "$4]=1; next} $1=="D" && (($2" "$3) in own) {print $2}'
}
layer_record() { # 写数据目录清单：当前模块清单 + 目标目录中仍存在的旧条目
  _ms=$(layer_mod_manifests)
  {
    [ -n "$_ms" ] && cat $_ms
    if [ -f "$LAYER_MAN" ]; then
      while read -r _name _src _out; do
        [ -n "$_name" ] || continue
        [ -f "$LAYER_DST/$_name" ] && [ "$(sha_of "$LAYER_DST/$_name")" = "$_out" ] && echo "$_name $_src $_out"
      done < "$LAYER_MAN"
    fi
  } | sort -u 2>/dev/null > "$LAYER_MAN.tmp" || { rm -f "$LAYER_MAN.tmp" 2>/dev/null; return 1; }
  # 目标被目录或其他非普通文件占住时 mv 会把临时文件移进去而“成功”：先拒绝，再核对落盘内容
  if [ -e "$LAYER_MAN" ] && { [ ! -f "$LAYER_MAN" ] || [ -L "$LAYER_MAN" ]; }; then
    rm -f "$LAYER_MAN.tmp" 2>/dev/null; return 1
  fi
  [ -s "$LAYER_MAN.tmp" ] || { rm -f "$LAYER_MAN.tmp" 2>/dev/null; return 1; }
  _rh=$(sha_of "$LAYER_MAN.tmp")
  mv -f "$LAYER_MAN.tmp" "$LAYER_MAN" 2>/dev/null || { rm -f "$LAYER_MAN.tmp" 2>/dev/null; return 1; }
  [ -f "$LAYER_MAN" ] && [ ! -L "$LAYER_MAN" ] && [ "$(sha_of "$LAYER_MAN")" = "$_rh" ]
}
layer_match() { # $1=清单：目标目录中哈希与该清单一致的文件数
  _n=0
  [ -f "$1" ] || { echo 0; return; }
  while read -r _name _src _out; do
    [ -n "$_name" ] || continue
    [ -f "$LAYER_DST/$_name" ] && [ "$(sha_of "$LAYER_DST/$_name")" = "$_out" ] && _n=$((_n+1))
  done < "$1"
  echo $_n
}
layer_owned_count() { layer_owned | wc -l | tr -d ' '; }
layer_is_ours() { # $1=文件名 $2=哈希
  for _m in $(layer_manifests); do
    awk -v n="$1" -v h="$2" '$1==n && $3==h {f=1} END{exit !f}' "$_m" && return 0
  done
  return 1
}
# 撤下后的恢复确认：dynamic_tj 读回 95000、mi_thermald 重启确认。任一未确认就保留待恢复，
# 调用方报 error:restore 并 30 秒重试，不能报 off/skip（文件已删、所有权已清，之后不会再有人补做）。
# 阈值回写每次重试都做；服务重启每次最多阻塞主循环约 10 秒，连续失败按重试机会退避：
# 第 n 次失败后跳过 0/1/3/7/9 次机会（间隔约 30/60/120/240/300 秒封顶），避免反复阻塞或反复重启服务。
# 接管后服务重启未确认同样记为待重启（LAYER_RS_TD=1），按同一退避补做；此时文件已放好、服务尚未重载。
# 待恢复标记落盘到 $LAYER_PEND：守护被重启（ctl restart、原地部署、崩溃）后新实例读回补做。
# 服务重启最长阻塞约 10 秒，期间收到 TERM 会在当前命令后退出：删除或放入服务要加载的文件之前，
# 先把"需要重启"记为待办并落盘（layer_td_hold），退出清理再落盘一次，新实例才能补重启。
LAYER_RS_DTJ=0; LAYER_RS_TD=0; LAYER_RS_N=0; LAYER_RS_WAIT=0
LAYER_PEND="$DATA/layer.pending"
LAYER_FRESH=""   # 本轮新放（目标原本不存在）、服务还没加载过的文件：撤下它们不需要重启服务
layer_rs_td_new() { # 删掉了服务已加载的文件：需要重启。已在待重启时沿用现有退避，不清零计数
  [ "$LAYER_RS_TD" = 1 ] && return 0
  LAYER_RS_TD=1; LAYER_RS_N=0; LAYER_RS_WAIT=0
}
layer_td_try() { # 有待重启时按退避尝试一次；没有待办或重启确认返回 0
  [ "$LAYER_RS_TD" = 1 ] || return 0
  if [ "$LAYER_RS_WAIT" -gt 0 ]; then LAYER_RS_WAIT=$((LAYER_RS_WAIT-1)); return 1; fi
  if thermald_restart; then LAYER_RS_TD=0; LAYER_RS_N=0; return 0; fi
  LAYER_RS_N=$((LAYER_RS_N+1))
  case "$LAYER_RS_N" in 1) LAYER_RS_WAIT=0 ;; 2) LAYER_RS_WAIT=1 ;; 3) LAYER_RS_WAIT=3 ;; 4) LAYER_RS_WAIT=7 ;; *) LAYER_RS_WAIT=9 ;; esac
  log "layer: mi_thermald restart not confirmed (attempt $LAYER_RS_N); next attempt in ~$(( (LAYER_RS_WAIT+1)*30 ))s"
  return 1
}
layer_restore() {
  if [ "$LAYER_RS_DTJ" = 1 ]; then
    if dyntj_write "$TJ_FACTORY"; then LAYER_RS_DTJ=0; else log "layer: dynamic_tj $TJ_FACTORY not confirmed after revert; will retry"; fi
  fi
  layer_td_try
  [ "$LAYER_RS_DTJ" = 0 ] && [ "$LAYER_RS_TD" = 0 ]
}
layer_pend_save() { # 有待恢复就落盘，全部确认后删除；内容不变不重写
  if [ "$LAYER_RS_DTJ$LAYER_RS_TD" = 00 ]; then
    [ -e "$LAYER_PEND" ] && rm -f "$LAYER_PEND" 2>/dev/null
    return 0
  fi
  _pv="dtj=$LAYER_RS_DTJ td=$LAYER_RS_TD"
  [ "$(cat "$LAYER_PEND" 2>/dev/null)" = "$_pv" ] && return 0
  echo "$_pv" > "$LAYER_PEND" 2>/dev/null || log "layer: cannot save pending restore to $LAYER_PEND"
}
layer_td_hold() { # 即将改动服务已加载或要加载的文件：先记为待重启并落盘；之前的待重启状态存在 _hold
  _hold="$LAYER_RS_TD $LAYER_RS_N $LAYER_RS_WAIT"
  layer_rs_td_new; layer_pend_save
}
layer_td_unhold() { # $1=_hold：实际没有改动服务要加载的文件，回到预记之前的状态（磁盘由下次落盘更正）
  set -- $1; LAYER_RS_TD=$1; LAYER_RS_N=$2; LAYER_RS_WAIT=$3
}
layer_pend_load() { # 启动时读回上一实例没确认的恢复：按待恢复处理，首轮同步时补做
  [ -f "$LAYER_PEND" ] || return 0
  _pv=$(cat "$LAYER_PEND" 2>/dev/null)
  case "$_pv" in *dtj=1*) LAYER_RS_DTJ=1 ;; esac
  case "$_pv" in *td=1*) LAYER_RS_TD=1 ;; esac
  [ "$LAYER_RS_DTJ$LAYER_RS_TD" = 00 ] && { rm -f "$LAYER_PEND" 2>/dev/null; return 0; }
  LAYER="error:restore"
  log "layer: pending restore from previous run ($_pv)"
}
layer_tmp_clean() { rm -f "$LAYER_DST"/.xtc.*.tmp 2>/dev/null; }   # 复制中断留下的本模块临时文件
layer_out() { # $1 = 撤下/跳过后的目标状态；恢复未确认则报 error:restore
  if layer_restore; then LAYER=$1; else LAYER="error:restore"; fi
}
layer_revert() { # 只删本模块的文件；阈值先回出厂（即使删除失败，放宽不能残留）；全部删净才返回 0
  layer_tmp_clean
  _rm=0; _own=$(layer_owned)
  if [ -n "$_own" ]; then
    if dyntj_write "$TJ_FACTORY"; then LAYER_RS_DTJ=0; else LAYER_RS_DTJ=1; fi
  fi
  _rmall=0; _hold=""
  # 要删的文件里有服务已加载过的：删之前先记待重启并落盘，删到一半被结束也不丢
  for _name in $_own; do
    case " $LAYER_FRESH " in *" $_name "*) ;; *) layer_td_hold; break ;; esac
  done
  for _name in $_own; do
    chattr -i "$LAYER_DST/$_name" 2>/dev/null
    if rm -f "$LAYER_DST/$_name" 2>/dev/null && [ ! -e "$LAYER_DST/$_name" ]; then
      _rmall=$((_rmall+1))
      case " $LAYER_FRESH " in *" $_name "*) ;; *) _rm=$((_rm+1)) ;; esac
    fi
  done
  LAYER_FRESH=""
  _left=$(layer_owned_count)
  [ "$_left" = 0 ] && rm -f "$LAYER_MAN" 2>/dev/null
  LAYER_SET=""
  [ "$_rmall" -gt 0 ] && log "layer: reverted $_rmall files"
  # 只有删掉服务已加载过的文件才需要重启服务（由 layer_restore 重启并确认）；一个也没删掉就撤回预记
  [ "$_rm" -gt 0 ] || [ -z "$_hold" ] || layer_td_unhold "$_hold"
  if [ "$_left" != 0 ]; then
    log "layer: revert incomplete, $_left files left; threshold set to $TJ_FACTORY, will retry"
    # 已删掉的文件不等全部删净：立即让服务重新加载回到原厂规则；未确认的留待后续重试（按退避）
    layer_restore
    return 1
  fi
  return 0
}
layer_drop() { # 有本模块文件就撤下；撤不净返回 1（调用方报 error:revert，不能报 off/skip）
  layer_tmp_clean
  # 原先已接管：先回出厂阈值。即使所有权记录已丢、认不出自己的文件，放宽也不能残留
  case "$LAYER" in active|error:*)
    if dyntj_write "$TJ_FACTORY"; then LAYER_RS_DTJ=0; else LAYER_RS_DTJ=1; fi ;;
  esac
  [ "$(layer_owned_count)" -gt 0 ] || return 0
  layer_revert
}
# $1=是否要求启用(0/1) $2=载荷 base|nogpu|nochg|nogpu-nochg；结果写入 LAYER：active | off | skip:<原因>
layer_sync() {
  if [ "$1" != 1 ]; then
    layer_drop || { LAYER="error:revert"; return 0; }
    layer_out off; return 0
  fi
  _set=${2:-base}; LAYER_SRC=$(layer_set_dir "$_set"); LAYER_FRESH=""
  if [ ! -f "$LAYER_SRC/manifest.txt" ]; then
    layer_drop || { LAYER="error:revert"; return 0; }
    layer_out "skip:no_payload"; return 0
  fi
  if [ -d "$LAYER_PEER" ] && [ ! -e "$LAYER_PEER/disable" ] && [ ! -e "$LAYER_PEER/remove" ]; then
    layer_drop || { LAYER="error:revert"; return 0; }
    layer_out "skip:conflict_eclipse"; return 0
  fi
  _total=0; _bad=""; _pbad=""; _foreign=""
  layer_tmp_clean
  while read -r _name _src _out; do
    [ -n "$_name" ] || continue
    _total=$((_total+1))
    [ "$(sha_of "$LAYER_ODM/$_name")" = "$_src" ] || _bad="$_bad $_name"
    [ "$(sha_of "$LAYER_SRC/$_name")" = "$_out" ] || _pbad="$_pbad $_name"
  done < "$LAYER_SRC/manifest.txt"
  if [ -n "$_bad" ] || [ -n "$_pbad" ]; then
    layer_drop || { LAYER="error:revert"; return 0; }
    if [ -n "$_bad" ]; then layer_out "skip:odm_mismatch"; else layer_out "skip:payload_corrupt"; fi
    log "layer: $LAYER${_bad:+ odm:$_bad}${_pbad:+ payload:$_pbad}"
    return 0
  fi
  for _f in "$LAYER_DST"/*; do
    [ -e "$_f" ] || continue
    _b=${_f##*/}
    layer_is_ours "$_b" "$(sha_of "$_f")" || _foreign="$_foreign $_b"
  done
  if [ -n "$_foreign" ]; then
    layer_drop || { LAYER="error:revert"; return 0; }
    layer_out "skip:foreign_config"; log "layer: $LAYER$_foreign"; return 0
  fi
  # 先记录所有权（含仍在目录中的旧载荷），确认写入后才放文件：中途退出、卸载都能按清单撤下
  if ! layer_record; then
    layer_drop || { LAYER="error:revert"; return 0; }
    [ "$LAYER" = skip:record_failed ] || log "layer: cannot save ownership record $LAYER_MAN; not applying"
    layer_out "skip:record_failed"; return 0
  fi
  if [ "$(layer_match "$LAYER_SRC/manifest.txt")" = "$_total" ]; then
    # 文件已就位：阈值由 tj_step 持有；先前没确认的服务重启在这里按退避补上，让它加载当前文件
    LAYER_RS_DTJ=0; layer_td_try
    LAYER=active; LAYER_SET=$_set; return 0
  fi
  mkdir -p "$LAYER_DST" 2>/dev/null
  # 每个文件先写到同目录隐藏临时名、核对哈希后再改名：复制中途失败不会在正式文件名留下半截文件
  # 放入或覆盖之前先记待重启并落盘：放到一半被结束，新实例看到文件已就位也会补重启
  _cfail=0; _mvold=0; layer_td_hold; _thold=$_hold
  while read -r _name _src _out; do
    [ -n "$_name" ] || continue
    _tmp="$LAYER_DST/.xtc.$_name.tmp"
    rm -f "$_tmp" 2>/dev/null
    if cp -f "$LAYER_SRC/$_name" "$_tmp" 2>/dev/null && [ "$(sha_of "$_tmp")" = "$_out" ]; then
      chmod 0771 "$_tmp" 2>/dev/null
      chown root:system "$_tmp" 2>/dev/null
      _new=0; [ -e "$LAYER_DST/$_name" ] || _new=1
      chattr -i "$LAYER_DST/$_name" 2>/dev/null
      if mv -f "$_tmp" "$LAYER_DST/$_name" 2>/dev/null; then
        if [ "$_new" = 1 ]; then LAYER_FRESH="$LAYER_FRESH $_name"; else _mvold=1; fi
      else
        _cfail=1
      fi
    else
      _cfail=1
    fi
    rm -f "$_tmp" 2>/dev/null
  done < "$LAYER_SRC/manifest.txt"
  restorecon -RF "$LAYER_DST" >/dev/null 2>&1
  # 下面两个撤回分支：只放了新文件（服务没加载过）就不需要重启，先撤回预记；覆盖过旧文件则保留
  if [ "$_cfail" = 1 ] || [ "$(layer_match "$LAYER_SRC/manifest.txt")" != "$_total" ]; then
    [ "$_mvold" = 1 ] || layer_td_unhold "$_thold"
    layer_revert || { LAYER="error:revert"; return 0; }
    layer_out "skip:copy_failed"; log "layer: copy failed, reverted"; return 0
  fi
  if ! layer_record; then   # 旧载荷已被覆盖：去掉不再存在的旧条目；写不进则撤回刚放的文件
    [ "$_mvold" = 1 ] || layer_td_unhold "$_thold"
    layer_revert || { LAYER="error:revert"; return 0; }
    layer_out "skip:record_failed"; log "layer: cannot update ownership record; reverted"; return 0
  fi
  LAYER_RS_DTJ=0; LAYER_FRESH=""
  # 新放的文件要服务重启才加载：未确认时记为待重启，按退避补做（状态 layer_reload=1）
  LAYER_RS_TD=1; LAYER_RS_WAIT=0; layer_td_try
  LAYER=active; LAYER_SET=$_set; log "layer: applied $_total files ($_set)"
  return 0
}
# 主循环每轮（2 秒）调用：期望变化、配置重载（LAYER_WANT 清空）或到期时同步。
# 到期间隔：正常 300 秒复核；撤不净、恢复未确认、服务待重载或记录写不进 30 秒（服务重启另按退避）
LAYER_WANT=""; LAYER_AGE=0
layer_tick() { # $1=是否要求启用 $2=载荷
  LAYER_AGE=$((LAYER_AGE+2))
  _lretry=300; case "$LAYER" in error:*|skip:record_failed) _lretry=30 ;; esac
  [ "$LAYER_RS_TD" = 1 ] && _lretry=30
  if [ "$1:$2" != "$LAYER_WANT" ] || [ "$LAYER_AGE" -ge "$_lretry" ]; then
    _prev="$LAYER/$LAYER_SET"
    layer_sync "$1" "$2"; LAYER_WANT="$1:$2"; LAYER_AGE=0
    layer_pend_save
    [ "$LAYER/$LAYER_SET" != "$_prev" ] && log "layer: $_prev -> $LAYER/$LAYER_SET"
  fi
  return 0
}


thermald_restart() { echo UNEXPECTED_RESTART >&2; return 1; }
layer_drop() { echo UNEXPECTED_DROP >&2; return 1; }
LAYER=active; LAYER_SET=nogpu-nochg; LAYER_WANT=1:nogpu-nochg; LAYER_AGE=298
read_ticks() {
 IFS= read -r _bs < /proc/$$/stat; _bs=${_bs##*) }; set -- $_bs; shift 11
 S=$(($1+$2)); C=$(($3+$4)); IFS=' ' read -r U _rest < /proc/uptime
}
read_ticks; SS=$S; SC=$C; SU=$U
layer_tick 1 nogpu-nochg
read_ticks
printf 'layer,%s,%s,%s,%s,%s,%s\n' "$SU" "$U" "$((S-SS))" "$((C-SC))" "$LAYER" "$LAYER_SET"
[ "$LAYER" = active ] && [ "$LAYER_SET" = nogpu-nochg ]
