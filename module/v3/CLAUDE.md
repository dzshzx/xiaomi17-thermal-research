# 模块架构（module/v3/）

- 启动链：`service.sh`（late_start）→ `xtcd`（Go 静态二进制，守护进程）。单实例用 `$DATA/daemon.lock` mkdir 锁加 pid 文件，锁是否过期按 /proc/<pid>/cmdline 是否为本模块 xtcd 判定。主循环为两秒等待加工作耗时，配置 mtime 下一轮检测；常态每轮不创建子进程，只有 mi_thermald 重启（setprop）与放置载荷后的 restorecon 调外部命令。
- Go 源在 `daemon/`（独立 go.mod，只用标准库）：`cmd/xtcd` 入口；`internal/paths` 固定节点路径与 XTC_* 目录；`internal/nodes` 读写与按 type/glob 发现；`internal/conf` 配置约定（默认、解析回落、校验、配置项顺序）；`internal/curve` 查表与回差；`internal/body` 体感合成；`internal/layer` 配置层与芯片阈值；`internal/engine` 主循环、状态机、state.txt；`internal/ctl` 命令入口；`internal/procs` 进程识别。各文件不超过 32KB，超了按职责拆文件。
- `ctl.sh` 只转发：`sh ctl.sh <命令>` 等于 `xtcd ctl <命令>`，命令集与输出文案沿用 v2 的 ctl.sh；配置校验与默认值只在 `internal/conf` 一处。WebUI 源在 `webroot/`，经 `ksu.exec` 调 ctl.sh，读 state.txt 渲染；加载顺序 `style.css`、`pure.js`、`app.js`、`ui.js` 不要改；换算集中在 `pure.js` 的 `// ==== pure:begin/end ====` 段供离线测试。
- `state.txt` 一行一个 `key=value`，字段名与顺序在 `internal/engine/state.go` 的 `stateKeys`（`internal/engine` 的 TestStateFile 核对一行一项）；WebUI 与 scripts/ 下的观察脚本按字段名读取，脚本用到的字段由 `statekeys_test.go` 核对。格式变化同步写入、校验、解析和 WebUI。
- 离线测试入口：`XTC_SYSROOT` 把 /sys、/dev、/proc、/odm、/data/vendor 挂到假目录；`XTC_DATA`、`XTC_MODDIR` 指向临时目录；`XTC_TICK_MS`、`XTC_MAX_TICKS`、`XTC_NODE_WAIT_S` 控制轮次；`XTC_TOOLBIN` 放 setprop/restorecon 替身（测试模式下没有替身就不执行）。安装与卸载脚本的约定用例在 `internal/conf/install_test.go`、`internal/layer/uninstall_test.go`，执行本目录的真实 customize.sh、uninstall.sh。时间源读 sysroot 下的 /proc/uptime。
- 配置层：`thermal/`、`thermal-nogpu/`、`thermal-nochg/`、`thermal-nogpu-nochg/` 四套载荷与 v2 相同（见 docs/module-v2.md 2e 节），绑定当前 ROM 的 `/odm/etc` 哈希；ROM 升级后用 `scripts/dyntj_strip_candidate.py` 重新生成后只更新本目录。
- 构建与打包：`scripts/build_daemon.sh` 交叉构建 `xtcd`（已忽略，不入库；`--host <路径>` 出本机架构版供测试），`scripts/build_module_zip.py` 默认打包本目录并核对 xtcd 是 arm64 静态 ELF。新增运行文件须加进它的 `FILES_COMMON`（`scripts/test_build_module_zip.py` 按 `git ls-files module/v3` 核对）。
- `customize.sh` 只在用户配置不存在时复制 `config.default.conf`；`clean.sh` 的废弃清单（只增不减）由安装、守护启动段与 `ctl.sh clean` 按同一份清单清理。
- 不支持从 v2 原地升级：守护与 `ctl.sh restart` 只认模块目录下的 xtcd，`scripts/deploy_inplace.sh` 遇到模块目录里有 v2 的 run.sh 时拒绝部署（退出码 1，模块不动）；v2 升 v3 只走管理器刷包加重启。
