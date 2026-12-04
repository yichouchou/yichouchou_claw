package localcommand

import (
	"os"
	"path/filepath"
	"testing"
)

// TestMatchDenied_ExpandsHome 验证 "~" 规则能匹配到主目录下的绝对路径。
//
// 回归（issue #16）：旧实现只做 filepath.Clean，"~/.aws/credentials" 仍是相对路径，
// 永远匹配不上 /root/.aws/credentials —— application.yml 里配置的凭据保护规则
// 因此形同虚设（~/.ssh/id_rsa 只是碰巧被同列表里的 /root/.ssh 前缀规则兜住）。
func TestMatchDenied_ExpandsHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		t.Skip("无法取得 home 目录，跳过")
	}

	cases := []struct {
		pattern string
		target  string
		want    bool
	}{
		{"~/.aws/credentials", filepath.Join(home, ".aws", "credentials"), true},
		{"~/.kube/config", filepath.Join(home, ".kube", "config"), true},
		{"~/.ssh/id_rsa", filepath.Join(home, ".ssh", "id_rsa"), true},
		{"~/.aws/credentials", filepath.Join(home, "other", "file"), false},
	}
	for _, c := range cases {
		got := matchDenied(c.target, []string{c.pattern}) != ""
		if got != c.want {
			t.Errorf("matchDenied(%q, [%q]) 命中=%v, 期望 %v", c.target, c.pattern, got, c.want)
		}
	}
}

// TestMatchDenied_AbsoluteRulesUnchanged 确认展开 "~" 没有破坏原有的绝对路径规则。
func TestMatchDenied_AbsoluteRulesUnchanged(t *testing.T) {
	cases := []struct {
		pattern string
		target  string
		want    bool
	}{
		{"/etc/shadow", "/etc/shadow", true},
		{"/etc", "/etc/shadow", true},
		{"/etc/shadow", "/etc/shadow.bak", true},
		{"/etc/shadow", "/tmp/shadow", false},
	}
	for _, c := range cases {
		got := matchDenied(c.target, []string{c.pattern}) != ""
		if got != c.want {
			t.Errorf("matchDenied(%q, [%q]) 命中=%v, 期望 %v", c.target, c.pattern, got, c.want)
		}
	}
}

// TestSetGlobalPathACL_NormalizesHome 验证在加载处就归一化，
// 这样 deny_ask_allow.go 里对整条命令串做的 strings.Contains 兜底
// 用的也是展开后的绝对路径。
func TestSetGlobalPathACL_NormalizesHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		t.Skip("无法取得 home 目录，跳过")
	}

	old := loadPathACL()
	t.Cleanup(func() { SetGlobalPathACL(old) })

	SetGlobalPathACL(&PathACL{ReadDenied: []string{"~/.aws/credentials"}})

	acl := loadPathACL()
	if acl == nil || len(acl.ReadDenied) != 1 {
		t.Fatalf("ACL 未正确设置: %+v", acl)
	}
	want := filepath.Join(home, ".aws", "credentials")
	if acl.ReadDenied[0] != want {
		t.Errorf("ReadDenied[0] = %q, 期望 %q", acl.ReadDenied[0], want)
	}
}
