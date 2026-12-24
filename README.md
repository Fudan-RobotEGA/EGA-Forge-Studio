# EGA-Forge Studio

EGA-Forge 上位机工具集：跨平台命令行工具 **EGA-CLI**（`ega`）与 Windows 桌面端 **EGA-Studio**（`ega-studio`）。

- **EGA-CLI**：项目初始化、配置校验与代码生成、固件构建烧录、串口调试、变量读写、框架同步、Skill 管理。
- **EGA-Studio**：Windows 图形界面，串口/日志/曲线/变量面板、配置与状态机编辑、一键诊断。

生态中的仓库：本仓库提供工具；[EGA-Forge](https://github.com/Fudan-RobotEGA/EGA-Forge) 提供固件框架与模板（`ega init` / `ega sync` 自动拉取）；业务工程基于 EGA-Forge 创建并包含 `egaproject.toml`；[ega-forge-skills](https://github.com/Fudan-RobotEGA/ega-forge-skills) 提供 AI Agent Skills。

## 安装与更新

Windows（PowerShell，同时安装 CLI 与桌面端）：

```powershell
irm https://github.com/Fudan-RobotEGA/ega-forge-studio/releases/latest/download/install.ps1 | iex
```

Linux / macOS：

```bash
curl -fsSL https://github.com/Fudan-RobotEGA/ega-forge-studio/releases/latest/download/install.sh | bash
```

重开终端后验证并更新：

```bash
ega version
ega doctor --env-only
ega update                # 更新到最新正式版；--check 只检查，<版本号> 切换版本，--cli-only / --studio 单独更新
```

Windows 默认装到 `%USERPROFILE%\.ega\cli\ega.exe` 与 `%USERPROFILE%\.ega\studio\ega-studio.exe`（需要 WebView2 Runtime）；Linux/macOS 装到 `~/.ega/cli/ega` 并写入 shell 配置。可用环境变量：`EGA_VERSION`、`EGA_HOME`、`EGA_CLI_ONLY`（仅 Windows）、`EGA_NO_MODIFY_PATH`。

## 常用命令

在业务工程目录（或任意子目录）执行，均可加 `--help` 查看完整参数。

```bash
# 创建 / 接入 / 迁移项目
ega init my-robot            # 空目录新建；已有模板目录内运行则转换为业务项目
ega init --upstream ../EGA-Forge --version <版本号>
ega init --publish           # 交互式创建 GitHub 私有仓库并推送
ega migrate --dry-run        # 旧版（无 egaproject.toml）工程迁移预览

# 检查环境与工程
ega doctor [--verbose]
ega config check             # 校验目标 YAML
ega config generate          # 生成头文件与缺失脚手架（--check 只检查一致性）
ega config override-check    # 检查 CubeMX 覆盖项

# 构建与烧录
ega firmware build [target]
ega firmware flash [target]
ega firmware deploy robot --probe cmsis-dap

# 串口与调试
ega device ports
ega debug monitor [--raw --port <串口>]
ega var list / read <id> / write <id> <type> <value>

# 框架同步与 Skills
ega sync [<版本号>] [--force]
ega skill list --all / install <名字> / update / remove <名字>
```

全局参数：`--root <工程路径>`、`--target <目标名>`、`--format human|json|jsonl`。

## 桌面端（Windows）

```powershell
ega studio                    # 打开当前工程；--root <路径> 指定工程，--demo 使用演示数据
```

连接、日志、曲线与变量页面用于串口观测和在线调参；配置与状态机页面保存时自动生成目标代码；左下角「诊断」或 `Ctrl+7` 一键检查环境与配置。

## 从源码编译

- 仅 CLI：安装 Go 后 `go build -trimpath -o build/bin/ega ./cmd/ega`。
- 三平台 CLI、前端与 Windows 桌面端完整自检：`scripts/preflight.ps1`（Windows）或 `scripts/preflight.sh`（Linux/macOS），产物进 `build/bin/`。
- 单独构建前端：`npm --prefix studio/frontend install && npm --prefix studio/frontend run build`。

交叉编译（`CGO_ENABLED=0`）：

```bash
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-X main.Version=<版本>" -o build/bin/ega-windows-amd64.exe ./cmd/ega
GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags "-X main.Version=<版本>" -o build/bin/ega-linux-amd64 ./cmd/ega
GOOS=darwin  GOARCH=arm64 go build -trimpath -ldflags "-X main.Version=<版本>" -o build/bin/ega-darwin-arm64 ./cmd/ega
```

## 许可

Apache License 2.0，见 [LICENSE](LICENSE)。
