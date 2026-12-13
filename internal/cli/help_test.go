package cli

import (
	"bytes"
	"strings"
	"testing"
	"unicode"

	"github.com/spf13/cobra"

	"egaforge/studio/internal/cli/utils"
)

func TestChineseHelpDescriptions(t *testing.T) {
	root := newRootCommand(&utils.Options{}, testVersion)
	var check func(*cobra.Command)
	check = func(command *cobra.Command) {
		t.Run(command.CommandPath(), func(t *testing.T) {
			flag := command.Flags().Lookup("help")
			if flag == nil || flag.Usage != "帮助信息" {
				t.Fatalf("--help 说明 = %v，期望帮助信息", flag)
			}
			if !strings.ContainsFunc(command.Short, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
				t.Fatalf("命令摘要缺少中文：%q", command.Short)
			}
			var output bytes.Buffer
			command.SetOut(&output)
			if err := command.Help(); err != nil {
				t.Fatal(err)
			}
			help := output.String()
			for _, english := range []string{
				"help for ", "Help about any command", "Help provides help", "Simply type ",
				"for more information about a command",
				"Generate the autocompletion script", "See each sub-command",
				"disable completion descriptions", "To load completions",
				"This script depends", "If it is not installed", "If shell completion",
				"to enable it.", "You will need to start", "to your powershell profile.",
			} {
				if strings.Contains(help, english) {
					t.Errorf("帮助残留英文说明 %q：\n%s", english, help)
				}
			}
			// 本次仅翻译说明文字，保留原有模板和参数表示。
			for _, text := range []string{"Usage:", "Flags:", "--help", "帮助信息"} {
				if !strings.Contains(help, text) {
					t.Errorf("帮助缺少 %q：\n%s", text, help)
				}
			}
		})
		for _, child := range command.Commands() {
			check(child)
		}
	}
	check(root)
}

func TestCompletionScriptsSupportAllShells(t *testing.T) {
	for _, shell := range []string{"bash", "zsh", "fish", "powershell"} {
		t.Run(shell, func(t *testing.T) {
			root := newRootCommand(&utils.Options{}, testVersion)
			var got bytes.Buffer
			root.SetOut(&got)
			root.SetArgs([]string{"completion", shell, "--no-descriptions"})
			if err := root.Execute(); err != nil {
				t.Fatal(err)
			}
			if got.Len() == 0 {
				t.Fatalf("%s 补全脚本为空", shell)
			}
			command, _, err := root.Find([]string{"completion", shell})
			if err != nil {
				t.Fatal(err)
			}
			if flag := command.Flags().Lookup("no-descriptions"); flag == nil || flag.Usage != "隐藏补全项的说明文字" {
				t.Fatalf("--no-descriptions 说明 = %v", flag)
			}
		})
	}
}
