package messagehandler

import "testing"

// TestParseAuthorization_BareVerbsDoNotGrantWhitelist 回归（issue #6）。
//
// 旧正则把动词和作用域解耦、作用域词可选：
//
//	(?:可以|允许)?放行(?:白名单外|白名单外的)?
//	(?:允许|授权)?执行(?:白名单外)?
//
// 于是"请执行这个任务""放行"这类普通中文句子就能命中；命中后 WhitelistCmd
// 留空，tool.go 里 `auth.WhitelistCmd == ""` 分支即视为"放行一切白名单外命令"，
// 并写进共享 session 持续 10 分钟 —— 等于一句普通中文拿到全局沙箱绕过。
func TestParseAuthorization_BareVerbsDoNotGrantWhitelist(t *testing.T) {
	bare := []string{
		"请执行这个任务",
		"放行",
		"可以执行吗",
		"执行下一步",
		"帮我执行一下",
		"请执行所有测试",
		"放行所有请求",
		"这个任务怎么执行",
	}
	for _, s := range bare {
		auth := parseAuthorization(s)
		if auth.WhitelistAuth {
			t.Errorf("裸动词不应授予 WhitelistAuth（否则就是 10 分钟全局白名单绕过）: %q → %+v",
				s, auth)
		}
	}
}

// TestParseAuthorization_ExplicitScopeStillWorks 确认显式带作用域的授权仍然生效。
func TestParseAuthorization_ExplicitScopeStillWorks(t *testing.T) {
	cases := []string{
		"放行白名单外的命令",
		"可以执行白名单外的命令",
		"允许放行白名单外",
		"授权白名单",
		"授权白名单外的命令",
	}
	for _, s := range cases {
		auth := parseAuthorization(s)
		if !auth.WhitelistAuth {
			t.Errorf("显式带作用域的授权仍应生效: %q → %+v", s, auth)
		}
	}
}

// TestParseAuthorization_SingleCommandStillCaptured 确认单命令授权仍能提取命令名。
func TestParseAuthorization_SingleCommandStillCaptured(t *testing.T) {
	auth := parseAuthorization("授权执行 curl")
	if !auth.WhitelistAuth {
		t.Fatalf("单命令授权应生效: %+v", auth)
	}
	if auth.WhitelistCmd != "curl" {
		t.Errorf("WhitelistCmd = %q, 期望 curl", auth.WhitelistCmd)
	}
}

// TestParseAuthorization_InstallAndBashUnaffected 确认其他授权类型没被改坏。
func TestParseAuthorization_InstallAndBashUnaffected(t *testing.T) {
	if auth := parseAuthorization("授权安装"); !auth.Install {
		t.Errorf("Install 授权不应受影响: %+v", auth)
	}
	if auth := parseAuthorization("授权使用 bash"); !auth.Bash {
		t.Errorf("Bash 授权不应受影响: %+v", auth)
	}
}
