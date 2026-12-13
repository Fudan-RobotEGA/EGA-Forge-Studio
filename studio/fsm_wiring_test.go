package main

import (
	"path/filepath"
	"strings"
	"testing"

	"egaforge/studio/internal/config"
)

// 应用侧接线只有三行，工具只动它们；别的内容一个字节都不碰。
//
// 接线是固定的：缺哪行补哪行，已经在位的行不再动。移除状态机引用也不用
// 拆线——聚合头永远生成，那三行留着照样成立。

// wiringRobot 是没接线的 app/robot.hpp。
const wiringRobot = `#pragma once

#include <cstdint>

#include "generated/device_instances_generated.hpp"

namespace ega::app
{
    class Robot
    {
    public:
        EGA_ROBOT_DEVICE_MEMBERS
    };
}
`

// wiringUpdate 是没接线的 app/pipeline/update.cpp。
const wiringUpdate = `#include "pipeline.hpp"

namespace ega::app::pipeline
{
    void update(Robot& robot, Context& context)
    {
        // 业务逻辑写在这里。
    }
}
`

func TestPatchRobotWiring(t *testing.T) {
	patched, err := patchRobotWiring(wiringRobot, config.FsmRobotsInclude)
	if err != nil {
		t.Fatalf("接线失败: %v", err)
	}
	if !strings.Contains(patched, config.FsmRobotsInclude) || !strings.Contains(patched, config.FsmMembersMacro) {
		t.Errorf("缺少聚合头引用或成员宏:\n%s", patched)
	}
	if strings.Index(patched, config.FsmRobotsInclude) > strings.Index(patched, "namespace ega::app") {
		t.Errorf("聚合头的引用插错位置了:\n%s", patched)
	}
	if strings.Index(patched, config.FsmMembersMacro) < strings.Index(patched, "EGA_ROBOT_DEVICE_MEMBERS") {
		t.Errorf("成员宏插错位置了:\n%s", patched)
	}
	if !strings.Contains(patched, "class Robot") {
		t.Errorf("不该动别的内容:\n%s", patched)
	}
	if twice, err := patchRobotWiring(patched, config.FsmRobotsInclude); err != nil || twice != patched {
		t.Errorf("二次接线应幂等: err=%v\n%s", err, twice)
	}
	broken := strings.Replace(wiringRobot, "EGA_ROBOT_DEVICE_MEMBERS", "// 这里没有设备成员宏", 1)
	if _, err := patchRobotWiring(broken, config.FsmRobotsInclude); err == nil {
		t.Error("锚点缺失时应当报错")
	}
}

func TestPatchUpdateWiring(t *testing.T) {
	patched, err := patchUpdateWiring(wiringUpdate)
	if err != nil {
		t.Fatalf("接线失败: %v", err)
	}
	if !strings.Contains(patched, config.FsmStepCall) ||
		strings.Index(patched, config.FsmStepCall) > strings.Index(patched, "// 业务逻辑") {
		t.Errorf("推进调用缺失或位置不对:\n%s", patched)
	}
	if twice, err := patchUpdateWiring(patched); err != nil || twice != patched {
		t.Errorf("二次接线应幂等: err=%v\n%s", err, twice)
	}
	for _, body := range []string{
		strings.Replace(wiringUpdate, "void update(", "void advance(", 1),
		"// void update()\nvoid other()\n{\n}\n",
		"void update();\nvoid other()\n{\n}\n",
		"void update() {}\n",
	} {
		if _, err := patchUpdateWiring(body); err == nil {
			t.Errorf("找不到可靠锚点时应报错：%s", body)
		}
	}
}

func TestCustomWiringRequiresVerifiedInclude(t *testing.T) {
	root := t.TempDir()
	for _, file := range config.ScaffoldPaths() {
		editorWrite(t, root, file, "")
	}
	cfg := &config.Config{Root: root, GeneratedDir: filepath.Join(root, "app", "custom")}
	robot := strings.ReplaceAll(wiringRobot, "generated/", "custom/")
	editorWrite(t, root, config.FsmRobotHeader, robot)
	editorWrite(t, root, config.FsmUpdateSource, wiringUpdate)
	if _, err := planFsmWiring(cfg); err == nil || !strings.Contains(err.Error(), config.FsmRobotHeader) {
		t.Fatalf("自定义目录缺少明确的引用，应提示具体文件：%v", err)
	}
	if editorRead(t, filepath.Join(root, config.FsmRobotHeader)) != robot || editorRead(t, filepath.Join(root, config.FsmUpdateSource)) != wiringUpdate {
		t.Fatal("无法确认引用时不应改动源文件")
	}
	const include = `#include "custom/fsm_robots_generated.hpp"`
	editorWrite(t, root, config.FsmRobotHeader, include+"\n"+robot)
	for range 2 {
		patches, err := planFsmWiring(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if err := applyFsmWiring(root, patches); err != nil {
			t.Fatal(err)
		}
	}
	patched := readFsmTestFile(t, root, config.FsmRobotHeader)
	if strings.Count(patched, include) != 1 || strings.Contains(patched, config.FsmRobotsInclude) || strings.Count(patched, config.FsmMembersMacro) != 1 {
		t.Fatalf("不应改动已核对的 include 或重复接线：%s", patched)
	}
}
