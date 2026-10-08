# v2.0.13 发布与安装（2026-10-08）

## 发布身份

- 提交 `87159a2cd3877b70e387177bb91f36a357733f10`（main），标签 `v2.0.13` 指向同一提交（annotated tag 对象 `d1a3fb7a…`）。
- CI 运行 37754767587 成功；GitHub Release v2.0.13 为 latest（发布 2026-10-08T09:10:11Z）。
- 资产 `xiaomi17_charge_thermal_v2.0.13.zip` 1759153 字节、437 文件，SHA-256 `0b9a4f14c66dea7b12bc0820b981f4c71d6bf1681a1c1637f8c3e413bdb85dce`；`.sha256` 核对 OK；用 `gh release download` 重新下载与本地 `scripts/build_module_zip.py` 构建逐字节一致（cmp）。
- 用 `scripts/release.sh` 发布（无 dry-run 先行；release.sh 内部先校验版本/CHANGELOG/工作区/分支）。

## 安装

- 下载的资产复制到手机 `/data/local/tmp/eta/release/`，`sha256sum -c` OK。
- `ksud module install` 成功；安装钩子输出「检测到已有配置，保留不动」，用户配置哈希 `a8ee39c7…` 不变（副本 config.conf.pre-install）。
- 安装暂存于 `/data/adb/modules_update/`（16 项，module.prop v2.0.13，system.prop 含阈值 52），update 标记已置；按 KernelSU 流程重启后生效。
- 这是首次以 KernelSU 安装路径（非原地部署）更新本模块，也是首次需要重启：system.prop 只在开机 post-fs-data 阶段加载。

## 重启后验收（待补）

- `getprop persist.sys.smartpower.display_thermal_temp_threshold` 应为 52；机身 46–52°C 区间滑动应保持 120Hz，logcat 不出现 `[Intercept] reason=thermalWarning`。
- 守护 alive、layer active/nogpu-nochg、dynamic_tj 105000、17 个降频点一致、配置哈希不变。
- WebUI snapshot/apply 在 SukiSU 页面逐项验收。
