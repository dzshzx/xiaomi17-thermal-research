# 仓库检查

`scripts/check.sh` 的检查项与判据。**每条都保护一条会静默失效的不变量**——原则是机械违规用检查拦，不靠文档劝阻。

```
scripts/check.sh            # 或 scripts/check.sh --quiet
```

默认只跑改到对应文件的节（改动集见 `scripts/changeset.sh`），`--all` 全跑。

发布 CI（`.github/workflows/release.yml`）在发布前也会跑它；推送 main 后，`.github/workflows/ci.yml` 在本机 runner 经 `scripts/verify.sh` 全跑一次。

## 检查项

| # | 检查 | 保护的不变量 |
|---|---|---|
| 1 | 禁止字面量设备节点路径（module/v2、module/v3 的 .sh 与 v3 的 Go 源） | 编号与路径每次重启都可能变化，写死会**静默失效** |
| 2 | 全部 `.sh` 通过 `sh -n` | 语法错误不必等真机运行才暴露 |
| 3 | `state.txt` 生成语句单键（v2 的 echo 行与 v3 `internal/engine/state.go` 的 `stateKeys` 清单） | WebUI 按行解析，一行多键会让字段恒空 |
| 4 | 全仓Markdown本地链接与表格分行 | 文档断链或折叠表格会误导接手者 |
| 5 | `docs/` 无孤儿文档 | 无人引用的文档等于不存在 |
| 6 | 无 emoji | 统一用文字表达，不依赖字体支持 |
| 7 | 无构建产物入库 | 分发源是 GitHub Releases |
| 9 | WebUI 不得写死版本号 | 页面版本与 `module.prop` 漂移，面板显示的信息已错却看不出来 |

第 8 项（CI 模板与 workflow 同步）随 `ci/release.yml` 模板一起删除，其余节号不变。

## 第 1 项为什么重要

设备上的编号与路径**每次重启都可能变化**。写死时失效是**静默的**——日志照常写成功，功能已经不在了。

| 故障 | 后果 | 影响版本 |
|---|---|---|
| votable 台账路径随机化 | 充电限流完全未生效，却仍写 `charge: limit ...` 日志 | v2.0.0–v2.0.6 |
| `uninstall.sh` 未同步动态解析 | 卸载时 `force` 复位被静默跳过 | v2.0.0–v2.0.7 |

三类必须动态解析的对象：

| 项目 | 实测变化 | 解析方式 |
|---|---|---|
| 冷却设备编号 | `32/33` → `30/31` → `31/33` | 按 `type` = `cpu-cluster0/1` |
| 温度传感器 | `quiet_therm` = zone81 → zone82 → zone81 | 按 `type` 名称 |
| 充电投票台账 | `ksm_wnuw/ngn_fsjb` → `kziymrmw/nujxhwkc` → `xcdqacew/wdlbracn` | glob `/dev/*/*/business-votable/curr_max` |

> 模式的字符类必须含下划线（`[A-Za-z0-9_]+`）：实际混淆目录名形如 `ksm_wnuw`，
> 用 `[a-z]{5,}` 会漏掉它们。

## 第 9 项为什么重要

WebUI 页头曾经写死 `v2.0.5+boost`，而 `module.prop` 已经走到 `v2.0.7` —— **页面还在说自己是 v2.0.5**。
这类失效不报错、不影响功能，只是持续给出错误信息；开发期版本迭代快时几乎必然发生。

版本只有一个来源：`module.prop`。现行WebUI从`ctl.sh snapshot`的`meta.version`读取版本；`ctl.sh version`仍提供独立命令行读回。两者都读同一module.prop。检查项机械拦住硬编码回退：
`module/v2/webroot/` 与 `module/v3/webroot/` 下的 `*.html`、`*.js`、`*.css` 里出现 `vX.Y.Z` 形态的字面量即失败。

## 新增检查的判据

只加**机械可判、不依赖措辞**的检查。

措辞相关的判断在文本改写后会时灵时不灵，产生误报；而带误报的检查会被忽略或被关掉，
连带损害其他检查的可信度。宁缺毋滥。

## 检查自身怎么验证

写完检查不代表能拦住。必须做**负向测试**：人为注入一个已知会失效的改动，确认检查变红。

```sh
cp module/v2/uninstall.sh /tmp/u.bak
sed -i 's|^V=""|V=/dev/ksm_wnuw/ngn_fsjb/business-votable/curr_max|' module/v2/uninstall.sh
scripts/check.sh          # 应 FAIL 并指出行号
cp /tmp/u.bak module/v2/uninstall.sh
```

零命中的扫描**不能**证明合规——它检测不到语义改写。

## 检查范围与独立回归

- 文档检查使用scripts/check_docs.py，覆盖全部Markdown中的本地相对链接和表格分行；URL、托管平台Release链接与纯锚点分别处理。代码块中的示例不当作活链接。
- scripts/test_safety.py：真实shell片段场景、ctl命令与打包断言，节点均为临时文件。
- scripts/test_tj_layer.py：配置层、芯片保护、待恢复和卸载的临时文件回归。
- scripts/test_daemon_overhead.py：常态批量校验调用数、篡改/空确认等失败回退、普通读取与cat的兼容性。
- scripts/test_deploy_inplace.py：临时目录内的逐文件部署、复制/校验故障与回滚，不触碰安装目录。
- scripts/test_webui_units.js：页面语法、换算、状态与保存链路离线检查（默认值取自本机构建的 xtcd）；KernelSU页面保存需真机验收。
- module/v3/daemon 的 `go vet ./...` 与 `go test ./...`：Go 守护各包的表驱动单测，假 sysroot 临时目录。
- scripts/test_daemon_parity.py：v2 shell 守护完整副本与 v3 xtcd（v2 兼容开关）在同一假目录树上逐轮对拍，比较状态文件、日志与全部节点写入。
- scripts/test_module.sh：设备实验，隔离的是配置目录，不是sysfs。会停真机守护并写节点，需另行授权。
- pdp_window_trace.py / pdp_plm_trace.py：21/140项离线固件回放，输入固定镜像；锁、调度和末端执行使用替身。

机械门禁无法判定某句状态是否被新实测取代。当前交付以README和safety-audit的验收矩阵交叉核对，研究结论以lmh-mechanism速览及对应证据为准。

## 相关

- 模块验收：[safety-audit.md](safety-audit.md)
- 文档导航：[README.md](README.md)
