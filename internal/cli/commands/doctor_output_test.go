package commands

import (
	"bytes"
	"strings"
	"testing"

	"egaforge/studio/internal/config"
	"egaforge/studio/internal/doctor"
)

func TestDoctorHumanOutput(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	report := doctorJSONReport{
		ToolchainReport: &doctor.ToolchainReport{Tools: []doctor.ToolCheck{
			{Label: "CMake", Required: true, State: doctor.ToolStateOK, Version: "4.0.0", Path: "/tools/cmake"},
			{Label: "Ninja", Required: true, State: doctor.ToolStateMissing},
			{Label: "OpenOCD", State: doctor.ToolStateMissing},
		}},
		CLI: &doctor.Check{Status: doctor.OK, Message: "ega 0.6.0", Path: "/tools/ega"},
		Project: &doctor.Report{
			Name: "Demo", Type: "robot", Version: "0.5.0",
			InspectedTargets: []config.TargetManifest{{Name: "hero"}, {Name: "rig"}},
			Sync:             config.SyncManifest{Managed: []string{"_egadapter/", "CMakeLists.txt"}, Exclude: []string{"_egadapter/local/", "CMakeLists.txt.bak"}},
			MatchedFiles:     map[string][]string{"hero": {"app/generated/valid.hpp"}},
			Checks: []doctor.Check{
				{Group: "code", ID: "generated.different", Status: doctor.Warn, Target: "hero", Path: "changed.hpp", Message: "内容不同", Hint: "ega config generate hero"},
				{Group: "code", ID: "generated.stale", Status: doctor.Warn, Target: "hero", Path: "old.hpp", Message: "将被清理", Hint: "ega config generate hero"},
				{Group: "code", ID: "override.applied", Status: doctor.OK, Target: "hero", Path: "core.c", Message: "rate = 115200，与 YAML 配置一致"},
				{Group: "code", ID: "override.pending", Status: doctor.Warn, Target: "hero", Path: "core.c", Message: "clock 待确认"},
				{Group: "code", ID: "override.applied", Status: doctor.OK, Target: "rig", Path: "rig.c", Message: "speed = 10，与 YAML 配置一致"},
				{Group: "code", ID: "fsm.skipped", Status: doctor.Skip, Target: "rig", Message: "应用脚手架尚未补齐，跳过状态机接线检查"},
				{Group: "sync", ID: "sync.valid", Status: doctor.OK},
			},
		},
	}
	report.summarize()
	for _, verbose := range []bool{false, true} {
		var buf bytes.Buffer
		printDoctorHumanReport(&buf, report, false, verbose)
		out := buf.String()
		for _, text := range []string{
			"Forge 版本：0.5.0", "配置与代码检查目标：hero、rig",
			"[OK]     CMake", "[ERROR]  Ninja", "[WARN]   OpenOCD", "[SKIP]   状态机",
			"hero：2 处差异", "changed.hpp：内容不同", "old.hpp：将被清理",
			"hero：1 项与 YAML 配置一致，1 项待确认", "clock 待确认", "rig：1 项与 YAML 配置一致",
			"战队统一管理", "1 个文件夹、1 个文件", "同步时排除", "1 个文件夹、1 个文件",
			"1 个错误，4 个警告，1 项跳过",
		} {
			if !strings.Contains(out, text) {
				t.Errorf("输出缺少 %q：\n%s", text, out)
			}
		}
		if strings.Count(out, "ega config generate hero") != 1 {
			t.Fatalf("生成建议应合并：\n%s", out)
		}
		for _, text := range []string{"/tools/cmake", "/tools/ega", "rate = 115200", "speed = 10", "app/generated/valid.hpp", "_egadapter/", "_egadapter/local/"} {
			if strings.Contains(out, text) != verbose {
				t.Errorf("verbose=%v，明细 %q 显示状态错误：\n%s", verbose, text, out)
			}
		}
	}
}
