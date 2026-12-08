# 仓库检查

`scripts/guard.sh`（仓库代码规范检查）各项检查的由来、写检查的规矩，以及检查器管不到、写 shell 时要记住的事。检查项本身以脚本为准。

## 第 1 项的由来

设备上的编号与路径每次重启都可能变化。写死时失效是静默的：日志照常写成功，功能已经不在了。

| 故障 | 后果 | 影响版本 |
|---|---|---|
| votable 台账路径随机化 | 充电限流完全未生效，却仍写 `charge: limit ...` 日志 | v2.0.0–v2.0.6 |
| `uninstall.sh` 未同步动态解析 | 卸载时 `force` 复位被静默跳过 | v2.0.0–v2.0.7 |

三次开机的实测变化：

| 项目 | 实测变化 | 解析方式 |
|---|---|---|
| 冷却设备编号 | `32/33` → `30/31` → `31/33` | 按 `type` = `cpu-cluster0/1` |
| 温度传感器 | `quiet_therm` = zone81 → zone82 → zone81 | 按 `type` 名称 |
| 充电投票台账 | `ksm_wnuw/ngn_fsjb` → `kziymrmw/nujxhwkc` → `xcdqacew/wdlbracn` | glob `/dev/*/*/business-votable/curr_max` |

## 第 9 项的由来

WebUI 页头曾写死 `v2.0.5+boost`，而 `module.prop` 已经走到 `v2.0.7`。这类失效不报错、不影响功能，只是持续给出错误信息。页面上的版本只有一个来源：所装模块的 `module.prop`（正式包的版本由发版工作流写入）。

## 写检查的规矩

- 只加机械可判、不依赖措辞的检查。带误报的检查会被忽略或关掉，连带损害其他检查的可信度。
- 写完必须做负向测试：人为注入一个已知会失效的改动，确认检查变红。零命中的扫描不能证明合规，它检测不到语义改写。

```sh
cp module/v3/uninstall.sh /tmp/u.bak
sed -i 's|^V=""|V=/dev/ksm_wnuw/ngn_fsjb/business-votable/curr_max|' module/v3/uninstall.sh
scripts/guard.sh          # 应 FAIL 并指出行号
cp /tmp/u.bak module/v3/uninstall.sh
```

## 写 shell 时检查器管不到的坑

- dash 下特殊内建 `:` 的重定向失败会直接退出整个脚本，`{ :; }` 写法同样退出；要容忍重定向失败时用普通内建 `true`。
- busybox ash 的 `sleep` 是内建，不查 `PATH`；测试里要替换 `sleep` 只能改成同名函数，放模拟脚本到 `PATH` 无效。
