# v2.0.11 发布前验收证据（2026-10-07）

## 交付身份

- 验收候选：`xiaomi17_charge_thermal_v2.0.10_issue1-991bead4.zip`，SHA-256 `bbf00446b43ed2e38a38fb7dfa193bc379f93f8aacc0a5e4d4d535ab984a3364`，224 文件。
- 候选与 v2.0.11 正式包的模块文件只差 module.prop 的 version/versionCode。
- 部署：22:12 用新版 `scripts/deploy_inplace.sh` 原地部署（未重启手机），copied=223 bad=0，返回 0；部署前备份在设备 `/data/local/tmp/eta/module-backup-20261007-221209`。部署后逐文件比对 223 个一致、无多余文件、customize.sh 已删除。
- 用户配置 SHA-256 `4990bb43…` 部署前后一致。

## 正式发布

- 提交与标签：`cc3c08fa9bfb960453c7c57303bb59b14cd21996`（v2.0.11），CI 37636196632 成功，GitHub latest。
- 资产 `xiaomi17_charge_thermal_v2.0.11.zip`，952452 字节，SHA-256 `99948891254361fc1e9a2e150048baf7d012f42c2e7acc0b59d80efb5528b8c6`；重新下载与本地构建逐字节一致，与已部署候选只差 module.prop。
- 22:24 用 deploy_inplace.sh 原地部署正式包，copied=223 bad=0，部署前备份 `module-backup-20261007-222430`；读回 223 文件一致、无多余文件，守护以 v2.0.11 启动，状态同上，用户配置未变。

## 文件

| 文件 | 内容 |
|---|---|
| `engine-excerpt.txt` | 22:12 部署后守护启动到 WebUI 验收结束的日志 |

## 结论

1. **启动与接管**：守护重启后配置层直接认领系统目录中既有的 105 个文件（未重新复制），layer=active/nogpu，dynamic_tj 与 17 个降频点均为 105000，trip_bad=0，tj_sensor=ok，CPU 上限按用户曲线生效；日志无 not confirmed/error/incomplete。
2. **数据目录清单**：layer.manifest 207 行且无重复（两套载荷合并去重）。
3. **WebUI（用户）**：总览显示正常；过热保护面板显示 48.5°C/125°C，原样保存后配置中两项不变；充电曲线保存可写入并热重载。
4. **WebUI 保存竞态（助手）**：SukiSU 内页面无法稳定由无障碍操作，改为离屏浏览器加载已部署的同一份 index.html、注入手机实时 status/list 与模拟桥接（不写手机）。选“激进充电”预设并保存，保存回调挂起时把降温缓冲改为 3.0°C；放行后页面保留 3.0°C、保存栏仍在、提示“已保存；保存期间的新改动还没保存”。再次保存时连点被拦（“正在保存，请稍候”），第二次只发出一条命令且为 CHARGE_HYST 30。
5. 验收期间用户测试保存过的充电曲线已由助手改回原值，配置 SHA 回到 `4990bb43…`。

## 未覆盖

- CPU 上限写失败、芯片温度全失读、配置层撤不净与载荷哈希变化只在离线与手机临时目录中覆盖，未在真实节点上注入。
- 部署脚本的回滚路径未在真实模块目录上触发（只在临时目录用真实命令验证）。
