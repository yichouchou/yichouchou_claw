package localcommand

import (
	"strings"
	"testing"
)

// TestSplitByOperators_QuoteAware 回归（issue #20）。
//
// 旧实现逐字节扫描、对 | ; && || 无条件切分，与同文件的 hasShellLogic /
// splitByShellLogic（两者都会跳过引号区）对同一个字符串的判定不一致：
// `grep -E "a|b" file` 被误拆成 `grep -E "a` 和 `b" file` 两个 stage，
// 于是引号内的内容被当成独立命令名去查白名单 / 安全检查。
func TestSplitByOperators_QuoteAware(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want int
	}{
		{"双引号内的管道不切分", `grep -E "a|b" file`, 1},
		{"双引号内的分号不切分", `echo "x;y"`, 1},
		{"单引号内的 && 不切分", `echo 'a && b'`, 1},
		{"单引号内的 || 不切分", `echo 'a || b'`, 1},
		{"引号外的 && 仍切分", `echo a && echo b`, 2},
		{"引号外的管道仍切分", `cat f | grep x`, 2},
		{"引号外的分号仍切分", `echo a; echo b`, 2},
		{"引号外的 || 仍切分", `echo a || echo b`, 2},
		{"引号内管道 + 引号外管道", `echo "a|b" | cat`, 2},
		{"两个独立引号段之间切分", `echo "a" | grep "b|c"`, 2},
	}
	for _, c := range cases {
		got := splitByOperators(c.in)
		if len(got) != c.want {
			t.Errorf("%s: splitByOperators(%q) = %d 段 %q, 期望 %d 段",
				c.name, c.in, len(got), got, c.want)
		}
	}
}

// TestSplitByOperators_UnbalancedQuoteStillSplits 回归（issue #20 的安全边界）。
//
// 未闭合引号必须继续按操作符切分。若照搬 splitByShellLogic 的做法（未闭合引号
// 一路吃到字符串结尾），`echo don't; rm -rf /tmp/x` 会变成单个 stage，
// `rm -rf` 就不会再被单独检查 —— 这是比原 bug 更严重的安全回退。
// 所以这里刻意比 splitByShellLogic 更严格：宁可多拆，不可漏检。
func TestSplitByOperators_UnbalancedQuoteStillSplits(t *testing.T) {
	got := splitByOperators(`echo don't; rm -rf /tmp/x`)
	if len(got) != 2 {
		t.Fatalf("未闭合引号必须继续按操作符切分，否则 rm -rf 会被吞进第一个 stage 漏检: %d 段 %q",
			len(got), got)
	}
	if !strings.Contains(got[1], "rm -rf") {
		t.Errorf("第二段应含 rm -rf: %q", got[1])
	}
}

// TestSplitByOperators_UnbalancedDoubleQuoteStillSplits 同上，双引号形态。
func TestSplitByOperators_UnbalancedDoubleQuoteStillSplits(t *testing.T) {
	got := splitByOperators(`echo "unterminated | rm -rf /tmp/x`)
	if len(got) != 2 {
		t.Fatalf("未闭合双引号必须继续切分: %d 段 %q", len(got), got)
	}
}

// TestSplitByOperators_EmptyAndSimple 确认基础行为没变。
func TestSplitByOperators_EmptyAndSimple(t *testing.T) {
	if got := splitByOperators(""); len(got) != 0 {
		t.Errorf("空串应返回 0 段: %q", got)
	}
	if got := splitByOperators("ls -la"); len(got) != 1 || got[0] != "ls -la" {
		t.Errorf("无操作符应返回原串: %q", got)
	}
}
