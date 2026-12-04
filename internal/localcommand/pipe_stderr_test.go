package localcommand

import (
	"context"
	"strings"
	"testing"
)

// TestExecuteWithPipes_PreservesUpstreamStderr 验证非末段 stage 的 stderr 不再被丢弃。
//
// 回归（issue #21）：旧实现把非末段的 cmd.Stderr 指向一个匿名 &bytes.Buffer{}，
// 既没有变量引用也从未被读取，上游阶段的报错被静默丢弃。典型症状：上游
// grep/curl 报错，但下游 tail 正常退出，排障时完全看不到真正的错误。
func TestExecuteWithPipes_PreservesUpstreamStderr(t *testing.T) {
	stages := []CommandStage{
		{Cmd: "sh", Argv: []string{"sh", "-c", "echo upstream-boom 1>&2; echo data"}},
		{Cmd: "cat", Argv: []string{"cat"}},
	}

	out, err := executeWithPipes(context.Background(), stages)
	if err != nil {
		t.Fatalf("executeWithPipes 返回错误: %v", err)
	}

	if !strings.Contains(out.Stdout, "data") {
		t.Errorf("stdout 应包含下游收到的 data: %q", out.Stdout)
	}
	if !strings.Contains(out.Stderr, "upstream-boom") {
		t.Errorf("上游 stage 的 stderr 必须保留: %q", out.Stderr)
	}
	if !strings.Contains(out.Stderr, "[stage 1]") {
		t.Errorf("上游 stderr 应带 [stage N] 前缀以便区分来源: %q", out.Stderr)
	}
}

// TestExecuteWithPipes_NoUpstreamStderr 确认上游没有 stderr 时不产生噪声。
func TestExecuteWithPipes_NoUpstreamStderr(t *testing.T) {
	stages := []CommandStage{
		{Cmd: "sh", Argv: []string{"sh", "-c", "echo clean"}},
		{Cmd: "cat", Argv: []string{"cat"}},
	}

	out, err := executeWithPipes(context.Background(), stages)
	if err != nil {
		t.Fatalf("executeWithPipes 返回错误: %v", err)
	}
	if strings.Contains(out.Stderr, "[stage 1]") {
		t.Errorf("上游无 stderr 时不应出现 [stage 1] 段: %q", out.Stderr)
	}
	if !strings.Contains(out.Stdout, "clean") {
		t.Errorf("stdout 应包含 clean: %q", out.Stdout)
	}
}

// TestExecuteWithPipes_FinalStageStderrStillCaptured 确认末段 stderr 行为没变。
func TestExecuteWithPipes_FinalStageStderrStillCaptured(t *testing.T) {
	stages := []CommandStage{
		{Cmd: "sh", Argv: []string{"sh", "-c", "echo ok"}},
		{Cmd: "sh", Argv: []string{"sh", "-c", "cat >/dev/null; echo final-boom 1>&2"}},
	}

	out, err := executeWithPipes(context.Background(), stages)
	if err != nil {
		t.Fatalf("executeWithPipes 返回错误: %v", err)
	}
	if !strings.Contains(out.Stderr, "final-boom") {
		t.Errorf("末段 stderr 仍需捕获: %q", out.Stderr)
	}
	if strings.Contains(out.Stderr, "[stage 2]") {
		t.Errorf("末段不应带 [stage N] 前缀（它本来就直接写 finalStderr）: %q", out.Stderr)
	}
}
