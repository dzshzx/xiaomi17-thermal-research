# Scene 性能调节页取证（阶段：分工边界）

对应文档：`docs/scene-coexistence.md`。

Scene 版本 9.3.8（versionCode 920260712），包名 `com.omarea.vtools`。

| 文件 | 内容 |
|---|---|
| `profile.json` | **性能调节页（`activity_cpu_control`）的完整档位定义**：`alias`（节点别名）、`presets`（组合动作）、`schemes`（4 档：powersave/balance/performance/fast，各含 app/game 两套） |
| `_Games.json` | 游戏（`*`）在各档下的 `@cpu_freqs_max`/`@cpu_freqs_min`/`@target_loads`/FAS 目标 |
| `before_scene-off.txt` / `after_scene-off.txt` | 关闭动态档位前 / 重启后的核验记录 |
| `live-*.txt` | 开启状态下的档位指纹实测 |
| `dynamic/` | 档位动态性对照实验（保屏 vs 熄屏、静置 vs 满载）与结论 |
| `_Apps.json` | 普通应用在各档下的 active/inactive 参数 |

配置文件读取路径（Debian 共享挂载）：
`/workspace/mounts/data/data/com.omarea.vtools/files/{profile,_Games,_Apps}.json`

