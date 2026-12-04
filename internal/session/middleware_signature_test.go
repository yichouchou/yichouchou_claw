package session

import (
	"testing"

	"github.com/cloudwego/eino/schema"
)

func strPtr(s string) *string { return &s }

func mkImageMsg(url string) *schema.Message {
	return &schema.Message{
		Role:    schema.Assistant,
		Content: "",
		AssistantGenMultiContent: []schema.MessageOutputPart{
			{
				Type: schema.ChatMessagePartTypeImageURL,
				Image: &schema.MessageOutputImage{
					MessagePartCommon: schema.MessagePartCommon{
						URL:      strPtr(url),
						MIMEType: "image/png",
					},
				},
			},
		},
	}
}

// TestAssistantSignature_DistinguishesMultimodal 验证内容不同的纯多模态回复指纹不同。
//
// 回归（issue #19）：旧实现在 Content 为空且无 tool_calls 时退化为
// "multi:" + len(AssistantGenMultiContent)，只用分片数量。两条内容完全不同、
// 但分片数相同的回复指纹一致，isDuplicate 会把第二条误判为重复，
// AfterAgent 直接跳过 Append —— 那条回复从会话历史里永久丢失。
func TestAssistantSignature_DistinguishesMultimodal(t *testing.T) {
	a := mkImageMsg("https://example.com/a.png")
	b := mkImageMsg("https://example.com/b.png")

	sa, sb := assistantSignature(a), assistantSignature(b)
	if sa == sb {
		t.Errorf("内容不同的多模态回复指纹必须不同，否则会被 isDuplicate 误删: %q", sa)
	}

	// 确定性：同一条消息重复计算必须得到同一个值，否则去重失效
	// （RouterAgent → 子 agent 的 transfer 链会重复追加整段历史）。
	if again := assistantSignature(a); again != sa {
		t.Errorf("指纹必须确定: 第一次 %q, 第二次 %q", sa, again)
	}
}

// TestAssistantSignature_DistinguishesBase64 验证内联 base64 也能区分。
func TestAssistantSignature_DistinguishesBase64(t *testing.T) {
	mk := func(data string) *schema.Message {
		return &schema.Message{
			Role:    schema.Assistant,
			Content: "",
			AssistantGenMultiContent: []schema.MessageOutputPart{
				{
					Type: schema.ChatMessagePartTypeImageURL,
					Image: &schema.MessageOutputImage{
						MessagePartCommon: schema.MessagePartCommon{
							Base64Data: strPtr(data),
							MIMEType:   "image/png",
						},
					},
				},
			},
		}
	}

	if assistantSignature(mk("AAAA")) == assistantSignature(mk("BBBB")) {
		t.Error("不同 base64 内容的指纹必须不同")
	}
	// 长度不同、前 32 字节相同也要能区分
	long1 := "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	long2 := "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	if assistantSignature(mk(long1)) == assistantSignature(mk(long2)) {
		t.Error("长度不同的 base64 指纹必须不同（长度已计入摘要）")
	}
}

// TestAssistantSignature_TextAndToolCallsUnchanged 确认文本 + tool_calls 路径没变。
func TestAssistantSignature_TextAndToolCallsUnchanged(t *testing.T) {
	m := &schema.Message{
		Role:    schema.Assistant,
		Content: "hello world",
		ToolCalls: []schema.ToolCall{
			{ID: "call_1"},
		},
	}
	if got := assistantSignature(m); got != "hello world|call_1" {
		t.Errorf("文本+tool_calls 指纹不应改变: %q", got)
	}
}

// TestAssistantSignature_EmptyPartsDistinctFromOne 确认分片数量仍参与指纹。
func TestAssistantSignature_EmptyPartsDistinctFromOne(t *testing.T) {
	empty := &schema.Message{
		Role:                     schema.Assistant,
		AssistantGenMultiContent: []schema.MessageOutputPart{},
	}
	if assistantSignature(empty) == assistantSignature(mkImageMsg("https://example.com/a.png")) {
		t.Error("空分片与单分片的指纹必须不同")
	}
}
