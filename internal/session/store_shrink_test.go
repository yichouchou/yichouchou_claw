package session

import (
	"strings"
	"testing"

	"github.com/cloudwego/eino/schema"
)

// TestShrinkMessagesForPersist_DoesNotMutateOriginal 回归（issue #11）。
//
// 旧实现在 shrinkMessagesForPersist 里对 parts[i] 原地调用
// truncateInputPartBase64，后者直接 `*b64 = marker`。而 MessagePartCommon 的
// URL / Base64Data 都是 *string，与在线历史共享同一个 string 对象 ——
// 于是"持久化一次"就把会话里正在用的图片改成了 "<truncated N bytes>"，
// 下一轮发给 LLM 的就是截断标记而不是原图。
func TestShrinkMessagesForPersist_DoesNotMutateOriginal(t *testing.T) {
	big := strings.Repeat("A", 2*1024*1024) // > 1MB 阈值
	// expected 必须是**另一个变量**：旧实现写穿的是 &big 指向的变量本身，
	// 如果直接拿 big 比较，*origB64 == big 恒成立，测试就永远通过。
	expected := big
	orig := &schema.Message{
		Role: schema.User,
		UserInputMultiContent: []schema.MessageInputPart{
			{
				Type: schema.ChatMessagePartTypeImageURL,
				Image: &schema.MessageInputImage{
					MessagePartCommon: schema.MessagePartCommon{
						Base64Data: &big,
						MIMEType:   "image/png",
					},
				},
			},
		},
	}

	shrunk := shrinkMessagesForPersist([]*schema.Message{orig})

	if len(shrunk) != 1 || len(shrunk[0].UserInputMultiContent) != 1 {
		t.Fatalf("瘦身结果形状不对: %+v", shrunk)
	}
	// 1) 持久化副本里必须是截断标记
	got := shrunk[0].UserInputMultiContent[0].Image.Base64Data
	if got == nil || !strings.HasPrefix(*got, "<truncated ") {
		t.Errorf("持久化副本应被截断: %v", got)
	}

	// 2) 原消息（在线历史）必须原样保留 —— 核心断言
	origB64 := orig.UserInputMultiContent[0].Image.Base64Data
	if origB64 == nil {
		t.Fatal("原消息的 Base64Data 被置空了")
	}
	if *origB64 != expected {
		t.Errorf("原消息的 base64 被写穿！长度=%d 期望=%d（旧实现会把它改成截断标记）",
			len(*origB64), len(expected))
	}
}

// TestShrinkMessagesForPersist_OutputPartNotMutated 同上，AssistantGenMultiContent 路径。
func TestShrinkMessagesForPersist_OutputPartNotMutated(t *testing.T) {
	big := strings.Repeat("B", 2*1024*1024)
	expected := big
	orig := &schema.Message{
		Role: schema.Assistant,
		AssistantGenMultiContent: []schema.MessageOutputPart{
			{
				Type: schema.ChatMessagePartTypeImageURL,
				Image: &schema.MessageOutputImage{
					MessagePartCommon: schema.MessagePartCommon{
						Base64Data: &big,
						MIMEType:   "image/png",
					},
				},
			},
		},
	}

	shrunk := shrinkMessagesForPersist([]*schema.Message{orig})

	got := shrunk[0].AssistantGenMultiContent[0].Image.Base64Data
	if got == nil || !strings.HasPrefix(*got, "<truncated ") {
		t.Errorf("持久化副本应被截断: %v", got)
	}
	if origB64 := orig.AssistantGenMultiContent[0].Image.Base64Data; *origB64 != expected {
		t.Errorf("原消息 base64 被写穿: 长度=%d 期望=%d", len(*origB64), len(expected))
	}
}

// TestShrinkMessagesForPersist_SmallDataUntouched 确认没超阈值的数据原样保留。
func TestShrinkMessagesForPersist_SmallDataUntouched(t *testing.T) {
	small := "aGVsbG8="
	orig := &schema.Message{
		Role: schema.User,
		UserInputMultiContent: []schema.MessageInputPart{
			{
				Type: schema.ChatMessagePartTypeImageURL,
				Image: &schema.MessageInputImage{
					MessagePartCommon: schema.MessagePartCommon{Base64Data: &small},
				},
			},
		},
	}
	shrunk := shrinkMessagesForPersist([]*schema.Message{orig})
	if got := shrunk[0].UserInputMultiContent[0].Image.Base64Data; *got != small {
		t.Errorf("未超阈值不应截断: %q", *got)
	}
}

// 关于 Append / Replace 的快照改动（issue #11 的数据竞争部分）：本机无法用
// -race 验证 —— aarch64 上 ThreadSanitizer 报 "unsupported VMA range"，直接
// FATAL 退出，所以这里不保留一个无法执行的并发测试。快照改动的依据是代码
// 本身：persistConvLocked 不持锁读 conv.Messages，而 Append / Replace /
// trimLocked 在持锁时继续修改同一个切片。
//
// 另外观察到的两个既有问题（不在 #11 范围内，未修）：
//   1. persistConvLocked 所有 goroutine 共用同一个 `<target>.tmp` 路径，
//      并发 persist 会互相 rename 抢走临时文件，出现
//      "persist rename failed ...: no such file or directory"；
//   2. 这些 goroutine 没有被 join，调用方返回后仍在写磁盘
//      （测试里表现为 t.TempDir 的 RemoveAll cleanup 报 "directory not empty"）。
