# 安装、验证与发布流程

## 当前结论速览

2026-10-08：正式v2.0.13/2013发布记录见data/releases/v2.0.13/（发布后补）。此前同日：正式v2.0.12/2012曾为GitHub latest（tag→`17e858b`，CI 37730601109成功），资产962573字节、224文件，SHA-256 `3630a532…3a61b`；重新下载与本地构建逐字节一致，原地部署后223个运行文件一致，验收见data/releases/v2.0.12/。此前2026-10-07：正式v2.0.11/2011曾为GitHub latest（tag→`cc3c08f`，CI 37636196632成功），资产952452字节、224文件，SHA-256 `99948891…b8c6`；重新下载与本地构建逐字节一致，原地部署后223个运行文件一致，验收见data/releases/v2.0.11/。v2.0.10（tag→`b2133fb`，CI 37621249828）核验见data/knowledge-closeout/20261007-v2.0.10/。v2.0.9与v2.0.8发布记录分别在data/releases/v2.0.9/、data/releases/v2.0.8/；部署与验收身份见[safety-audit.md](safety-audit.md)。

## 发布门槛

1. 在工作区修复并完成适用的离线检查；修改WebUI后做真实模块页面验收。
2. 生成名称含候选标识/哈希的ZIP，放手机Download，由用户刷入或按用户要求原地部署（见“安装与回退”）；既有配置保留。
3. 完成约定的设备验收，并由用户确认发布。
4. 再更新module.prop、CHANGELOG，审查任务diff后提交；正式包以GitHub Release为分发源。

同一版本标记可能对应正式包与候选：交付与回归记录应包含SHA-256，不能靠v2.0.7字样判断内容。

## 构建与验证

```sh
bash scripts/check.sh
uv run --locked --script scripts/test_safety.py
node scripts/test_webui_units.js
uv run --locked --script scripts/build_module_zip.py
```

构建前另跑`uv run --locked --script scripts/test_tj_layer.py`。构建输出在已忽略的`module/release/`。打包清单由`scripts/build_module_zip.py`的FILES定义（含CPU/GPU两张标定表和WebUI，共12文件），另默认打入`module/v2/thermal*/`两套配置层载荷各105文件及manifest.txt，共224文件；构建前核对载荷哈希。载荷绑定ROM版本，ROM升级后先重新生成再发版。研究镜像回放用例单独运行，参数与证据见`scripts/README.md`。

安装钩子customize.sh只在配置不存在时复制默认文件；已有用户配置保留。研究/测试脚本不直接改安装目录；候选或正式包的原地部署按下节固定步骤执行。

## 版本与CI路径

- version/versionCode以module/v2/module.prop为源；versionCode必须单调递增。已发布记录v2.0.0..v2.0.13对应2000..2013，不以曾出现的“修订号乘10”推算。
- 标签统一为vX.Y.Z，资产名为xiaomi17_charge_thermal_vX.Y.Z.zip及.sha256。
- `.github/workflows/release.yml`与`ci/release.yml`内容保持一致。
- 推送v*标签或人工workflow_dispatch可启动CI。手动触发必须填写已存在的标签，CI按`refs/tags/<tag>`检出并断言HEAD等于标签提交，再校验module.prop版本与CHANGELOG（issue #1 第五轮 D1之前，手动触发构建的是触发分支的HEAD）。
- 工作流运行check.sh、test_safety.py、test_tj_layer.py、test_webui_units.js与test_deploy_inplace.py，是否成功以该标签的CI结果为准。v2.0.9至v2.0.13均由`scripts/release.sh`发布。
- Release已存在时，构建结果与远端资产哈希一致只更新说明；哈希不同默认失败，只有手动触发并勾选overwrite才替换资产。只有版本号最高的v*标签设为最新（`--latest`），其余显式`--latest=false`。标签输入经环境变量传入并校验字符集。

## 本地发布脚本的实际合同

`scripts/release.sh`要求CHANGELOG章节存在、工作区干净、当前分支为main、目标标签在本地与远端都不存在；fetch后允许本地领先且可快进。随后跑五项离线检查（check.sh、test_safety、test_tj_layer、test_webui_units、test_deploy_inplace），任一失败即停止；再构建、校验未污染工作区、创建标签、依次推送main和tag，再创建Release；若CI已先建好Release，只更新说明，资产保持CI按标签构建的版本。

脚本不自动提交工作区变更，且完整流程不是幂等重跑：标签已存在会在前置检查停止。若推送或上传中途失败，应先核对本地标签、远端main/tag、CI与Release资产，再决定恢复步骤；不要承诺失败时远端一定未改变。

`--dry-run`跳过tag/push/Release操作，但会fetch并写本地构建产物；不是完全零副作用，也会受既有标签检查约束。

## 安装与回退

- 安装：KernelSU管理器选择用户确认的ZIP，按管理器提示重启。
- 原地部署（用户要求时由助手执行，不重启手机）：校验ZIP的SHA-256，解包到临时目录，`cp -a`备份模块目录到`/data/local/tmp/eta/module-backup-<时间>`，逐文件覆盖（.sh为755、其余644）并`cmp`，删除载荷目录中ZIP未含的旧文件和customize.sh，`sh ctl.sh restart`后读回state.txt与engine.log。任一复制或cmp失败不重启，按备份回滚并核对（退出码1；回滚未确认为2）。脚本为`scripts/deploy_inplace.sh`（设备端运行），改动后跑`scripts/test_deploy_inplace.py`。
- 候选的临时停用：`sh /data/adb/modules/xiaomi17_charge_thermal/ctl.sh enable 0`，之后读取状态及WTR/force/nolimit验证。
- 回滚：管理器刷入事先验证的包并重启；恢复前核对配置格式兼容性。v1.0源码仅用于历史追溯。
- 禁用模块或卸载后重启，撤销守护持有并回到内核默认；启用状态下重启会再次应用保留配置。
- uninstall.sh与TERM cleanup不同。退出路径的现有实测范围以验收台账为准，异常/强制终止不得当作已证明恢复。

## 2026-10-05 CI实测留档

以下记录针对当时发布版本，候选的新增测试以当前本地结果及后续CI为准。

#### 实测记录（2026-10-05）

| 场景 | 结果 |
|---|---|
| `workflow_dispatch`（指定 v2.0.1） | 全 12 步 success 通过 |
| tag 推送（`event=push`） | 版本解析 `标签: v2.0.1  module.prop: 2.0.1`，全步 success 通过 |
| 幂等更新（Release 已存在） | 上传资产 `--clobber` + 更新说明 + `--latest` 通过 |
| 草稿态 Release | `--draft=false` 转为正式 通过 |
| 构建可复现性 | CI 构建产物与本地构建 **sha256 完全一致**（`c6daba3a…`）通过 |

#### 调试中修掉的两个问题（均为实跑暴露）

1. **`sha256sum *.zip > *.zip.sha256` 报 `ambiguous redirect`**
   `module/release/` 里同时存在历史版本的 `.zip` 与 `.zip.sha256`，
   glob 会展开出多个文件名，Bash 不允许重定向到多目标。
   → 改为显式文件名 `sha256sum "$ZIP" > "$ZIP.sha256"`。

2. **草稿态 Release 无法设置 `--latest`**：`HTTP 422: Latest release cannot be draft or prerelease`
   触发条件：手动建过草稿，或**标签被删除时 GitHub 会把已发布 Release 自动转为草稿**。
   → 幂等分支改为 `gh release edit --draft=false --notes-file … --latest`
   （对非草稿 Release 是无副作用的空操作）。

> 历史记录：在此之前 token 只有 `repo,gist,read:org`，推送 workflow 文件会被拒绝：
> ```
> ! [remote rejected] main -> main
>   (refusing to allow an OAuth App to create or update workflow
>    `.github/workflows/release.yml` without `workflow` scope)
> ```
> 那时用模板 + 手动复制的替代方案，避免 `release.sh` 的 `git add -A` 被卡死。
