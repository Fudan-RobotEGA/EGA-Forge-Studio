# AGENTS.md

本文件约束 `ega-forge-studio` 的开发与维护。**上位机代码由 AI 实现，只验收功能、不做人工代码 review**：注释、可读性与实现细节不作要求，以行为正确和验证门禁通过为准；但生成器拼出的固件代码与模板仍按固件规范写。

## 硬性规则

- 默认只读：只读取、搜索、分析并给出方案，不修改文件、配置或运行改变状态的命令。
- 仅当用户最新消息以「【/do 已授权】」开头时执行该消息要求的修改；授权只对当条消息有效。
- 不要向用户复述规则或反复请求授权；只读时正常回答，需要动手时顺带一句「用 /do 授权」。
- 预计超过约半分钟的命令放终端窗口或后台跑，先返回，再用 read 或日志看进度。

## 架构边界

- `cmd/ega/` 是薄入口；`internal/cli/` 与 `studio/` 调用 `internal/` 共享核心包，**禁止 CLI 与 Studio 互相引用**。
- 前端通过 `studio/frontend/src/api.ts` 封装 `window.go.main.App` 与 `window.runtime`；改 `studio/*.go` 暴露的方法名、参数、返回值或 JSON 字段时，同步更新 TS 类型与组件。
- `egaproject.toml` 归业务工程所有，是 `min_cli`、`[targets]`、`[sync]` 的单一事实来源；CLI 只做显式写入（`init` 写初值、`migrate` 生成清单、`sync` 按确认更新版本/规则），不静默改写用户字段。
- 修改配置 schema、设备型号或生成器时，同步 `internal/config/`、Studio 前端配置模型与 `testdata/`。

## 跨平台

`cmd/ega/` 与 `internal/` 必须保证 Windows amd64、Linux amd64、macOS arm64（`CGO_ENABLED=0`）均可编译运行；路径用 `path/filepath`，OS 专属逻辑用构建标签或文件名后缀隔离。

## 测试与临时文件

- 单元测试与被测源码同目录，`*_test.go`，直接用 `go test ./...`、`go vet ./...`；测试在 `t.TempDir()` 自包含，不依赖外网、硬件或 `references/`。
- Go/npm/Vite/Wails 的临时目录与缓存统一指向 `.temp/`（`GOTMPDIR`、`GOCACHE`、`npm_config_cache` 等）；保留 `studio/frontend/dist/.gitkeep`，不向跟踪目录写构建产物。
- 编译后把 CLI 覆盖输出到 `build/bin/ega-windows-amd64.exe`、`build/bin/ega-linux-amd64`、`build/bin/ega-darwin-arm64`；Wails 桌面端在 `.temp/studio/` staging 后拷贝为 `build/bin/ega-studio-windows-amd64.exe`。
- 文本文件统一 LF（`*.cmd` 为 CRLF）。

## 验证门禁（按改动范围）

| 改动范围 | 必跑验证 |
| --- | --- |
| `cmd/**`、`internal/**`、`tests/**`、`testdata/**` | `gofmt -l`、`go vet ./...`、`go test ./...`（跨模块跑全量）、三平台 CLI 构建到 `build/bin/` |
| `studio/frontend/**` | `npm --prefix studio/frontend run build` |
| `studio/*.go`、`studio/wails.json`、`build/windows/*` | `gofmt`、`go vet ./studio`、`go test ./studio`；绑定/打包改动跑 `scripts/preflight.{ps1,sh}` |
| `go.mod` / `go.sum` | `go mod verify` |

## 文案、提交与发版

- 文档、注释、CLI 帮助与 UI 文案以中文为主；专有名词、命令参数、配置键、协议字段保留英文；避免硬译腔与内部视角用语（如用「同步路径/排除路径/目标目录/点击展开」）。
- 允许常规 Git 操作；Commit 使用英文 Conventional Commits（`feat:`、`fix:`、`refactor:`、`docs:`、`test:`、`chore:`），单次聚焦单一主题；提交前确认无 `.temp/`、构建产物或无关改动。
- 「做发版准备」时（不自动推送 `origin/main`、不打 Tag、不创建 Release）：`dev` 确认版本并更新 `VERSION`、`CHANGELOG.md` → `chore(release): prepare v<版本>` 提交并推送 `origin/dev` → 合并到本地 `main` → `main` 运行 `scripts/preflight.sh`（Windows 用 `.ps1`）→ 汇报结果并提示用户执行 `scripts/release.ps1 -SkipPreflight`，完成后切回 `dev`。
