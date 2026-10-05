# 仓库检查

`scripts/check.sh` 的检查项与由来。**每条都对应一次真实故障**——原则是机械违规用检查拦，不靠文档劝阻。

```
scripts/check.sh            # 或 scripts/check.sh --quiet
```

CI（`.github/workflows/release.yml` 与模板 `ci/release.yml`）在发布前也会跑它。

## 检查项

| # | 检查 | 拦住什么 |
|---|---|---|
| 1 | 禁止字面量设备节点路径 | **已造成两次真实故障**（见下） |
| 2 | 全部 `.sh` 通过 `sh -n` | 语法错误要等真机运行才暴露 |
| 3 | `state.txt` 生成语句单键 | WebUI 按行解析，一行多键会让字段恒空 |
| 4 | 文档链接可解析 | 索引断链 → 接手者找不到现役答案 |
| 5 | `docs/` 无孤儿文档 | 无人引用的文档等于不存在（接手者找不到） |
| 6 | 无构建产物入库 | 分发源应是 GitHub Releases |
| 7 | CI 模板与 workflow 同步 | 改一处忘另一处 |

## 为什么第 1 项最重要

设备上的编号与路径**每次重启都可能变化**，写死会**静默失效**——日志看起来正常，功能已经没了。

| 故障 | 后果 | 时期 |
|---|---|---|
| votable 台账路径随机化 | 充电限流完全未生效，却仍写 `charge: limit ...` 日志 | v2.0.0–v2.0.6 |
| `uninstall.sh` 残留旧路径 | 卸载时 `force` 复位被静默跳过 | v2.0.7 一度漏改 |

三类必须动态解析的对象：

| 项目 | 实测变化 | 解析方式 |
|---|---|---|
| 冷却设备编号 | `32/33` → `30/31` → `31/33` | 按 `type` = `cpu-cluster0/1` |
| 温度传感器 | `quiet_therm` = zone81 → zone82 → zone81 | 按 `type` 名称 |
| 充电投票台账 | `ksm_wnuw/ngn_fsjb` → `kziymrmw/nujxhwkc` → `xcdqacew/wdlbracn` | glob `/dev/*/*/business-votable/curr_max` |

> 注意：模式的字符类必须含下划线（`[A-Za-z0-9_]+`），实际目录名形如 `ksm_wnuw`。
> 早期版本用 `[a-z]{5,}` 会漏掉带下划线的目录——**检查自身也要做负向测试**。

## 一条被撤掉的检查

最初第 5 项是「`AGENTS.md` 版本号未漂移」。实施后发现**误报**：`AGENTS.md` 里
`module/` 顶层是 `v1.0.0` 历史源码」是对历史版本的**正当引用**，不是陈旧声明。

带误报的检查比没有更糟——它会被忽略或被关掉，连带损害其他检查的可信度。
于是换成机械可判、不依赖措辞的「文档索引无孤儿」。

> 版本号本身也不该写进 `AGENTS.md`：它是环境里一条 `sed` 即得的 cache，写进去只会漂移。

## 检查自身怎么验证

写完检查不代表能拦住。必须做**负向测试**：人为注入一个真实故障，确认检查变红。

```sh
cp module/v2/uninstall.sh /tmp/u.bak
sed -i 's|^V=""|V=/dev/ksm_wnuw/ngn_fsjb/business-votable/curr_max|' module/v2/uninstall.sh
scripts/check.sh          # 应 FAIL 并指出行号
cp /tmp/u.bak module/v2/uninstall.sh
```

第一次写这个检查时，负向测试**没有变红**——模式漏了下划线。修好后才算数。

## 相关

- 模块守护逻辑的隔离测试：`scripts/test_module.sh`（11 项，覆盖曲线/保险丝/boost/单实例/陈旧锁）
- 文档索引与状态：`docs/README.md`
