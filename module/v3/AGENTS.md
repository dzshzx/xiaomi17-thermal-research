# module/v3 开发指南

- **启动链与守护进程**：`service.sh` 启动 `xtcd`（`daemon/` 为独立 Go 模块，仅用标准库）。单实例运行期间持有 `$DATA` 目录的 `flock` 排他锁，`$DATA/daemon.lock/pid` 记录持有者，按 `/proc/<pid>/cmdline` 判断锁是否过期；常态每轮不创建子进程（仅重启 `mi_thermald` 与 `restorecon` 调用外部命令）。
- **配置与 WebUI**：`ctl.sh` 只转发给 `xtcd ctl`；配置校验与默认值唯一在 `internal/conf`。`webroot/` 脚本必须按 `pure.js`、`icons.js`、`kit.js`、`app.js`、`charts.js`、`pages.js`、`sheets.js`、`main.js` 的经典顺序加载，不可打乱（详见 `docs/webui.md`）；`icons.js` 由 `scripts/gen_webui_icons.js` 生成，不手改。
- **状态文件格式**：`state.txt` 的键名与顺序归 `internal/engine/state.go` 的 `stateKeys`（由 `TestStateFile`、`statekeys_test.go` 校验），改动时同步更新写入、校验、解析与 WebUI。
- **离线测试隔离**：通过 `XTC_SYSROOT`、`XTC_DATA`、`XTC_MODDIR`、`XTC_TICK_MS`、`XTC_MAX_TICKS`、`XTC_NODE_WAIT_S`、`XTC_TOOLBIN` 隔离（时间源读取 sysroot 下的 `/proc/uptime`）；安装与卸载测试直接运行真实的 `customize.sh`/`uninstall.sh`。
- **配置包**：`thermal/`、`thermal-nogpu/`、`thermal-nochg/`、`thermal-nogpu-nochg/` 四套配置文件组绑定当前 ROM 的 `/odm/etc` 哈希，ROM 升级后运行 `go -C tools run ./cmd/xtctool dyntj-strip` 重新生成。
- **构建与打包**：`scripts/build_daemon.sh` 交叉编译 `xtcd`（不入库，`--host` 编译本机测试版）；`go -C module/v3/daemon run ./cmd/release zip` 打包并校验 arm64 静态 ELF。新增运行时文件须登记到其 `runFiles`（`zip_test.go` 校验）。
- **默认配置与清理**：唯一默认配置为 `config.default.conf`（仅在用户配置缺失时复制）；废弃文件清单 `internal/paths` 的 `ObsoleteFiles` 只增不减。
- **升级限制**：不支持从 v2 原地升级（检测到 `run.sh` 时 `deploy_inplace.sh` 拒绝部署），必须通过管理器刷包并重启。
