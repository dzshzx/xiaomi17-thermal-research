# module/v3 开发指南

- **配置包**：`thermal/`、`thermal-nogpu/`、`thermal-nochg/`、`thermal-nogpu-nochg/` 四套配置文件组绑定当前 ROM 的 `/odm/etc` 哈希，ROM 升级后运行 `go -C tools run ./cmd/xtctool dyntj-strip` 重新生成。
