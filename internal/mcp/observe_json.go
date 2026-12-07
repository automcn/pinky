package mcp

import (
	"encoding/json"
	"fmt"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/DIYgod/pinky/internal/gateway"
	"github.com/DIYgod/pinky/internal/screen"
)

// Only fields already visible in the gateway's agent view, plus bounds
// and relationships between its visible refs, cross this boundary. Never
// marshal screen.Element or the raw driver hierarchy: those contain
// internal IDs, paths, input content and masking metadata.
type observeJSON struct {
	Version int         `json:"version"`
	Status  string      `json:"status"`
	Error   string      `json:"error,omitempty"`
	Message string      `json:"message,omitempty"`
	Device  string      `json:"device,omitempty"`
	Rule    string      `json:"rule,omitempty"`
	Screen  *screenJSON `json:"screen,omitempty"`
}

type screenJSON struct {
	Width       int           `json:"width"`
	Height      int           `json:"height"`
	App         appJSON       `json:"app"`
	Orientation string        `json:"orientation"`
	Locked      bool          `json:"locked"`
	Keyboard    bool          `json:"keyboard"`
	Partial     bool          `json:"partial"`
	Unsettled   bool          `json:"unsettled"`
	AppHidden   bool          `json:"app_hidden"`
	TreeTooSlow bool          `json:"tree_too_slow"`
	Hierarchy   bool          `json:"hierarchy"`
	Filtered    bool          `json:"filtered"`
	RootRef     int           `json:"root_ref,omitempty"`
	MaxDepth    *int          `json:"max_depth,omitempty"`
	Elements    []elementJSON `json:"elements"`
}

type appJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type boundsJSON struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

type elementJSON struct {
	Ref       int        `json:"ref,omitempty"`
	ParentRef int        `json:"parent_ref,omitempty"`
	Role      string     `json:"role"`
	Label     string     `json:"label"`
	Source    string     `json:"source"`
	Bounds    boundsJSON `json:"bounds"`
	States    []string   `json:"states"`
}

func validateObserveFormat(in observeIn) *gateway.Result {
	if in.Format != "" && in.Format != "text" && in.Format != "json" {
		return &gateway.Result{Error: gateway.ErrInvalidArgument, Message: "format must be text or json."}
	}
	if in.Format != "json" && (in.RootRef != 0 || in.MaxDepth != nil) {
		return &gateway.Result{Error: gateway.ErrInvalidArgument, Message: "root_ref and max_depth require format=json."}
	}
	if in.RootRef < 0 || (in.MaxDepth != nil && (*in.MaxDepth < 0 || *in.MaxDepth > 64)) {
		return &gateway.Result{Error: gateway.ErrInvalidArgument, Message: "Invalid root_ref or max_depth."}
	}
	if in.Format == "json" && (in.Screenshot || strings.TrimSpace(in.Save) != "") {
		return &gateway.Result{Error: gateway.ErrInvalidArgument, Message: "Use text format for screenshots and downloads."}
	}
	return nil
}

func renderObservationJSON(res *gateway.Result, in observeIn) *sdk.CallToolResult {
	out := observeJSON{Version: 1, Status: string(res.Status), Error: string(res.Error), Message: res.Message, Device: res.Device, Rule: res.Rule}
	if res.Screen != nil {
		view, err := structuredScreen(res.Screen, in.RootRef, in.MaxDepth)
		if err != nil {
			out.Error = string(gateway.ErrInvalidArgument)
			out.Message = err.Error()
		} else {
			out.Screen = view
		}
	}
	encoded, _ := json.Marshal(out) // only concrete, JSON-safe fields
	return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: string(encoded)}}, StructuredContent: out, IsError: out.Error != ""}
}

func structuredScreen(s *screen.Screen, root int, maxDepth *int) (*screenJSON, error) {
	v := &screenJSON{Width: s.Width, Height: s.Height, App: appJSON{ID: s.App.ID, Name: s.App.Name},
		Orientation: s.Orientation, Locked: s.Locked, Keyboard: s.Keyboard, Partial: s.Partial, Unsettled: s.Unsettled,
		AppHidden: s.AppHidden, TreeTooSlow: s.TreeTooSlow, Filtered: root != 0 || maxDepth != nil, RootRef: root, MaxDepth: maxDepth, Elements: []elementJSON{}}
	// A parent must be present in the filtered agent view. Skipped native
	// wrappers do not become new nodes, and OCR text has no tree parent.
	byPath := map[string]int{}
	byRef := map[int]string{}
	for _, e := range s.Elements {
		if e.Source == screen.SourceOCR || e.Ref <= 0 || e.Hidden {
			continue
		}
		if e.TreePath == "" {
			continue
		}
		if _, dup := byPath[e.TreePath]; dup {
			// Unknown or ambiguous hierarchy: refuse structural queries.
			return nil, fmt.Errorf("The screen hierarchy is ambiguous; observe without a subtree.")
		}
		byPath[e.TreePath] = e.Ref
		byRef[e.Ref] = e.TreePath
	}
	v.Hierarchy = len(byPath) > 0
	for _, e := range s.Elements {
		if e.Ref > 0 && e.Source != screen.SourceOCR && !e.Hidden && e.TreePath == "" {
			v.Hierarchy = false
			break
		}
	}
	if v.Filtered && !v.Hierarchy {
		return nil, fmt.Errorf("This screen has no supported hierarchy; use a full JSON observation.")
	}
	rootPath := ""
	if root != 0 {
		rootPath = byRef[root]
		if rootPath == "" {
			return nil, fmt.Errorf("root_ref is not a visible element of the current screen; observe again.")
		}
	}
	parent := func(path string) int {
		for {
			i := strings.LastIndexByte(path, '/')
			if i < 0 {
				return 0
			}
			p := path[:i]
			if n := byPath[p]; n != 0 {
				return n
			}
			path = p
		}
	}
	// Compute depth through visible ancestors; never reveal native paths.
	depth := func(ref int) int {
		n := 0
		for p := parent(byRef[ref]); p != 0 && p != root; p = parent(byRef[p]) {
			n++
		}
		if root != 0 && ref != root {
			n++
		}
		return n
	}
	for _, e := range s.Elements {
		path := byRef[e.Ref]
		if v.Filtered {
			if path == "" {
				continue
			}
			if rootPath != "" && path != rootPath && !strings.HasPrefix(path, rootPath+"/") {
				continue
			}
			if maxDepth != nil && depth(e.Ref) > *maxDepth {
				continue
			}
		}
		parentRef := 0
		if path != "" && e.Ref != root {
			parentRef = parent(path)
		}
		// Hidden/masked nodes carry the exact label already presented in
		// the text view; internal fields are deliberately not included.
		states := append([]string{}, e.States...)
		v.Elements = append(v.Elements, elementJSON{Ref: e.Ref, ParentRef: parentRef, Role: e.Role, Label: e.Label, Source: string(e.Source),
			Bounds: boundsJSON{X: e.Bounds.X, Y: e.Bounds.Y, Width: e.Bounds.W, Height: e.Bounds.H}, States: states})
	}
	return v, nil
}
