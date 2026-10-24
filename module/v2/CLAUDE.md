# 模块架构（module/v2/）

- 启动链：`service.sh`（late_start）→ `run.sh`，用mkdir锁防止通常的重复启动（锁接管竞态仍有开放项）。主循环为两秒等待加工作耗时，mtime下一轮检测，不承诺两秒内完成；周期复核按循环次数计，准确口径见docs/daemon-overhead.md。
- 守护代码分三个文件：`run.sh` 保留锁、启动与主循环，在原位置用 `. "$SELFDIR/<库>"` 依次载入 `run_core.sh`（默认配置与 load_conf、节点发现、读取、体感、曲线、动作）和 `run_layer.sh`（配置层与芯片温度阈值）。拆分只为控制单文件体积，载入顺序即原单文件的段顺序；新增库须加进 `build_module_zip.py` 的 `FILES`（test_safety 核对 ZIP 里有 run.sh 载入的全部库）。
- `test_safety.py`（截取写在 `scripts/safety_cases/fixture.py`）、`test_tj_layer.py`、`test_daemon_overhead.py` 先把 run.sh 的载入行原地展开成库文件内容（`test_tj_layer.py` 的 `daemon_source`），再按段标题注释（`# ============` 段与主循环里的 `# ---- ①…⑤` 段）和函数名截取真实代码，在临时目录替身上执行；`test_webui_units.js` 从 `run_core.sh` 取 load_conf。改段标题、函数名、段顺序或段所在文件时同步更新这些截取锚点。
- `ctl.sh` 是 WebUI、终端和 action.sh 共用的命令入口，set 只改配置文件，守护热重载生效。
- WebUI 源在 `webroot/`：`index.html` 是页面结构，按顺序加载 `style.css`、`pure.js`、`app.js`、`ui.js`（经典脚本，顶层声明共享全局作用域，启动代码在最后的 ui.js 末尾，不要改加载顺序）；页面经 `ksu.exec` 回调调用 ctl.sh，读 state.txt 渲染；版本号运行时取自 `ctl.sh version`（module.prop）。数据换算集中在 `pure.js` 的 `// ==== pure:begin/end ====` 段供离线测试；界面文字用白话，测试会扫描内部术语。
- `state.txt` 一行一个 `key=value`，WebUI 按行解析。格式变化同步检查写入、校验、解析和 WebUI 四处。
- 配置层：`thermal/`、`thermal-nogpu/`、`thermal-nochg/`、`thermal-nogpu-nochg/` 四套载荷是删去 dynamic_ttj 段后的 mi_thermald 加密配置载荷（nogpu 另删 GPU 专用限频段，保留 BCL 等混合段；nochg 另删 MONITOR-BAT/SIC-BAT 充电段），供守护放到 `/data/vendor/thermal/config` 后由守护持有 dynamic_tj。载荷绑定当前 ROM 的 `/odm/etc` 哈希，运行时不符就跳过；ROM 升级后用 `scripts/dyntj_strip_candidate.py <mi_thermald ELF> <odm/etc 副本> <新目录> [--strip-gpu] [--strip-charge]` 重新生成四个目录再发版。该工具固定 mi_thermald ELF 的 SHA-256，ELF 变化时的处理见 `scripts/xiaomi_thermal_codec.py` 固定值处注释。
- 打包：`scripts/build_module_zip.py` 的 `FILES` 加默认打入的四套 `thermal*/` 载荷（逐文件核对 manifest.json 的 output_sha256，打包时转成 manifest.txt）。新增运行文件须加进 `FILES`。
- `customize.sh` 只在用户配置不存在时复制 `config.default.conf`；安装保留现场配置，源码默认值与现场配置分开记录。
