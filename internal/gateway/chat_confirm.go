package gateway

import (
	"strings"

	"github.com/DIYgod/pinky/internal/screen"
)

// Soul exposes its composer, message list and outgoing avatar as tree nodes.
// Keep other layouts on the regular settle path until their semantics are known.
func soulComposer(s *screen.Screen) *screen.Element {
	if s == nil || s.App.ID != "com.soul.soulapp" || s.Locked || s.Partial || s.Unsettled || s.AppHidden || s.TreeTooSlow {
		return nil
	}
	var input *screen.Element
	for i := range s.Elements {
		e := &s.Elements[i]
		if e.Role == screen.RoleInput {
			if input != nil || e.Source != screen.SourceTree || e.Masked || e.Hidden || e.Bounds.Empty() {
				return nil
			}
			input = e
		}
	}
	return input
}

func soulSendDraft(s *screen.Screen, a Action, p *prep) string {
	if a.Tool != "tap" || a.LongPress || p.target == nil {
		return ""
	}
	input := soulComposer(s)
	if input == nil || strings.TrimSpace(input.Label) == "" || p.point.X <= input.Bounds.Center().X ||
		p.point.Y < input.Bounds.Y || p.point.Y >= input.Bounds.Y+input.Bounds.H {
		return ""
	}
	for _, e := range s.Elements {
		if e.Source == screen.SourceTree && (e.Label == "发送" || e.Label == "Send") && e.Bounds.Contains(p.point) {
			return input.Label
		}
	}
	return ""
}

func soulSendConfirmed(before, after *screen.Screen, draft string) bool {
	input := soulComposer(after)
	if input == nil || input.Label != "" || input.Content != "" || before.Width != after.Width || before.Height != after.Height {
		return false
	}
	// If this text was already visible in history, movement or recycling
	// could make the old bubble appear new. Use the normal settle path.
	for _, e := range before.Elements {
		if e.Role == screen.RoleText && e.Label == draft {
			return false
		}
	}
	for _, list := range after.Elements {
		if list.Role != screen.RoleList || list.Source != screen.SourceTree || list.TreePath == "" {
			continue
		}
		if !sameChatHeader(before, after, list.Bounds.Y) {
			continue
		}
		parent := list.TreePath + "/"
		for _, b := range after.Elements {
			if b.Source != screen.SourceTree || b.Role != screen.RoleText || b.Label != draft || b.Masked || b.Hidden ||
				!strings.HasPrefix(b.TreePath, parent) || !list.Bounds.Contains(b.Bounds.Center()) || b.Bounds.Center().Y >= input.Bounds.Y {
				continue
			}
			// A matching incoming bubble has its avatar on the left.
			for _, avatar := range after.Elements {
				c := avatar.Bounds.Center()
				if avatar.Source == screen.SourceTree && avatar.Role == screen.RoleButton && avatar.Label == "" &&
					strings.HasPrefix(avatar.TreePath, parent) && c.X > after.Width*4/5 && c.X >= b.Bounds.X+b.Bounds.W &&
					c.Y >= b.Bounds.Y && c.Y < b.Bounds.Y+b.Bounds.H {
					return true
				}
			}
		}
	}
	return false
}

// The chat title (or matching-screen heading) stays above the message list.
func sameChatHeader(before, after *screen.Screen, top int) bool {
	for _, e := range before.Elements {
		if e.Source != screen.SourceTree || e.Role != screen.RoleText || e.Label == "" || e.TreePath == "" || e.Bounds.Center().Y >= top || e.Bounds.Center().X >= before.Width/2 {
			continue
		}
		for _, f := range after.Elements {
			if f.TreePath == e.TreePath && f.Role == e.Role && f.Label == e.Label && f.Bounds == e.Bounds && f.Source == screen.SourceTree {
				return true
			}
		}
		return false
	}
	return false
}
