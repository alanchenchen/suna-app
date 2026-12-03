package timeline

import (
	"slices"
	"strings"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

func liveUserEntry(parts []protocol.MessagePart) *Entry {
	// 已发布的条目不能引用发送调用方的可变切片。当前 part 和 source 都是值类型。
	parts = slices.Clone(parts)
	var text strings.Builder
	for _, part := range parts {
		if part.Type == "text" {
			text.WriteString(part.Text)
		}
	}
	return &Entry{Kind: KindUser, Text: text.String(), UserParts: parts}
}

func hasImagePart(parts []protocol.MessagePart) bool {
	for _, part := range parts {
		if part.Type == "image" {
			return true
		}
	}
	return false
}
