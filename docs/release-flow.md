# 安装、验证与发布流程

## 当前结论速览

线上v3.0.8/3008（2026-11-14，页面脚本结构改写与启动时补配置的调整）由本机`release.sh`发布，是打包工具换成Go的`cmd/release`后的第一版，托管机按标签重建的结果与上传资产一致，同日以线上资产原地部署，见[data/releases/v3.0.8](../data/releases/v3.0.8/README.md)。v3.0.7/3007（2026-11-13，WebUI重写）由本机`release.sh`发布，托管机按标签重建的结果与上传资产一致，同日以线上资产原地部署，见[data/releases/v3.0.7](../data/releases/v3.0.7/README.md)。v3.0.6/3006（2026-11-12，两句命令报错的用词调整，功能不变）走线上构建并原地部署，见[data/releases/v3.0.6](../data/releases/v3.0.6/README.md)。v3.0.5/3005（同日，守护与WebUI函数拆分，功能不变）见[data/releases/v3.0.5](../data/releases/v3.0.5/README.md)；v3.0.4标签因检查器失败未发布，原因同页。v3.0.3/3003（2026-11-08，CPU/GPU曲线每档温度改为上界）见[data/releases/v3.0.3](../data/releases/v3.0.3/README.md)；v3.0.2（充电曲线同一规则）见[data/releases/v3.0.2](../data/releases/v3.0.2/README.md)；v3.0.1标签因测试失败未发布，原因同页。正式v3.0.0/3000已发布（2026-11-06），走GitHub线上构建分支，下载资产与本机同提交构建逐字节相同，并以`deploy_inplace.sh`原地部署到手机；标签、CI、资产与部署读回见[data/releases/v3.0.0](../data/releases/v3.0.0/README.md)。v2.0.14的线上构建与原子目录替换见[data/releases/v2.0.14](../data/releases/v2.0.14/README.md)，更早版本见data/releases/v2.0.*/与data/knowledge-closeout/20261007-v2.0.10/。

## 发布门槛

1. 在工作区修复并完成适用的离线检查；修改WebUI后做真实模块页面验收。
2. 生成名称含候选标识/哈希的ZIP，放手机Download，由用户刷入或按用户要求原地部署（见“安装与回退”）；既有配置保留。
3. 完成约定的设备验收，并由用户确认发布。
4. 再更新module.prop、CHANGELOG，审查任务diff后提交；正式包以GitHub Release为分发源。

同一版本标记可能对应正式包与候选：交付与回归记录应包含SHA-256，不能靠版本字样判断内容。

## 构建与验证

```sh
bash scripts/check.sh
node scripts/test_webui_units.js
uv run --script scripts/test_deploy_inplace.py
(cd module/v3/daemon && gofmt -l ./cmd ./internal; go vet ./... && go test -count=1 ./...)
bash scripts/build_daemon.sh
go -C module/v3/daemon run ./cmd/release zip
```

check.sh、lint.sh（检查器、函数复杂度与文件行数上限）、WebUI、部署与打包清单测试、Go守护的格式/静态检查/单元测试（含安装与卸载脚本的约定用例）与温控策略工程研究原型回归为发布门禁，由`bash scripts/verify.sh`一次跑完（清单只在该脚本维护），最后两项生成构建产物。`build_daemon.sh`断言本机Go等于`module/v3/daemon/go.mod`的`go`行，交叉构建arm64静态`module/v3/xtcd`（已忽略，不入库）并读回`go version -m`核对平台、CGO关闭、无第三方依赖；构建输出在已忽略的`module/release/`。打包工具是Go写的`module/v3/daemon/cmd/release`（`zip`打包，`notes`出发布说明），Go工具链由`go.mod`固定，同一提交在不同机器上打出的包逐字节相同。打包清单由它的`runFiles`加xtcd定义23文件（CPU/GPU两张标定表、system.prop和WebUI），另默认打入`module/v3/thermal*/`四套配置层载荷，各105文件及manifest.txt，共447文件；构建前核对载荷哈希与xtcd是arm64静态ELF并打印其SHA-256。载荷绑定ROM版本，ROM升级后先重新生成再发版。研究镜像回放用例单独运行，参数与证据见`scripts/README.md`。

安装钩子customize.sh只在配置不存在时复制默认文件；已有用户配置保留。研究/测试脚本不直接改安装目录；候选或正式包的原地部署按下节固定步骤执行。

## 版本与CI路径

- version/versionCode以module/v3/module.prop为源；versionCode必须单调递增。v3.0.0使用3000（v3.0.x从3001起），v2.0.14使用2014，历史v2.0.0..v2.0.13对应2000..2013。
- 标签统一为vX.Y.Z，资产名为xiaomi17_charge_thermal_vX.Y.Z.zip及.sha256。
- 推送`.github/workflows/`改动的token须带`workflow` scope，否则远端拒绝。
- 打标签前，该提交须已在GitHub托管机上跑通过ci.yml：`gh workflow run ci.yml --ref main -f gate_runner=github-hosted`，成功后`scripts/check_hosted_ci.sh`返回0；`release.sh`（含`--dry-run`）在这一项不通过时停止。发布工作流跑在托管机上，本机与推送CI的runner都在WSL上，同一提交两边的检查结果可能不同，而标签推上去撤不回：v3.0.1的一个只在非root下运行的测试、v3.0.4的ruff可执行位规则（WSL上不执行），都是标签推送后才在托管机上失败。
- 推送v*标签或人工workflow_dispatch可启动CI。手动触发必须填写已存在的标签，CI按`refs/tags/<tag>`检出并断言HEAD等于标签提交，再校验module.prop版本与CHANGELOG。
- 工作流经`scripts/verify.sh`运行check.sh、lint.sh、test_webui_units.js、test_deploy_inplace.py、Go守护的gofmt/go vet/go test（含打包清单回归）与温控策略工程研究原型回归，是否成功以该标签的CI结果为准。v2.0.9至v2.0.13均由`scripts/release.sh`发布。
- Release已存在时，构建结果与远端资产哈希一致只更新说明；哈希不同默认失败，只有手动触发并勾选overwrite才替换资产。CI只把版本号最高的正式vX.Y.Z标签设为最新（`--latest`），其余显式`--latest=false`；本地release.sh上传分支无最高版本判断，会直接使用`--latest`，补发旧版应使用CI分支。标签输入经环境变量传入并校验字符集。

## 本地发布脚本的实际约定

`scripts/release.sh`要求CHANGELOG章节存在、工作区干净、当前分支为main、该提交已推送并在GitHub托管机上跑通过ci.yml（`scripts/check_hosted_ci.sh`）、目标标签在本地与远端都不存在；fetch后不可落后或分叉。随后经`scripts/verify.sh --quiet`跑离线检查（清单见verify.sh），任一失败即停止；再构建、校验未污染工作区、创建标签、依次推送main和tag，再创建Release；若CI已先建好Release，只更新说明，资产保持CI按标签构建的版本。

脚本不自动提交工作区变更，且完整流程不是幂等重跑：标签已存在会在前置检查停止。若推送或上传中途失败，应先核对本地标签、远端main/tag、CI与Release资产，再决定恢复步骤；不要承诺失败时远端一定未改变。

`--dry-run`跳过tag/push/Release操作，但会fetch并写本地构建产物；不是完全零副作用，也会受托管机预检与既有标签检查约束。

## 安装与回退

- 安装：KernelSU管理器选择用户确认的ZIP，按管理器提示重启。
- 原地部署（用户要求时由助手执行，不重启手机）：校验ZIP的SHA-256，解包到临时目录，`cp -a`备份模块目录到`/data/local/tmp/eta/module-backup-<时间>`，逐文件覆盖（.sh为755、其余644）并`cmp`，删除载荷目录中ZIP未含的旧文件和customize.sh，`sh ctl.sh restart`后读回state.txt与engine.log。任一复制或cmp失败不重启，按备份回滚并核对（退出码1；回滚未确认为2）。脚本为`scripts/deploy_inplace.sh`（设备端运行），改动后跑`scripts/test_deploy_inplace.py`。
- 候选的临时停用：`sh /data/adb/modules/xiaomi17_charge_thermal/ctl.sh enable 0`，之后读取状态及WTR/force/nolimit验证。
- 回滚：管理器刷入事先验证的包并重启；恢复前核对配置格式兼容性。v1.0源码已从仓库删除，只在Git历史中。从v3回退到v2（shell版，用GitHub上的v2.0.14正式包）只走刷包加重启：现行`deploy_inplace.sh`拒收不带xtcd的ZIP，而v2的ctl.sh认不出xtcd进程，用旧版部署脚本原地回退会让新旧两个守护并存。
- 从v2升级到v3只走管理器刷包加重启：v3的守护与`ctl.sh restart`只认xtcd，认不出v2守护；`deploy_inplace.sh`遇到模块目录里有v2的run.sh时拒绝部署（退出码1，模块不动）。
- 禁用模块或卸载后重启，撤销守护持有并回到内核默认；启用状态下重启会再次应用保留配置。
- uninstall.sh与TERM cleanup不同。退出路径的现有实测范围以验收台账为准，异常/强制终止不得当作已证明恢复。

## 仅使用GitHub线上构建的分支

用户指定线上构建时，完成上述离线检查、版本更新和任务范围提交后，先在GitHub托管机上跑一遍ci.yml（见“版本与CI路径”），再在干净的发布工作副本执行`release.sh --dry-run`，它通过后才创建标签。主工作区中无关的未跟踪研究资料保留原位，发布副本只包含该提交，不用清场或全量暂存来绕过检查。

随后从同一提交创建版本标签，依次推送main和标签，让GitHub Release工作流完成构建、校验和与资产上传；此分支不运行本地Release上传步骤。确认该标签的CI成功、headSha等于标签提交，读取发布步骤及资产上传者，再下载Release ZIP和.sha256。核对下载哈希、本地同提交构建、ZIP文件表和与已验收候选的差异。正式包有未验收的运行逻辑差异时停止部署。

## 整目录原子替换（用户明确要求时）

1. 确认模块目录不是挂载点/符号链接；新目录与旧目录位于同一文件系统，普通实验目录中已验证`renameat2(RENAME_EXCHANGE)`的非空目录交换与交换回退。
2. 在模块发现目录之外准备暂存目录，保留原权限、所有者和SELinux标签；完整解包已校验的线上ZIP，运行目录不保留customize.sh。逐文件核对内容、文件集合和元数据，配置保留在独立数据目录。
3. 记录并核对旧/新目录inode、完整哈希、配置哈希和boot_id。用一次RENAME_EXCHANGE交换模块与暂存目录；交换后旧目录保留为回退副本，模块路径不会经历逐文件混合或缺失窗口。
4. 读回两个目录的inode和文件树后，仅重启模块守护，验证正式版本、配置字节、进程、状态、载荷与降频点。无需重启手机。
5. 原子性只指目录命名切换，不涵盖后续进程重启或所有已经打开的文件句柄。调用结果不明时先按inode/哈希确定是否已经交换，禁止盲目重试。重启或运行验收失败时，按记录定位两个目录，再交换回旧版本并重启、核验。保留备份和失败证据。

普通`deploy_inplace.sh`是逐文件复制加回滚，不提供整目录原子替换；以上分支须按本机已验证环境单独执行并保存过程脚本与结果。
