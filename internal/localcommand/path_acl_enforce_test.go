package localcommand

import (
	"context"
	"strings"
	"testing"
)

// TestIsDangerousWithAgent_EnforcesPathACLReadDenied 回归（issue #8）。
//
// read_denied / exec_denied 此前只存在于 IsDangerousWithAgentV2，而生产路径
// （Execute / ast_safety）全部走 IsDangerousWithAgent，所以 application.yml 里
// 配的 /etc/sudoers、~/.aws/credentials、~/.kube/config 在生产中从未生效。
//
// 选用的路径都不在 SensitivePaths 里（后者只有 /etc/ssh、/etc/shadow、.ssh、
// .bash_history 等），所以这里被拒只可能来自 PathACL。
func TestIsDangerousWithAgent_EnforcesPathACLReadDenied(t *testing.T) {
	originalACL := loadPathACL()
	t.Cleanup(func() { SetGlobalPathACL(originalACL) })

	SetGlobalPathACL(&PathACL{
		ReadDenied: []string{"/etc/sudoers", "/etc/gshadow", "/root/.aws/credentials"},
	})

	ctx := context.Background()
	for _, cmd := range []string{
		"cat /etc/sudoers",
		"head -5 /root/.aws/credentials",
		"grep -r . /etc/gshadow",
	} {
		dangerous, reason := IsDangerousWithAgent(ctx, "LocalCommandAgent", cmd)
		if !dangerous {
			t.Errorf("read_denied 必须在生产路径生效: %q 未被拒绝", cmd)
			continue
		}
		if !strings.Contains(reason, "PathACL") {
			t.Errorf("拒绝原因应指明 PathACL（说明走的是新加的检查）: %q → %s", cmd, reason)
		}
	}
}

// TestIsDangerousWithAgent_EnforcesPathACLExecDenied 回归（issue #8）。
func TestIsDangerousWithAgent_EnforcesPathACLExecDenied(t *testing.T) {
	originalACL := loadPathACL()
	t.Cleanup(func() { SetGlobalPathACL(originalACL) })

	// 用一个既不在硬禁止里、也不在白名单里的命令名，
	// 这样只有 exec_denied 检查能让它以 denybin 理由被拒。
	SetGlobalPathACL(&PathACL{ExecDenied: []string{"mytool"}})

	dangerous, reason := IsDangerousWithAgent(context.Background(), "LocalCommandAgent", "mytool --version")
	if !dangerous {
		t.Fatal("exec_denied 命令必须被拒绝")
	}
	if !strings.Contains(reason, "denybin") {
		t.Errorf("拒绝原因应指明 denybin: %s", reason)
	}
}

// TestIsDangerousWithAgent_PathACLNilUnchanged 确认未配置 ACL 时行为不变。
func TestIsDangerousWithAgent_PathACLNilUnchanged(t *testing.T) {
	originalACL := loadPathACL()
	t.Cleanup(func() { SetGlobalPathACL(originalACL) })

	SetGlobalPathACL(nil)

	dangerous, reason := IsDangerousWithAgent(context.Background(), "LocalCommandAgent", "cat /etc/sudoers")
	if dangerous && strings.Contains(reason, "PathACL") {
		t.Errorf("ACL 为 nil 时不应出现 PathACL 拒绝: %s", reason)
	}
}

// TestIsDangerousWithAgent_UnrelatedCommandNotHitByPathACL 确认不会误伤无关命令。
func TestIsDangerousWithAgent_UnrelatedCommandNotHitByPathACL(t *testing.T) {
	originalACL := loadPathACL()
	t.Cleanup(func() { SetGlobalPathACL(originalACL) })

	SetGlobalPathACL(&PathACL{ReadDenied: []string{"/etc/sudoers"}})

	dangerous, reason := IsDangerousWithAgent(context.Background(), "LocalCommandAgent", "ls /tmp")
	// 可能因为不在白名单被拒，但原因绝不能是 PathACL。
	if dangerous && strings.Contains(reason, "PathACL") {
		t.Errorf("无关命令不应命中 PathACL: %s", reason)
	}
}
