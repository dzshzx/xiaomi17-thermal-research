#!/usr/bin/env bash
# 构建守护二进制 xtcd（纯 Go、静态、无第三方依赖）。
#
# 用法:  scripts/build_daemon.sh            # 交叉构建 arm64 到 module/v3/xtcd（打包与发布用）
#        scripts/build_daemon.sh --host <输出路径>   # 构建本机架构版本，供离线测试（WebUI 默认值）
#
# 工具链版本只写在 module/v3/daemon/go.mod 的 go 行（CI 的 setup-go 同读）：本机的 Go 比它旧时 go 命令自己下载并换用这一版，
# 比它新时直接用本机那一版，这里的断言报出来。toolchain 行会成为版本的第二个来源，不接受。
# 可重现构建：CGO_ENABLED=0、-trimpath、-buildid 置空；同一源码与同一工具链得到相同字节。
# 构建后读取核对 go version -m：目标平台、CGO 关闭、没有第三方 dep 行；输出产物 SHA-256。
set -euo pipefail
cd "$(dirname "$0")/.."

WANT="go$(sed -n 's/^go \([0-9][0-9.]*\)$/\1/p' module/v3/daemon/go.mod)"
HAVE="$(cd module/v3/daemon && go env GOVERSION)"
if [ "$HAVE" != "$WANT" ]; then
  echo "ERR: Go 工具链 $HAVE 不等于 go.mod 固定的 $WANT：把 go.mod 的 go 行改成本机这一版，或设 GOTOOLCHAIN=$WANT 运行"; exit 1
fi
if grep -q '^toolchain' module/v3/daemon/go.mod; then
  echo "ERR: go.mod 不应有 toolchain 行，版本只由 go 行固定"; exit 1
fi

MODE=cross; OUT=module/v3/xtcd
if [ "${1:-}" = "--host" ]; then
  MODE=host; OUT="${2:?--host 需要输出路径}"
fi
case "$OUT" in /*) ABS="$OUT" ;; *) ABS="$PWD/$OUT" ;; esac

if [ "$MODE" = cross ]; then
  TARGET_OS=linux; TARGET_ARCH=arm64
else
  TARGET_OS="$(go env GOHOSTOS)"; TARGET_ARCH="$(go env GOHOSTARCH)"
fi
( cd module/v3/daemon && \
  CGO_ENABLED=0 GOOS="$TARGET_OS" GOARCH="$TARGET_ARCH" GOFLAGS=-mod=readonly \
  go build -trimpath -ldflags='-s -w -buildid=' -o "$ABS" ./cmd/xtcd )
chmod 755 "$ABS"

INFO="$(go version -m "$ABS")"
echo "$INFO" | grep -q "build	GOOS=$TARGET_OS$"   || { echo "ERR: 产物不是 $TARGET_OS"; exit 1; }
echo "$INFO" | grep -q "build	GOARCH=$TARGET_ARCH$" || { echo "ERR: 产物不是 $TARGET_ARCH"; exit 1; }
echo "$INFO" | grep -q 'build	CGO_ENABLED=0$'      || { echo "ERR: 产物不是 CGO_ENABLED=0"; exit 1; }
if echo "$INFO" | grep -q '^	dep	'; then
  echo "ERR: 产物含第三方依赖（允许清单为空）:"; echo "$INFO" | grep '^	dep	'; exit 1
fi
REV="$(echo "$INFO" | sed -n 's/^	build	vcs.revision=//p')"
MODIFIED="$(echo "$INFO" | sed -n 's/^	build	vcs.modified=//p')"
echo "built: $OUT ($MODE $TARGET_OS/$TARGET_ARCH, $(stat -c %s "$ABS") bytes) go=$HAVE vcs.revision=${REV:-none} modified=${MODIFIED:-unknown}"
sha256sum "$ABS"
