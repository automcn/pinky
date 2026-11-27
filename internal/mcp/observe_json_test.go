package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/DIYgod/pinky/internal/gateway"
	"github.com/DIYgod/pinky/internal/screen"
)

func TestStructuredScreenHierarchy(t *testing.T) {
	s := &screen.Screen{Width: 100, Height: 200, App: screen.App{ID: "demo"}, Elements: []screen.Element{
		{Ref: 1, Role: "list", Label: "Rows", TreePath: "0/0", ID: "INTERNAL-ID", Path: "INTERNAL-PATH"},
		{Ref: 2, Role: "button", Label: "One", TreePath: "0/0/1/0", Content: "INTERNAL-CONTENT", Hint: "INTERNAL-HINT"},
		{Ref: 3, Role: "text", Label: "Child", TreePath: "0/0/1/0/0"},
		{Ref: 4, Role: "button", Label: "Two", TreePath: "0/0/2"},
		{Ref: 5, Role: "button", Label: "Outside", TreePath: "0/1"},
		{Role: "text", Label: "Pixel", Source: screen.SourceOCR},
	}}
	v, err := structuredScreen(s, 0, nil)
	if err != nil || !v.Hierarchy || v.Filtered || len(v.Elements) != 6 {
		t.Fatalf("view=%+v, err=%v", v, err)
	}
	if v.Elements[1].ParentRef != 1 || v.Elements[2].ParentRef != 2 || v.Elements[5].Ref != 0 {
		t.Fatalf("bad parent refs: %+v", v.Elements)
	}
	encoded, _ := json.Marshal(v)
	if strings.Contains(string(encoded), "INTERNAL-") || strings.Contains(string(encoded), "TreePath") {
		t.Fatal("internal driver data leaked")
	}
	d := 1
	v, err = structuredScreen(s, 1, &d)
	if err != nil || !v.Filtered || len(v.Elements) != 3 || v.Elements[0].Ref != 1 || v.Elements[1].Ref != 2 || v.Elements[2].Ref != 4 {
		t.Fatalf("subtree=%+v, err=%v", v, err)
	}
	if _, err := structuredScreen(s, 999, nil); err == nil {
		t.Fatal("unknown ref accepted")
	}
	s.Elements[4].TreePath = ""
	if _, err := structuredScreen(s, 1, nil); err == nil {
		t.Fatal("partial hierarchy accepted")
	}
	v, err = structuredScreen(s, 0, nil)
	if err != nil || v.Hierarchy || len(v.Elements) != 6 {
		t.Fatalf("flat view=%+v err=%v", v, err)
	}
}

func TestObserveJSONProtocol(t *testing.T) {
	h := newHarness(t)
	c := h.connect(t, "json-test")
	c.call(t, "phone_connect", map[string]any{"task": "Observe demo"})
	res, err := c.cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "phone_observe", Arguments: map[string]any{"format": "json"}})
	if err != nil || res.IsError {
		t.Fatalf("observe result=%v err=%v", res, err)
	}
	var got observeJSON
	b, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(b, &got); err != nil || got.Version != 1 || got.Status != "settled" || got.Screen == nil || len(got.Screen.Elements) == 0 {
		t.Fatalf("structured result=%s err=%v", b, err)
	}
	if _, ok := res.Content[0].(*sdk.TextContent); !ok {
		t.Fatal("text fallback missing")
	}
	var fallback observeJSON
	if err := json.Unmarshal([]byte(res.Content[0].(*sdk.TextContent).Text), &fallback); err != nil || fallback.Version != 1 {
		t.Fatalf("bad fallback: %v", err)
	}
	txt, isErr := c.call(t, "phone_observe", nil)
	if isErr || !strings.Contains(txt, "screen ") || !strings.Contains(txt, "[") {
		t.Fatalf("text format changed: %s", txt)
	}
	h.dev.Show("wallet")
	res, err = c.cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "phone_observe", Arguments: map[string]any{"format": "json"}})
	if err != nil {
		t.Fatal(err)
	}
	b, _ = json.Marshal(res.StructuredContent)
	if strings.Contains(string(b), "4242") || strings.Contains(string(b), "Google Wallet") || strings.Contains(string(b), "walletnfcrel") {
		t.Fatalf("blocked screen leaked: %s", b)
	}
	got = observeJSON{}
	if err := json.Unmarshal(b, &got); err != nil || got.Screen == nil || len(got.Screen.Elements) != 0 || got.Screen.App.Name != "blocked app" {
		t.Fatalf("blocked JSON=%s err=%v", b, err)
	}
}

func TestObserveJSONValidation(t *testing.T) {
	for _, in := range []observeIn{{Format: "xml"}, {RootRef: 1}, {Format: "json", Screenshot: true}, {Format: "json", Save: "x.png"}, {Format: "json", RootRef: -1}} {
		if validateObserveFormat(in) == nil {
			t.Fatalf("invalid input accepted: %+v", in)
		}
	}
	r := renderObservationJSON(&gateway.Result{Error: gateway.ErrInvalidArgument, Message: "fixture failure"}, observeIn{Format: "json"})
	if !r.IsError || r.StructuredContent == nil {
		t.Fatal("JSON error status lost")
	}
}
