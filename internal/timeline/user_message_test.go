package timeline

import (
	"slices"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

func TestLiveUserPartsFromSendAreImmutableAndOrdered(t *testing.T) {
	tl := New()
	tl.Reset("s1")
	parts := []protocol.MessagePart{
		{Type: "text", Text: "Before"},
		{Type: "image", Source: protocol.AttachmentRef{Kind: "path", Path: "/example/photo.png", Name: "photo.png", MimeType: "image/png", Size: 1024}},
		{Type: "text", Text: "After"},
	}
	want := slices.Clone(parts)
	if err := tl.sendUserMessage("local", parts, func() error {
		pushWire(t, tl, "agent.run", `{"session_id":"s1","run_id":"r1","state":"running","phase":"model"}`)
		pushWire(t, tl, "agent.delta", `{"session_id":"s1","kind":"assistant","content":"Early response"}`)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	parts[0].Text = "mutated"
	parts[1].Source.Path = "/example/other.png"
	got := tl.Entries()
	if len(got) != 2 || got[0].Kind != KindUser || got[0].ID != "local" || !slices.Equal(got[0].UserParts, want) || got[0].Text != "BeforeAfter" {
		t.Fatalf("did not preserve local user parts before early reply: %+v", got)
	}
	if got[1].Kind != KindAssistant || !got[1].Streaming || got[1].Text != "Early response" {
		t.Fatalf("local insertion changed the early reply: %+v", got[1])
	}
}

func TestIncomingUserPartsPreserveImagesEvenWithoutName(t *testing.T) {
	tl := New()
	tl.Reset("s1")
	pushWire(t, tl, "session.user_message", `{"session_id":"other","message_id":"wrong","parts":[{"type":"image"}]}`)
	const pure = `{"session_id":"s1","message_id":"pure","parts":[{"type":"image","source":{"kind":"path","path":"/example/photo.png"}}]}`
	pushWire(t, tl, "session.user_message", pure)
	pushWire(t, tl, "session.user_message", pure)
	pushWire(t, tl, "session.user_message", `{"session_id":"s1","message_id":"mixed","parts":[{"type":"text","text":"First"},{"type":"image","source":{"kind":"url","url":"https://example.com/photo.png","name":"photo.png"}},{"type":"text","text":"Last"}]}`)
	got := tl.Entries()
	if len(got) != 2 || got[0].Kind != KindUser || got[0].ID != "pure" || got[0].Text != "" || got[1].Kind != KindUser || got[1].ID != "mixed" {
		t.Fatalf("unexpected user rows: %+v", got)
	}
	if want := []protocol.MessagePart{{Type: "image", Source: protocol.AttachmentRef{Kind: "path", Path: "/example/photo.png"}}}; !slices.Equal(got[0].UserParts, want) {
		t.Fatalf("image-only parts = %#v", got[0].UserParts)
	}
	want := []protocol.MessagePart{
		{Type: "text", Text: "First"},
		{Type: "image", Source: protocol.AttachmentRef{Kind: "url", URL: "https://example.com/photo.png", Name: "photo.png"}},
		{Type: "text", Text: "Last"},
	}
	if !slices.Equal(got[1].UserParts, want) {
		t.Fatalf("mixed parts = %#v", got[1].UserParts)
	}
}

func TestUserSnapshotRetainsAuthoritativeKind(t *testing.T) {
	tl := New()
	const ref = "[image: photo.png, source=/example/photo.png]"
	tl.RestoreSnapshot(&protocol.SessionSnapshot{Messages: []protocol.SnapshotMessage{
		{Role: "user", Kind: protocol.SnapshotKindText, Content: ref},
		{Role: "user", Kind: protocol.SnapshotKindMedia, Content: ref},
	}})
	got := tl.Entries()
	if len(got) != 2 || got[0].SnapshotKind != protocol.SnapshotKindText || got[1].SnapshotKind != protocol.SnapshotKindMedia {
		t.Fatalf("lost snapshot kinds: %+v", got)
	}
	for _, row := range got {
		if row.Kind != KindUser || row.UserParts != nil || row.Text != ref {
			t.Fatalf("changed snapshot role or content: %+v", row)
		}
	}
}
