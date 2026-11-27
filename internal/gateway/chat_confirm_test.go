package gateway

import (
	"testing"

	"github.com/DIYgod/pinky/internal/screen"
)

func TestSoulSendConfirmation(t *testing.T) {
	node := func(role, label, path string, x, y, w, h int) screen.Element {
		return screen.Element{Role: role, Label: label, Source: screen.SourceTree, TreePath: path, Bounds: screen.Rect{X: x, Y: y, W: w, H: h}}
	}
	draft := "hello"
	editor := node("input", draft, "0/2", 10, 800, 650, 70)
	send := node("button", "发送", "0/3", 800, 800, 170, 70)
	list := node("list", "", "0/1", 0, 100, 1000, 680)
	title := node("text", "Chat", "0/0", 100, 20, 130, 60)
	before := screen.Screen{Width: 1000, Height: 1700, App: screen.App{ID: "com.soul.soulapp"}, Elements: []screen.Element{title, list, editor, send}}
	if got := soulSendDraft(&before, Action{Tool: "tap"}, &prep{target: &send, point: send.Bounds.Center()}); got != draft {
		t.Fatalf("draft %q", got)
	}
	for _, name := range []string{"confirmed", "old bubble", "incoming", "not cleared", "other app", "partial", "outside history", "ocr", "other conversation"} {
		t.Run(name, func(t *testing.T) {
			pre := before
			empty := editor
			empty.Label = ""
			bubble := node("text", draft, "0/1/2", 450, 600, 350, 80)
			avatar := node("button", "", "0/1/3", 880, 600, 80, 80)
			post := pre
			post.Elements = []screen.Element{title, list, bubble, avatar, empty}
			switch name {
			case "old bubble":
				pre.Elements = append(append([]screen.Element(nil), pre.Elements...), bubble)
			case "incoming":
				post.Elements[3].Bounds.X = 10
			case "not cleared":
				post.Elements[4] = editor
			case "other app":
				post.App.ID = "other"
			case "partial":
				post.Partial = true
			case "outside history":
				post.Elements[2].TreePath = "0/10/2"
			case "ocr":
				post.Elements[2].Source = screen.SourceOCR
			case "other conversation":
				post.Elements[0].Label = "Other"
			}
			if got := soulSendConfirmed(&pre, &post, draft); got != (name == "confirmed") {
				t.Errorf("confirmed %t", got)
			}
		})
	}
}
