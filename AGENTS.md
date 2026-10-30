# AGENTS.md

## 项目与权威入口

Xiaomi 17（pudding）的温控研究与KernelSU模块。先读README，再按docs/README.md定位主题。
当前模块行为/验收以docs/module-v2.md、docs/safety-audit.md为准；LMH研究以docs/lmh-mechanism.md为准。正式包与部署身份见data/releases/<现役版本>/；Git与工作区收尾凭证见data/knowledge-closeout/下最新一份，操作前重新核对。
带“当前结论速览”的研究文档先读速览，再按需要读证据章节；原始实验和历史推理保留，现役摘要就地更新。

## 环境与目录

- Debian仓库：`/workspace/repos/xiaomi17-thermal-research`；Android运行目录：`/data/adb/modules/xiaomi17_charge_thermal`。
- 配置：`/data/adb/xiaomi_charge_thermal/config.conf`；主循环为两秒等待加工作耗时，mtime下一轮检测，不承诺两秒内完成；周期复核按循环次数计，准确口径见docs/daemon-overhead.md。
- 先列`/workspace/mounts/`确认共享，再使用`/workspace/mounts/data/...`访问设备文件；Android不直接识别`/workspace`。
- 当前KernelSU profile下Root看到的`/data/data`不是用户0真实应用目录；应用数据从`/data_mirror/data_ce/null/0/`只读复制。
- 长脚本先用文件工具写入已确认的共享路径，再在对应环境执行。
- `module/v3/`是交付源码（Go守护`xtcd`，票#17，方案与用户决定见docs/daemon-v3.md，架构见module/v3/CLAUDE.md）；`module/v2/`是冻结的shell回退版，一行不改，v2.0.14仍是手机上的现役部署直到v3真机验收完成；`module/`顶层是v1.0历史。构建：先`bash scripts/build_daemon.sh`（本机要有`.go-version`钉住的Go工具链；Eta的Debian环境没有Go，候选包由电脑侧或CI构建）再`scripts/build_module_zip.py`，ZIP留在已忽略的`module/release/`。
- `module/v3/thermal/`、`thermal-nogpu/`、`thermal-nochg/`、`thermal-nogpu-nochg/`是四套配置层载荷（module/v2下是同一份冻结副本）（nogpu另删GPU专用段，nochg另删MONITOR-BAT/SIC-BAT充电段），绑定当前ROM的`/odm/etc`哈希；ROM升级后用`scripts/dyntj_strip_candidate.py`（`--strip-gpu`、`--strip-charge`）重新生成四个目录再发版；该工具固定mi_thermald ELF的SHA-256，ELF随OTA变化时会拒绝运行，须先对新ELF重新审查编解码再更新固定值，不能只改固定值。
- WebUI源在`module/v3/webroot/`：`index.html`按顺序加载`style.css`、`pure.js`、`app.js`、`ui.js`（不要改加载顺序）；数据换算集中在`pure.js`的`pure:begin/end`段供离线测试，界面文字用白话（测试扫描内部术语）。
- scripts/README.md登记工具及其副作用；data/README.md登记证据主题。原始固件副本留设备工作区，仓库存摘要、哈希与复现工具。
- 持续采集先查既有任务与新样本，避免重复启动；知识收尾保持监控运行，原始输入和未集成产物保留到汇报后明确确认。

## 执行与发布边界

- 先做隔离验证再生成候选ZIP（文件名带改动哈希）；用户刷入，或按用户要求由助手原地部署：校验ZIP哈希、备份模块目录、逐文件覆盖并cmp、删除customize.sh、`ctl.sh restart`后读回state与日志，不重启手机（`scripts/deploy_inplace.sh`）。以文件哈希区分候选和同版本号正式包。
- 用户要求线上构建或原子替换时，执行docs/release-flow.md的对应分支：CI成功及资产校验后部署；原子替换用已验证的整目录RENAME_EXCHANGE，不把逐文件覆盖称为原子操作。
- 真实WebUI改动需用户在模块页面验收；显示通过不自动等于保存链路通过。
- 用户确认后才升版本、commit/push、打tag、发Release；知识整理只同步文档/规则/获准记忆。
- 每次任务开始核对Git状态，按diff归属保留已有改动与复核现场；清场需完整汇报后的明确确认。
- 电脑端（WSL上的Claude Code）也会提交并推送main：开工前先`git fetch`核对origin/main，有分歧先汇报，保留对方提交。项目规则写在本文件与CLAUDE.md两处，改规则或不变量时两处同步更新；本文件另带替代用户级规则与授权的条目（如 commit/push 先经用户确认、开工核对Git状态），Eta 照本文件执行；CLAUDE.md 有意不写，这类条目不在同步之列。
- 研究LMH使用只读证据或离线回放；硬件参数、负载、固件日志与trace观测分别说明和授权。
- 项目文档、脚本、提交信息使用文字，不使用emoji。

## 实现与测试不变量

- cdev按type发现，传感器按type发现，votable使用`/dev/*/*/business-votable/curr_max`动态发现。
- CPU频率为kHz，GPU频率为Hz；thermal_zone/temp为m°C，电池temp和CP tdie为0.1°C。
- 标定表以freq_table.conf与gpu_freq_table.conf为源；共享节点释放后可被其他控制方改写。
- `state.txt`一行一键；观察限流须检查force_active/force_val/effective，不能只信日志。
- 测试调用ctl.sh/xtcd（v2为run.sh）显式设置XTC_DATA，调用ctl.sh还要设置XTC_MODDIR指向测试副本：Eta的Debian环境与手机共用/proc，默认路径下restart/alive会找到并结束真实守护（Debian里看不到模块目录，只杀不起）。test_module.sh会停真机守护并写sysfs，不能当作普通离线测试。
- 格式变化同步检查写入、校验、解析和WebUI；采样记录时间窗，区分请求值、最终策略和实测值。
- `scaling_min/max_freq`读回全部QoS客户的聚合值，临时写入的恢复目标须在整组写入前捕获；实验中止检查频率不低于采样频率。
- 修改当下状态摘要时同步README、专题索引和获准记忆，避免同一状态多处独立维护。

## 交付前检查

仓库守卫、五项模块测试与六项研究原型回归一次跑完：`bash scripts/verify.sh`（`--quiet` 只出结论），清单只在该脚本维护；CI、release.sh与合入前门禁（`.merge-gate.toml`）都调用它。各项单独运行：

```sh
bash scripts/check.sh
uv run --locked --script scripts/test_safety.py
uv run --locked --script scripts/test_tj_layer.py
uv run --locked --script scripts/test_daemon_overhead.py
node scripts/test_webui_units.js
uv run --locked --script scripts/test_deploy_inplace.py
(cd module/v3/daemon && go vet ./... && go test ./...)
uv run --locked --script scripts/test_daemon_parity.py
```

研究原型回归六项的单独运行命令见 `docs/charge-permission-lease.md`、`docs/charge-shadow-lifetime.md`、`docs/charge-integration-matrix.md`、`docs/strategy-engineering.md`。

文档收尾先跑链接/规则检查，执行源码未改时可沿用对应发布回归凭证；要重新跑设备相关测试，仍按上述隔离边界处理。

固件回放须匹配记录的镜像SHA-256，分别运行pdp_window_trace.py与pdp_plm_trace.py。
候选验收、开放问题以docs/safety-audit.md为唯一清单；正式发布步骤见docs/release-flow.md。
