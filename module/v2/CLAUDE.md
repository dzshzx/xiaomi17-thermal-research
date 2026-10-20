# 模块架构（module/v2/）

`module/v2/` 是现役源码；`module/` 顶层是 v1.0 历史。仓库级规则、不变量与发布边界见根目录 CLAUDE.md。

- 启动链：`service.sh`（late_start）→ `run.sh`，用mkdir锁防止通常的重复启动（锁接管竞态仍有开放项）。主循环为两秒等待加工作耗时，mtime下一轮检测，不承诺两秒内完成；周期复核按循环次数计，准确口径见docs/daemon-overhead.md。
- `test_safety.py` 与 `test_tj_layer.py` 按 run.sh 的段标题注释（`# ============` 段与主循环里的 `# ---- ①…⑤` 段）和函数名截取真实代码，在临时目录替身上执行。改段标题、函数名或段顺序时同步更新两个测试的截取锚点。
- `ctl.sh` 是 WebUI、终端和 action.sh 共用的命令入口，set 只改配置文件，守护热重载生效。
- WebUI 唯一源是 `webroot/index.html`：经 `ksu.exec` 回调调用 ctl.sh，读 state.txt 渲染；版本号运行时取自 `ctl.sh version`（module.prop）。数据换算集中在 `// ==== pure:begin/end ====` 段供离线测试；界面文字用白话，测试会扫描内部术语。
- `state.txt` 一行一个 `key=value`，WebUI 按行解析。格式变化同步检查写入、校验、解析和 WebUI 四处。
- 配置层：`thermal/`、`thermal-nogpu/`、`thermal-nochg/`、`thermal-nogpu-nochg/` 四套载荷是删去 dynamic_ttj 段后的 mi_thermald 加密配置载荷（nogpu 另删 GPU 专用限频段，保留 BCL 等混合段；nochg 另删 MONITOR-BAT/SIC-BAT 充电段），供守护放到 `/data/vendor/thermal/config` 后由守护持有 dynamic_tj。载荷绑定当前 ROM 的 `/odm/etc` 哈希，运行时不符就跳过；ROM 升级后用 `scripts/dyntj_strip_candidate.py <mi_thermald ELF> <odm/etc 副本> <新目录> [--strip-gpu] [--strip-charge]` 重新生成四个目录再发版。该工具固定 mi_thermald ELF 的 SHA-256，ELF 随 OTA 变化时会拒绝运行，须先对新 ELF 重新审查编解码再更新固定值，不能只改固定值。
- 打包：`scripts/build_module_zip.py` 的 `FILES` 加默认打入的四套 `thermal*/` 载荷（逐文件核对 manifest.json 的 output_sha256，打包时转成 manifest.txt）。新增运行文件须加进 `FILES`。
- `customize.sh` 只在用户配置不存在时复制 `config.default.conf`；安装保留现场配置，源码默认值与现场配置分开记录。
