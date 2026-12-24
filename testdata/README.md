# 测试数据

- `config/broken.yaml`：包含多类配置错误的样例输入；`config/broken.errors.txt` 是对应的期望校验错误列表，由 `internal/config/config_test.go` 的 `TestBrokenFixtureErrors` 校验。
- `golden/robot/app/generated/`：`robot` 目标的代码生成快照基线，用于对比生成器输出变化。

常规单元测试在 `t.TempDir()` 中自包含构造目录，不依赖此目录或 `references/`。
