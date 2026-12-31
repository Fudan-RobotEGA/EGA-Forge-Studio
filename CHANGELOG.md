# Changelog

本文件记录 EGA-Forge Studio（`EGA-CLI` 与 `EGA-Studio`）的独立发布变更。

## 0.8.3

- 全量升级 EGA-CLI 终端输出与视觉体验：建立统一的无框仪表盘渲染层（`internal/cli/ui`），在交互式终端提供渐变徽标、`▎` 顶栏、细分隔线、树形明细、CJK 与 ANSI 感知对齐表格与超宽截断，支持 Windows 原生 VT 色彩、`NO_COLOR`、`FORCE_COLOR`、`TERM=dumb` 与非 TTY 纯文本自动降级，全命令统一使用注入输出流并补充结构化错误与行动提示。
- 各命令专属交互反馈：`ega doctor` 新增顶部健康度总览进度条；`ega firmware build/flash/deploy` 支持 Ninja 实时编译进度条、构建后 Flash/RAM 占用率进度条与烧录完成提示音；`ega debug monitor` 新增遥测实时帧率与迷你波形火花条及退出会话统计；`ega config show` 折叠展示状态机流转箭头图，`generate` 与 `override-check` 采用彩色差分样式；`ega update` 支持实时下载进度条（百分比、已下载大小与速率）；`init` / `sync` / `migrate` / `skill` 联网阶段增加旋转 Spinner 与耗时反馈。
- 升级更新提醒动画：将 `egaflood` 正式接入后台版本提醒体系，支持真实 Release 变更日志抓取与按版本累计提醒次数；首次检测到新版本及之后每逢第 5 次播放完整动画（10 选 1 随机开场、递进刷屏、无框铺展变更日志与绿闪响铃），其余次数采用极速播报；`Ctrl+C` 即时恢复光标，非 TTY 或非 `human` 格式下自动静音。
- 统一 `--format` 输出契约：补齐 `version`、`config`、`var`、`debug monitor/send`、`update --check` 的 `json`/`jsonl` 输出与 `stderr` 结构化错误 JSON，不支持的格式显式拦截报错。
- 同步 `references/EGA-Forge` 至 v0.7.3。

## 0.8.2

- 配置与校验：修正 `decodeNode` 调用签名使工程可编译；`mergeMapping` 改为按 source 键序重建并保留已有键节点与注释；`ParseVarValue`/`encodeVarValue` 增加整数范围与浮点有限性校验；`debug.enabled` 必须为布尔值；自定义设备名须为可用 C++ 标识符，CAN 组至少配置一个非零接收 ID；生成目录保护扩展到 `app/custom` 与 `config/` 前缀；覆盖项文件路径统一使用 `CheckProjectPath`（拦截越界、`.git` 与符号链接）；`-dev` 开发版本跳过 `min_cli` 拦截；`findOverrideValue` 只在赋值号右侧匹配并避免命中标识符内的数字；`asNumber` 拒绝 NaN/Inf。
- 调试与同步：串口读取变量改用独立的完成通道通知断开，消除关闭已关闭通道与延迟匹配的竞态；串口写入处理短写并串行化；`ega sync` 只清理实际删除同步文件的父目录，`samePath` 先解析符号链接；`ega doctor` 检查 `robot.hpp` 是否声明 `start(`。
- Studio 与脚本：配置页 `debug.messages`/`telemetry_fields` 缺失时自动创建；设备编辑切换类型时清理不适用字段并补齐 `reversed`/`reduction_ratio`；无目标时禁用状态机页；安装脚本下载公开 Release 资产改为匿名下载，`install.sh` 参数解析修正。
- 模板：`app/tasks/pipeline.cpp` 落后拍不再执行任何动作也不再喂狗，由看门狗兜底复位；`app/robot.hpp` 的 `zero_all()` 恢复为内部方法。
- 同步 `references/EGA-Forge` 至 v0.7.2（要求 CLI ≥ 0.8.2）。

## 0.8.1

- 启动生成：`Robot::start()` 只唤醒并等待非 `ignore` 策略的执行器；生成文件顶部提供 `wait_online(ready, tick, retry, timeout_ms, retry_ms)` 模板；等待中每拍用设备 `safe_stop()` 保活并 `update()`（1 ms 节拍），每 5 ms 未上线重试 `revive()` + `service()`；`wake_all()` 每台发出唤醒帧后推进一拍 `service()`。
- 模板：`app/tasks/pipeline.cpp` 落后拍仍执行 `safety_output()` 与 `iwdg::feed()`。
- 同步 `references/EGA-Forge` 至 v0.7.1（要求 CLI ≥ 0.8.1），刷新 `testdata/golden` 基线。

## 0.8.0

破坏性变更：启动与安全收敛到 `Robot`，默认模板统一示例化，Debug 与协议生成精简；需搭配 EGA-Forge v0.7.0。

- 启动与安全：生成代码删除 `robot_startup` 与 `master_enable`，改为 `Robot::start()`（关闸、唤醒执行器、逐台等待在线、超时重启）与 `Robot::wait_for()`；是否出力只由 `set_output_allowed(true)` 决定；设备 `init()` 后默认关闸，DM 失能/故障反馈不再维持在线，主动 `disable()` 会锁存到 `enable()`。
- 默认模板：`config/targets/robot.yaml` 与 `app/context.hpp` 精简为示例，设备、遥测、变量、状态机与覆盖项统一使用 `example_` 前缀（状态机 `example_chassis` / `example_gimbal`）；`app/main.cpp` 改为普通脚手架文件，删除 `main.cpp.template`。
- Debug 精简：删除 `log_typed`、模板日志重载、`log_firewater` 与 `debug.log/telemetry/vartable` 子开关，只保留 `enabled`；Studio 移除 FireWater 日志到曲线解析；保留 `print_text` 与裸串口文本。
- 协议底层：`Writer/Reader` 与 `StreamParser<Spec>` 统一到 `comm`（`comm/payload.hpp`、`comm/stream.hpp`），遥测生成改用 `Writer`；Debug、USB、板间 UART 与裁判系统共用帧模板；USB 链路载荷上限由 64 提高到 250 字节；没有 `protocol` 设备时不再生成空的 `device_protocol_generated.hpp`；裁判诊断合并为 `frame_error_count`。
- 文档与配置：`project.schema.yaml` 的 description 改为中文；EGA-Forge 文档重写为 `docs/` 并新增 `cheatsheet.md`、`concepts/protocol.md`；README 重写。
- 同步 `references/EGA-Forge` 至 v0.7.0（要求 CLI ≥ 0.8.0）。

迁移提示：

- 目标 YAML 删除 `safety.master_enable` 与 `debug.log/telemetry/vartable`，启动后改用 `robot.start()` + `robot.set_output_allowed(true)`、`debug.enabled`。
- 自定义设备若直接 include 了 `device/protocol_payload.hpp`，改用 `comm/payload.hpp` 与 `ega::comm::Writer/Reader`；重新生成 `app/generated/` 并同步模板 `app/robot.hpp`、`app/robot.cpp`、`app/pipeline/init.cpp`。

## 0.7.0

破坏性变更：移除 Bench 台架采集与固件变体（`variant`）概念，工具集与配置进一步精简。

- 移除 Bench 台架采集：删除 `internal/bench`、`internal/daq` 与 `ega bench` 命令组（`hello` / `capture` / `inspect` / `analyze` / `report` / `run`），同步移除采集进度条。
- 移除固件变体：`egaproject.toml` 不再使用 `[targets.*].variant`，固件构建不再传入 `-DEGA_FIRMWARE_VARIANT` 与 `-DEGA_CONFIG_PROFILE_BENCH`；目标 YAML 中的 `daq` 段不再被接受；旧清单残留的 `variant` 字段由 `ega doctor` 给出删除提示。
- 精简 `ega migrate` 与 `ega doctor`：`ega migrate` 不再推断 Bench 目标、不再重命名 `config/targets/test.yaml`，也不再清理 Bench 场景；`ega doctor` 不再要求 `_cmake/` 目录。
- EGA-Studio 同步精简：配置页移除 Bench 目标与固件变体相关的入口、字段和提示，配置变体页仅保留安全与恢复设置。
- 整理公共工具：固件新增 `_egadapter/algorithm/utils.hpp`，以编译期查表统一 CRC16（`0x8408`）/ CRC8（`0x8c`）与小端读写，替换散落在 Debug、BoardComm UART、USB 链路、裁判系统与遥控器中的重复实现；上位机 `internal/protocol` 的 CRC16 同步改为查表实现，既有线协议格式保持不变。
- 更新 `AGENTS.md`、`README.md` 与 `references/EGA-Forge`、`references/ega-forge-skills` 子模块至移除 Bench 与固件变体后的版本，清理残留引用并补充 `algorithm/utils` 文档说明。

迁移提示：

- 业务工程请从 `egaproject.toml` 删除 `[targets.*].variant`、`[targets.bench]` 与 `[sync].managed` 中的 `_bench/`，并删除 `config/targets/bench.yaml`、`bench/` 与 `_bench/` 目录；包含 `daq` 段的目标 YAML 将不再通过校验。

## 0.6.12

- 全面支持 Windows / Linux / macOS 三端 EGA-Studio 的安装、更新与启动：`ega update`（含 `--studio`）与 `ega studio` 适配 Linux（`~/.ega/studio/ega-studio`）和 macOS（`~/.ega/studio/ega-studio.app`，支持 `.zip` 校验解压、清除隔离属性与原子替换）。
- 更新 Linux / macOS 共用安装脚本 `scripts/install.sh`，默认同时安装 `ega` CLI 与对应平台的 EGA-Studio 桌面端（支持 `--cli-only` / `EGA_CLI_ONLY=1` 跳过桌面端）。
- 将 GitHub Actions 自动发布流水线（`.github/workflows/release.yml`）升级为两阶段发布：三端 CLI 与 Windows / Linux 桌面端构建完成后立即发布 Release，macOS 桌面端构建完成后自动补传并合并 `checksums.txt`；`ega update` 与 `install.sh` 在窗口期内缺失桌面端资产时优雅跳过而不中断 CLI 更新。

## 0.6.11

- EGA-Studio 桌面端新增 macOS 与 Linux 平台适配：补齐 macOS 原生应用菜单（支持 `Cmd+C/V/X/A/Z` 与 `Cmd+1..7` 页面切换）、macOS/Linux 本地目录与文件打开（`open` / `xdg-open`），并在图形启动器下自动补全常用工具链 `PATH`。
- 更新本地构建脚本 `scripts/preflight.sh`，支持在 macOS 与 Linux 本地原生构建当前平台的 EGA-Studio 桌面端。
- 新增 GitHub Actions 自动发布流水线（`.github/workflows/release.yml`），推入版本标签后自动构建三平台 CLI 及 Windows / Linux 桌面端并发布 GitHub Release。

## 0.6.10

- 增强 CLI 自动更新提示：统一改用 `[INFO]` 状态标签，并为 `EGA-CLI` 更新与 `EGA-Forge` 同步分别增加 `EGA UPDATE` / `EGA SYNC` ASCII 横幅（两者同时可用时自动合并展示于 `EGA UPDATE` 下）。
- 优化 `ega sync` 与 `ega init` 提示文案：在 `forge` 模板源仓库执行 `ega sync` 时补充引导使用 `ega init` 转为机器人项目，并统一将 `ega init` 中「业务项目」表述调整为「机器人项目」。
- 精简 `README.md` 中的 `ega skill` 说明并更新 `references/ega-forge-skills` 参考子模块至最新提交。

## 0.6.9

- 新增 `ega skill` 命令组（`list` / `info` / `install` / `update` / `remove`），用于在 Forge 工程中管理 `.agents/skills/` 下的 AI Agent Skills，并记录版本、标签、提交号与内容摘要至 `.agents/ega-skills.lock`（不改动 `egaproject.toml` 与 `AGENTS.md`）。支持在工程外直接浏览仓库目录与查看详情、在 0.3.x / 0.4.x 旧版工程安装 `ega-migrate`，以及通过 `--upstream` 与 `--release` 使用本地 Git 仓库离线验证；提供 `--dry-run` 预览、`--check` 检查更新、`--yes`、`--force`、`--format json/jsonl` 与原子暂存回滚保护。
- 统一 CLI 命令行状态输出规范：`ega update`、`ega init`、`ega migrate`、`ega sync`、`ega device`、`ega var`、`ega bench run`、`ega debug record` 与 `ega skill` 的进度、结果、跳过及警告提示统一使用 `[INFO]` / `[OK]` / `[WARN]` / `[SKIP]` 状态标签，并为 `ega update` 与 `ega skill` 联网查询补充进度提示。
- 新增 `references/ega-forge-skills` 参考子模块及对应 `README.md` 使用说明（源码编译与单元测试不依赖子模块初始化）。

## 0.6.8

- 统一 EGA-Studio 本地配置、运行状态与 WebView2 缓存目录至 `~/.ega/studio/`（支持 `EGA_HOME` 覆盖）：主题与曲线偏好（原始字节开关、连线方式、时间窗口）原子持久化到 `settings.json`，窗口几何与最近工程列表持久化到 `state.json`（兼容从旧 `window.json` 自动迁移窗口位置与尺寸），WebView2 数据目录迁至 `~/.ega/studio/webview`。
- 在 EGA-Studio 左下角「⋯」弹出菜单新增「最近工程」快速切换入口（最多保留 5 个有效工程，自动按路径去重并过滤已删除目录），优化菜单溢出滚动与长工程名省略排版。
- 精简 EGA-Studio 各页面冗余的次级标签、静态提示语与底部状态栏信息，界面展示更紧凑清晰。

## 0.6.7

- 修复 `ega doctor` 在 Windows 上解析 `PATH` 时的误报问题：忽略当前工作目录中的同名文件（如旧版工程残留的 `ega.cmd`），避免触发 `exec.ErrDot` 而跳过 `PATH` 查找导致误报工具缺失。
- 重构并清理 CLI 与 EGA-Studio 中的冗余代码和重复辅助逻辑，精简并整合重复测试用例。
- 重写 `README.md` 为面向使用者的上手指南，梳理仓库关系、安装更新、常用工作流与从源码编译说明。

## 0.6.6

- 新增 `ega init` 项目初始化命令：支持在新目录或空目录（含无历史、无暂存的空 `.git` 目录）从上游拉取最新稳定模板（`>= v0.5.0`，支持 `--upstream` 与 `--version` 离线指定）创建业务项目，自动原地更新 `egaproject.toml`（保留原注释与排版）、生成默认目标代码并初始化本地 Git；支持将已有 `forge` 模板仓库就地转为 `robot` 业务项目（覆盖或清理已有生成文件前单独确认），重复执行自动识别并跳过；内置根目录、个人常用目录及嵌套工程路径保护。
- 新增 `ega init --publish` 可选发布流程：默认纯本地初始化，仅在显式指定 `--publish` 并经两次交互确认后校验 GitHub 登录、仓库命名与组织成员权限（支持 `--owner` 指定组织或个人账号），精准提交本次初始化或已暂存范围、创建空私有仓库并推送当前分支历史；支持将原模板 `origin` 保留为 `upstream`，并通过按仓库隔离的临时环境变量安全传递认证头，避免凭据落盘或与本机既有 `extraHeader` 冲突。

## 0.6.5

- 新增 `custom` 自定义设备类型配置校验与代码生成支持：支持按端口自动区分 CAN / UART 链路（CAN 端口成对校验 `tx_id` 与 `rx_id`，UART 端口禁止配置 CAN ID），支持自定义设备自身共用同一个 CAN ID 作为收发标识，开放 `safety.on_offline: stop` 离线策略；生成代码自动包含 `custom/<实例名>.hpp` 并映射为 `ega::app::custom::<PascalCase(实例名)>`，接入构造、安全停机/恢复与启动等待接线。
- EGA-Studio 设备配置页面同步支持自定义设备：在设备目录中新增「自定义设备」（可选 CAN 或 UART 端口）与 `stop` 安全策略选项，并在选择 UART 端口时自动清理并隐藏发送/接收 ID 输入框。

## 0.6.4

- EGA-Studio 全面适配 `egaproject.toml` 多目标与 `variant` 声明式架构：支持以 `--root`、`EGA_ROOT` 或向上查找定位工程（检测旧版工程并引导迁移），拆分「编辑目标」与「调试目标」，按 `competition` / `bench` 自适应启用配置、状态机与调试页；共享 `internal/config` 目标校验、生成目录安全检查与状态机接线逻辑，保存与生成前确认影响范围，切换编辑目标保留调试连接与数据。
- 新增 `ega studio` 启动命令：从当前工作目录启动 EGA-Studio 桌面端并立即返回终端，支持 `--root` 与 `--demo`，优先启动同目录可执行文件并回退查找 `$EGA_HOME/studio/ega-studio.exe`。
- 新增 Studio 只读「工程诊断」页面（`Ctrl+7` 或点击状态栏工程名）：与 CLI 共享 `internal/doctor`、`internal/update`、`internal/probe` 核心探测与版本缓存逻辑，展示本机开发环境、全目标配置与代码一致性、同步路径状态及 Studio / CLI / Forge 版本检查；支持对打开失败的目录单独诊断且保留原工程会话，并可直接跳转至对应目标的配置或状态机页面。
- 优化诊断与同步体验：Bench 目标在生成目录缺失或为空时按需跳过代码一致性检查（已有产物仍完整校验）；`ega sync` 保留上游 Git 失败时的真实报错信息；统一 CLI、Studio 与文档中的同步路径及状态文案，去除直译腔表述。

## 0.6.3

- 新增 `ega migrate` 旧版工程（0.3.x / 0.4.x）迁移与验证命令：支持 `--dry-run` 预览、`--to` 指定目标版本、`--yes`、`--force`、`--no-backup` 与 `--build` 编译验证；自动识别旧版工程并生成 `egaproject.toml`（将旧 `config/targets/test.yaml` 自动对齐重命名为 `bench.yaml`）、清理旧框架残留、同步新版框架文件、精确改写业务源码行首 `#include "_ega/..."`、创建本地 Git 回滚标签 `pre-migrate-*`，并在迁移后自动运行 `ega doctor` 验证。
- 增强旧版工程识别与诊断：在旧工程中执行常规命令或 `ega doctor` 时自动检测旧版结构并引导迁移；`ega doctor` 新增 `app/robot.hpp` 的 `v0.3.1+` 安全接口缺失检测，并优化构建目标摘要去重显示。
- 增强 `ega sync` 上游清单同步能力：同步前自动读取目标版本的 `egaproject.toml`，拦截不兼容的 `manifest_version` 大版本升级（引导运行 `ega migrate`）与过旧的 CLI 版本（引导运行 `ega update`），并在用户确认（或 `--yes`）后原地更新 `[forge].version`、上游抬高的 `[forge].min_cli` 及 `[sync].managed` 增量，保留用户的 `[project]`、`[targets]`、`[sync].exclude` 与自定义注释。

## 0.6.2

- 升级自动版本检测为**零阻塞后台刷新架构**：统一缓存至 `~/.ega/update-check.json`（成功缓存 24 小时、断网/超时失败冷却 6 小时、后台拉起 1 分钟防并发冷却），前台命令结束时仅读本地缓存即刻输出提示，缓存过期时通过脱离终端的后台进程静默刷新，避免赛场或离线环境下阻塞前台命令。
- 新增 **EGA-CLI 自身更新提示**，并与 **EGA-Forge 工程更新提示**统一收口：检测到新版本时在交互终端向 `stderr` 提示运行 `ega update` 或 `ega sync`（含备份提醒）；开发版 CLI、模板源仓、`doctor`/`version`/`update`/`sync` 等命令及非 TTY 场景自动静默。
- 执行 `ega update` 与 `ega sync` 时顺手刷新本地版本缓存，避免更新后残留旧提示。

## 0.6.1

- 全面升级 `ega doctor` 为离线只读工程诊断：支持同时或分别检查本机开发环境（含 PATH 中的 `ega` 可用性与版本一致性）与 Forge 工程（`egaproject.toml` 清单与 `min_cli` 版本门禁、工程目录与脚手架、全部构建目标与 `CMakePresets.json` 预设/工具链、YAML 配置与生成文件一致性、状态机接线、CubeMX `overrides` 漂移、战队文件同步规则）；新增 `--verbose`、`--env-only`、`--project-only`、`--all-targets`，完善 `--strict` 与 `--format json` 报告输出。
- 抽取 `internal/cmake` 与 `internal/syncrules` 公共包，统一固件构建、文件同步与离线诊断的预设解析及路径规则校验。
- 重构竞赛应用脚手架模板为内置嵌入文件，并为 `app/main.cpp` 提供兜底补齐。
- 清理 `internal/` 中未使用的冗余代码，完善跨平台测试覆盖。

## 0.6.0

- 新增 `egaproject.toml` 项目总清单解析与校验：以 `egaproject.toml` 作为项目根目录识别与单一事实来源，接入 `manifest_version` 与 `[forge].min_cli` SemVer 版本门禁（不再兼容无 `egaproject.toml` 的旧工程）。
- 全链路切换为 `[targets]` + `variant` 声明式驱动：`config`、`firmware`、`bench` 等命令均从 `egaproject.toml` 读取目标配置、生成目录、`variant`（`competition` / `bench`）及 CMake 预设，并在调用 `cmake --preset` 时显式透传 `-DEGA_CONFIG_TARGET` 与 `-DEGA_FIRMWARE_VARIANT`。
- 适配 Bench 目录重构：标准实验场景默认目录迁至 `_bench/scenarios/`；将 `ega generated check` 合并为 `ega config generate --check`（移除顶层 `ega generated` 以及多目标共享目录易冲突的 `--all` 参数，按目标逐个生成与校验）。
- 重写 `ega sync` 为基于 `[sync].managed` / `[sync].exclude` 的类 `.gitignore` 路径规则同步（锚定项目根目录，支持 `dir/`、单文件、`*`、`?`、`**`）：增加 `type = "forge"` 模板仓保护、受管路径脏改动拦截、`--force` 强制覆盖、路径越界与符号链接防逃逸保护、未变更文件跳过写入优化，并在同步完成后原地更新 `[forge].version`；后台更新提示同步改读 `[forge].version` 与 `[forge].upstream`。
- 移除独立快照 `testdata/project/` 及依赖它的旧测试，新增 `references/EGA-Forge` submodule 供后续开发参考。

## 0.5.2

- 规范 `--root` 与项目根目录解析：统一收口到 `utils.ProjectRoot`（支持 `EGA_ROOT` 环境变量回退），将相对路径转为绝对路径并校验目录有效性，修复相对路径 `--root` 下构建与烧录路径双重拼接的问题；改进自动向上查找逻辑，要求同时具备 `CMakeLists.txt` 与 `config/targets`，避免在含子 `CMakeLists.txt` 的目录中误判。
- 补齐 `ega bench report` 对 `--root` 与 `bench/runs/<运行名>` 的支持，同时保留直接指定本地实验目录的离线使用方式。
- 改进 `ega firmware`（`build` / `flash` / `deploy`）：提前解析 `CMakePresets.json`（及可选 `CMakeUserPresets.json`）校验预设并计算真实 `binaryDir`；为 `flash` / `deploy` 新增 `--file` 参数以支持指定固件烧录；未找到默认产物 `bin/EGAForge` 时列出可烧录候选（`.elf` / `.hex` 或无后缀 ELF）并引导使用 `--file`。
- 优化 Windows `ega update` 自我更新体验，静默处理当前进程占用的 `.old` 备份文件。

## 0.5.1

- 升级 `ega doctor`：支持脱离固件工程目录独立运行，完整检查构建必需工具（`cmake >= 3.22.0`、`ninja`、`arm-none-eabi-gcc/g++/objcopy/size`）与可选工具（`openocd`、`git`），按平台输出可直接执行的安装命令，并支持 `--format json` 与 `--strict`。
- 为 `ega firmware`（`build` / `flash` / `deploy`）与 `ega sync` 增加前置工具链预检，缺失或版本过低时快速失败并引导运行 `ega doctor`。
- 优化跨平台安装脚本（`scripts/install.ps1` / `scripts/install.sh`）：修复 PowerShell `irm | iex` 与 zsh 兼容性，优先通过重定向解析最新版本并统一 ASCII 英文输出，安装完成后自动进行非阻塞工具链检查与提示。

## 0.5.0

- 采用标准 Go 项目布局（`cmd/ega/`、`internal/`、`studio/`、`testdata/`），支持仓库独立构建、测试与发版。
- CLI 帮助描述与提示文案中文化，并将 `update` 子命令重命名为 `sync`。
- 新增独立发布前自检脚本（`scripts/preflight.ps1` / `scripts/preflight.sh`）与正式发布脚本（`scripts/release.ps1` / `scripts/release.sh`）。
- 发布资产统一带平台架构后缀（`ega-windows-amd64.exe`、`ega-linux-amd64`、`ega-darwin-arm64`、`ega-studio-windows-amd64.exe`）并附带 `checksums.txt`；`ega version` 输出增加运行平台与架构信息。
- 新增跨平台一键安装脚本（`scripts/install.ps1` 支持 PowerShell 5.1/7，`scripts/install.sh` 支持 Linux bash / macOS zsh），安装至 `~/.ega/cli` 与 `~/.ega/studio` 并自动配置全局 `PATH`。
- 新增 `ega update` 自我更新命令（支持 `--check`、`--cli-only`、`--studio`、`--force` 及指定版本），通过 `checksums.txt` SHA-256 与冒烟校验后原子替换本地二进制。
- `ega sync` 与上位机二进制更新解耦，仅负责同步固件工程代码。
