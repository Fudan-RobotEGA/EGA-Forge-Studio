# EGA-Forge Studio

EGA-Forge 上位机工具集，包含跨平台命令行工具 **EGA-CLI**（`ega`）与 Windows 桌面端 **EGA-Studio**（`ega-studio`）。

- **EGA-CLI（`ega`）**：支持 Windows、Linux 和 macOS，提供项目初始化、配置校验与代码生成、固件构建与烧录、串口调试、变量读写、Bench 采集分析以及框架同步。
- **EGA-Studio（`ega-studio`）**：Windows 图形界面，提供串口连接管理、实时日志与曲线监控、变量读写、可视化配置与状态机编辑，以及一键工程诊断。

## 搭配使用的仓库

在开始使用前，建议先了解 EGA-Forge 生态中的仓库关系：

1. **上位机工具仓库（本仓库：`ega-forge-studio`）**  
   提供全局安装的 `ega` 命令行工具与 `ega-studio` 桌面端。日常只需安装一次，即可管理本机上的所有机器人工程。
2. **固件框架模板仓库（[`EGA-Forge`](https://github.com/Fudan-RobotEGA/EGA-Forge)）**  
   战队统一维护的嵌入式固件框架与模板仓库。执行 `ega init` 创建新工程，或执行 `ega sync` 更新底层框架时，工具会自动从该仓库拉取稳定版本，通常无需手动克隆。
3. **机器人业务工程仓库（你的实际开发仓库）**  
   基于 `EGA-Forge` 创建的具体车辆工程，根目录包含项目清单 `egaproject.toml`。日常的配置编辑、代码生成、固件编译烧录与在线调试都在业务工程目录中完成。
4. **AI Agent Skills 仓库（`Fudan-RobotEGA/ega-forge-skills`）**
   提供 EGA 工具使用、工程诊断、旧版迁移和 Bench 实验分析等工作流程。按需安装到工程中，由支持项目级 Skills 的 AI Agent 加载。

## 安装与更新

### Windows（PowerShell）

在 PowerShell 中执行以下命令安装 `ega` 与 `ega-studio`：

```powershell
irm https://github.com/Fudan-RobotEGA/ega-forge-studio/releases/latest/download/install.ps1 | iex
```

默认安装路径：

- CLI：`%USERPROFILE%\.ega\cli\ega.exe`（会自动加入用户 `Path`，重启终端后可全局使用 `ega`）
- 桌面端：`%USERPROFILE%\.ega\studio\ega-studio.exe`（运行桌面端需要系统已安装 Microsoft Edge WebView2 Runtime）

常用安装环境变量（按需在运行安装命令前设置）：

- `$env:EGA_VERSION = "<版本号>"`：安装指定版本（默认安装最新正式版）
- `$env:EGA_CLI_ONLY = "1"`：仅安装命令行工具，跳过桌面端
- `$env:EGA_HOME = "<目录>"`：自定义安装根目录
- `$env:EGA_NO_MODIFY_PATH = "1"`：不自动修改 `Path`

### Linux（x64）/ macOS（Apple Silicon）

```bash
# Linux (bash)
curl -fsSL https://github.com/Fudan-RobotEGA/ega-forge-studio/releases/latest/download/install.sh | bash

# macOS (zsh)
curl -fsSL https://github.com/Fudan-RobotEGA/ega-forge-studio/releases/latest/download/install.sh | zsh
```

默认安装到 `~/.ega/cli/ega`，并自动将路径写入 `~/.bashrc` 或 `~/.zshrc`。

常用安装环境变量：`EGA_VERSION=<版本号>`、`EGA_HOME=<目录>`、`EGA_NO_MODIFY_PATH=1`。

### 验证安装

重新打开终端后运行：

```bash
ega version               # 查看当前版本与平台
ega doctor --env-only     # 检查本机开发工具链是否就绪
```

### 自我更新

安装后可在任意目录通过 `ega update` 完成升级或切换版本：

```bash
ega update                # 更新到最新正式版（Windows 上会一并更新已安装的桌面端）
ega update --check        # 仅检查是否有新版本
ega update <版本号>        # 切换到指定版本
ega update --cli-only     # 仅更新命令行工具
ega update --studio       # 在 Windows 上安装或更新桌面端
```

## 快速上手教程

### 1. 创建或接入机器人工程

**从空目录新建项目**（推荐）：

```bash
ega init my-robot             # 在新目录 my-robot 中创建项目
ega init                      # 初始化当前空目录
ega init my-robot --yes       # 使用默认项目信息快速完成初始化
```

`ega init` 会自动从 `EGA-Forge` 获取最新稳定模板、写入业务项目清单 `egaproject.toml`、为默认目标生成代码并初始化本地 Git 仓库。如需跳过相应步骤，可附加 `--no-generate` 或 `--no-git`。

如果处于离线环境，或需要使用本地/自定义模板仓库，可通过 `--upstream` 指定仓库地址或本地路径：

```bash
ega init my-robot --upstream ../EGA-Forge --version <版本号>
```

**将现有 EGA-Forge 模板转为业务项目**：在已有模板目录中直接运行 `ega init`，工具会保留源码与 Git 历史，并将清单转换为业务项目。

**可选：发布到 GitHub 私有仓库**：

```bash
ega init my-robot --publish              # 本地初始化完成后发布到 GitHub 私有仓库
ega init --publish                       # 将已有本地业务项目发布到 GitHub 私有仓库
ega init --publish --owner <组织或账号名>  # 指定目标组织或个人账号
```

发布流程需要在交互式终端中进行，会依次让你确认登录账号、仓库归属与待提交范围，经过两次确认后才会创建私有仓库并推送；取消或失败时均会完整保留本地项目。

**旧版工程迁移**：如果手头是尚未包含 `egaproject.toml` 的历史 EGA-Forge 工程，可先预览再迁移：

```bash
ega migrate --dry-run     # 预览迁移方案
ega migrate               # 生成 egaproject.toml 并执行验证
```

### 2. 检查开发环境与工程状态

进入业务工程目录（或其任意子目录）运行：

```bash
ega doctor                # 检查工具链、项目清单、配置与生成代码一致性
ega doctor --verbose      # 展开详细检查信息
```

如果命令在工程目录外执行，可通过 `--root <工程路径>` 指定目标工程；如需检查特定构建目标，可使用 `--target <目标名>`。

### 3. 日常开发常用命令

在业务工程目录中，常见工作流对应以下命令（任意子命令均可加 `--help` 查看完整参数）：

**配置校验与代码生成**

```bash
ega config check                  # 校验默认目标的 YAML 配置
ega config generate               # 根据配置生成头文件与缺失脚手架
ega config generate --check       # 仅检查生成代码与配置是否一致
```

**固件构建与烧录**

```bash
ega firmware build                # 构建默认固件目标
ega firmware flash                # 烧录默认固件目标
ega firmware build bench          # 构建指定目标（例如 bench）
```

**串口调试与变量读写**

```bash
ega device ports                  # 列出本机可用串口
ega debug monitor                 # 监视串口 Debug 协议帧（Ctrl+C 退出）
ega var list                      # 查看当前目标声明的变量表
ega var read <id>                 # 读取指定变量
ega var write <id> <type> <value> # 写入指定变量
```

**Bench 采集与分析**

```bash
ega bench hello                   # 与固件握手并查看采样能力
ega bench capture                 # 执行一次数据采集
ega bench inspect <目录或运行名>   # 查看采集统计与开头样本
ega bench analyze <目录或运行名>   # 计算指标并生成分析报告
```

**同步底层框架更新**

当 `EGA-Forge` 发布新版本时，可按 `egaproject.toml` 中配置的同步规则一键更新框架文件，不影响你的业务代码：

```bash
ega sync                          # 同步最新稳定版框架文件
ega sync <版本号>                  # 同步指定版本
ega sync --force                  # 覆盖同步路径下的本地未提交修改
```

### 4. 管理工程的 AI Agent Skills（可选）

`ega skill` 等同于 `ega skill list`。在 Forge 工程内默认离线查看安装状态，加 `--all`、`--upstream` 或 `--release` 会同时查询仓库。在工程外默认浏览仓库，也可用 `info` 查看说明、`install --dry-run` 验证内容及最低 CLI 版本，或用 `update --check` 查看仓库中的版本。

比较已安装版本、恢复、卸载（包括预览）或实际写入文件时，请进入 Forge 工程，或用 `--root`、`EGA_ROOT` 指定工程。

```bash
ega skill                                 # 工程外浏览可用 Skills，工程内查看安装状态
ega skill list --all                      # 同时列出仓库中可用的 Skills
ega skill info ega-guide                  # 查看说明和兼容要求
ega skill install ega-guide ega-diagnose  # 批量安装，保留已安装项
ega skill install --recommended           # 安装推荐且兼容的 Skills
ega skill install --all                   # 安装全部兼容的 Skills
ega skill update --check                  # 预览全部更新，等同于 update --dry-run
ega skill update ega-guide                # 更新指定 Skill，省略名称则更新全部
ega skill restore                         # 按锁文件补回缺失的安装目录，支持指定名称
ega skill restore ega-guide --force       # 用锁定版本覆盖本地修改
ega skill remove ega-guide                # 卸载指定 Skill
```

- 默认通过 Git 查询私有仓库 `Fudan-RobotEGA/ega-forge-skills` 的最新稳定标签，需要读取权限。离线时可用带稳定标签的本地 Git 仓库，例如 `ega skill install ega-bench --upstream ../ega-forge-skills --release v0.1.0`。官方克隆和子模块通过 `origin` 识别；其他本地来源按实际路径区分，更新时请再次指定原 `--upstream`。
- `--release` 选择仓库发布版本，单个 Skill 的版本取自 `catalog.toml`。默认只升级，回退请明确指定 `ega skill update ega-guide --release v0.1.0 --allow-downgrade`。全量更新跳过冲突并汇总原因；点名更新遇到冲突时整批取消，返回非零退出码。
- 建议把 `.agents/skills/` 和 `.agents/ega-skills.lock` 一起提交到业务仓库。`restore` 按每项锁定的标签、提交号、版本与摘要核验内容，保留原锁文件。`update` 则按所选仓库版本补回缺失目录。两者都保留 `egaproject.toml` 和 `AGENTS.md`。
- 安装、更新、恢复和卸载均支持 `--dry-run` 预览和 `--yes` 确认。自建的同名目录会保留。确认备份后，更新、恢复或卸载可加 `--force` 覆盖本地修改。安装只复制文件，请在使用前审阅 Skill 指令及附带脚本。
- 脚本可用 `--format json` 或 `--format jsonl`。`preview` 标明预览；每项的 `applied` 表示是否实际写入，`status` 表示安装状态，`result` 区分 `planned`、`unchanged`、`skipped`、`installed`、`updated`、`restored` 和 `removed`，`message` 为中文说明。
- 旧版工程（0.3.x / 0.4.x）可直接运行 `ega skill install ega-migrate`。正式迁移前先检查并提交 `.agents/` 等工作区改动，再执行 `ega migrate --dry-run`。

### 5. 使用 Windows 桌面端（EGA-Studio）

在 Windows 上，进入工程目录直接运行：

```powershell
ega studio                        # 打开当前工程
ega studio --root .\my-robot      # 打开指定路径的工程
ega studio --demo                 # 使用演示数据体验界面
```

如果尚未安装桌面端，先执行 `ega update --studio` 即可。

进入界面后，你可以：

- 在连接、日志、曲线与变量页面完成串口连接、实时波形观察与在线调参。
- 在配置与状态机页面可视化编辑设备、参数和状态机，保存时自动生成目标代码。
- 点击左下角「诊断」或按 `Ctrl+7` 打开诊断页，一键排查开发环境、工程配置与工具更新状态。

## 从源码编译

如果你想自行修改代码或从源码构建二进制文件，可按以下步骤操作。

### 1. 准备环境

源码编译和单元测试无需初始化 `references/` 下的子模块。如需查阅官方 Skills 或离线验证安装，拥有私有仓库读取权限的开发者可在本仓库根目录执行：

```bash
git submodule update --init -- references/ega-forge-skills
ega skill list --all --upstream ./references/ega-forge-skills
```

- **仅编译命令行工具（`ega`）**：安装与项目 `go.mod` 兼容的 [Go](https://go.dev/dl/) 工具链。
- **同时编译前端与 Windows 桌面端（`ega-studio`）**：
  - 安装 [Node.js](https://nodejs.org/)（包含 `npm`）。
  - 在 Windows 环境下安装与 `go.mod` 匹配的 Wails CLI：

    ```powershell
    $wailsVer = (go list -m -f '{{.Version}}' github.com/wailsapp/wails/v2).Trim()
    go install "github.com/wailsapp/wails/v2/cmd/wails@$wailsVer"
    ```

### 2. 获取源码

```bash
git clone https://github.com/Fudan-RobotEGA/ega-forge-studio.git
cd ega-forge-studio
```

### 3. 方式一：仅编译 CLI（最快捷）

在仓库根目录直接编译当前平台的 `ega`：

```bash
# Linux / macOS
go build -trimpath -o build/bin/ega ./cmd/ega

# Windows (PowerShell)
go build -trimpath -o build/bin/ega.exe ./cmd/ega
```

如需交叉编译其他平台（无需 CGO）：

```bash
# Windows (amd64)
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o build/bin/ega-windows-amd64.exe ./cmd/ega

# Linux (amd64)
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o build/bin/ega-linux-amd64 ./cmd/ega

# macOS (Apple Silicon)
GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -o build/bin/ega-darwin-arm64 ./cmd/ega
```

编译完成后，可将 `build/bin/` 下对应的可执行文件复制到你常用的 `PATH` 目录中直接使用。

### 4. 方式二：一键完整构建（CLI + 前端 + Windows 桌面端）

仓库内置了完整构建与自检脚本，会自动隔离临时目录与缓存，不污染源码树：

```powershell
# Windows（PowerShell）：构建三平台 CLI、前端与 Windows 桌面端
pwsh -NoProfile -File scripts/preflight.ps1
```

```bash
# Linux / macOS：构建三平台 CLI 与前端（桌面端仅在 Windows 上打包）
bash scripts/preflight.sh
```

脚本支持按需跳过部分步骤：

- Windows：`-SkipFrontend`（跳过前端构建）、`-SkipGui`（跳过桌面端打包）
- Linux / macOS：`--skip-frontend`、`--skip-gui`

全部产物会输出到 `build/bin/` 目录：

- `ega-windows-amd64.exe` / `ega-linux-amd64` / `ega-darwin-arm64`
- `ega-studio-windows-amd64.exe`（在 Windows 上构建桌面端时生成）

如果只需单独构建或开发前端界面，可在仓库根目录执行：

```bash
npm --prefix studio/frontend install
npm --prefix studio/frontend run build
```

## 开源许可

本项目基于 [Apache License 2.0](LICENSE) 开源。
