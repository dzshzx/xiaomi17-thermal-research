#!/system/bin/sh
# po_helper.sh: cloud bits derivation helper invoked by init.rc.
#
# Mode (positional argument):
#   read_cloud_bits    Derive sys.po.cloud_enabled / sys.po.lab_mode from
#                      persist.sys.perf_turbo_type bits (bit10|bit6 -> cloud,
#                      bit8 -> lab). Invoked by service
#                      perfobserve_read_cloud_bits on
#                      persist.sys.perf_turbo_type=*.
#
# Runs under seclabel u:r:shell:s0 and is oneshot.

set -u

MODE="${1:-read_cloud_bits}"

if [ "$MODE" = "read_cloud_bits" ]; then
    v=$(getprop persist.sys.perf_turbo_type 2>/dev/null)
    case "$v" in
        ''|*[!0-9]*) v=0 ;;
    esac
    if [ $(( v & 1024 )) -ne 0 ] || [ $(( v & 64 )) -ne 0 ]; then
        cloud=1
    else
        cloud=0
    fi
    if [ $(( v & 256 )) -ne 0 ]; then
        lab=1
    else
        lab=0
    fi
    setprop sys.po.cloud_enabled "$cloud" || \
        log -t po_helper -p e "setprop cloud_enabled=$cloud failed"
    setprop sys.po.lab_mode "$lab" || \
        log -t po_helper -p e "setprop lab_mode=$lab failed"
    log -t po_helper -p i "read_cloud_bits: v=$v cloud=$cloud lab=$lab"
    exit 0
fi

log -t po_helper -p e "unknown mode: $MODE"
exit 1
