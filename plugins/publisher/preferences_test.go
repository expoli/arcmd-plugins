//go:build !(wasip1 && wasm)

package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestRememberStyleWithoutRememberingArticle(t *testing.T) {
	var stored []byte
	mockHost(t, func(r hostRequest, data []byte) (hostReply, []byte, error) {
		if r.Key != styleStateKey {
			return hostReply{}, nil, fmt.Errorf("unexpected key")
		}
		switch r.Op {
		case "state.get":
			return hostReply{OK: true}, stored, nil
		case "state.set":
			stored = append([]byte(nil), data...)
			return hostReply{OK: true}, nil, nil
		default:
			return hostReply{}, nil, fmt.Errorf("unexpected op %s", r.Op)
		}
	})
	first := testRequest("# 第一篇\n\n正文")
	first.Command = "preview"
	first.Args = map[string]any{"theme": "warm", "css": "p { color: #123456; }", "title": "修改后的第一篇", "author": "仅本篇作者"}
	if _, err := handleRequest(first); err != nil {
		t.Fatal(err)
	}
	if len(stored) == 0 {
		t.Fatal("style was not persisted")
	}
	for _, forbidden := range []string{"修改后的第一篇", "仅本篇作者", "正文"} {
		if bytes.Contains(stored, []byte(forbidden)) {
			t.Fatal("article content leaked into style preferences")
		}
	}
	second := testRequest("# 第二篇\n\n新正文")
	second.Command = "preview"
	out, err := handleRequest(second)
	if err != nil {
		t.Fatal(err)
	}
	if out.Preview.Title != "第二篇" || str(out.Preview.Values, "author") != "" {
		t.Fatal("article metadata carried over")
	}
	if str(out.Preview.Values, "theme") != "warm" || !strings.Contains(out.Preview.HTML, "color:#123456;") {
		t.Fatal("saved style was not restored")
	}
	before := append([]byte(nil), stored...)
	second.Args = map[string]any{"css": "p { position: fixed; }"}
	if _, err := handleRequest(second); err == nil {
		t.Fatal("unsafe style accepted")
	}
	if !bytes.Equal(before, stored) {
		t.Fatal("failed preview replaced a working style")
	}
}

func TestChangingPresetUsesItsDefaultAccent(t *testing.T) {
	req := testRequest("# 标题")
	a, err := renderArticle(req)
	if err != nil {
		t.Fatal(err)
	}
	if str(a.Values, "color") != "" {
		t.Fatal("computed default must not masquerade as a user override")
	}
	req.Args = a.Values
	req.Args["theme"] = "warm"
	warm, err := renderArticle(req)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(warm.HTML, "color:#b45d42;") {
		t.Fatal("theme switch retained previous preset accent")
	}
	req.Args["color"] = "#112233"
	custom, err := renderArticle(req)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(custom.HTML, "color:#112233;") {
		t.Fatal("explicit user accent was lost")
	}
}
