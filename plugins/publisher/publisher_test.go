//go:build !(wasip1 && wasm)

package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

// mockHost exercises the same framed protocol as the WASM host bridge.
func mockHost(t *testing.T, handler func(hostRequest, []byte) (hostReply, []byte, error)) {
	t.Helper()
	old := nativeBridge
	t.Cleanup(func() { nativeBridge = old })
	nativeBridge = func(frame []byte) ([]byte, error) {
		n := int(binary.BigEndian.Uint32(frame))
		var req hostRequest
		if err := json.Unmarshal(frame[4:4+n], &req); err != nil {
			t.Fatal(err)
		}
		rep, body, err := handler(req, frame[4+n:])
		if err != nil {
			return nil, err
		}
		h, err := json.Marshal(rep)
		if err != nil {
			t.Fatal(err)
		}
		out := make([]byte, 4+len(h)+len(body))
		binary.BigEndian.PutUint32(out, uint32(len(h)))
		copy(out[4:], h)
		copy(out[4+len(h):], body)
		return out, nil
	}
}
func testPNG(t *testing.T) []byte {
	t.Helper()
	im := image.NewRGBA(image.Rect(0, 0, 12, 8))
	im.Set(1, 1, color.RGBA{255, 0, 0, 255})
	var b bytes.Buffer
	if err := png.Encode(&b, im); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func testRequest(text string) Request {
	return Request{ActiveSpace: "space", Document: &Document{Path: "笔记/文章.md", Text: text}, Args: map[string]any{}}
}
func TestRenderThemesAndSource(t *testing.T) {
	source := "# 中文标题\n\n正文 [链接](https://example.com/a?q=1&b=2)\n\n```html\n<!-- 保留代码注释 -->\n```\n\n<!-- 删除正文注释 -->\n<details><summary>折叠标题</summary><p>折叠正文</p></details>"
	for _, theme := range []string{"journal", "minimal", "warm"} {
		t.Run(theme, func(t *testing.T) {
			req := testRequest(source)
			req.Args = map[string]any{"theme": theme, "css": "section p { color: #123456; }"}
			a, err := renderArticle(req)
			if err != nil {
				t.Fatal(err)
			}
			if req.Document.Text != source {
				t.Fatal("source modified")
			}
			if !strings.Contains(attr(findTag(a.Root, "section"), "style"), "font-size:16px") {
				t.Fatal("missing inline theme")
			}
			if !strings.Contains(attr(findTag(a.Root, "p"), "style"), "color:#123456;") {
				t.Fatal("CSS not inlined")
			}
			if !strings.Contains(nodeText(findTag(a.Root, "code")), "<!-- 保留代码注释 -->") {
				t.Fatal("code comment lost")
			}
			if strings.Contains(a.HTML, "删除正文注释") {
				t.Fatal("HTML comment retained")
			}
			if attr(findTag(a.Root, "a"), "href") != "https://example.com/a?q=1&b=2" {
				t.Fatal("HTTPS link lost")
			}
			if !strings.Contains(a.Text, "折叠正文") || !strings.Contains(a.HTML, "折叠正文") {
				t.Fatal("folded content lost")
			}
			want := map[string]string{"journal": "border-bottom:2px solid #315b48", "minimal": "letter-spacing:1px", "warm": "border-left:6px solid #b45d42"}[theme]
			if !strings.Contains(a.HTML, want) {
				t.Fatalf("theme missing %s", want)
			}
		})
	}
}
func TestAssetsAndGradientFallback(t *testing.T) {
	data := testPNG(t)
	var reads []string
	mockHost(t, func(r hostRequest, _ []byte) (hostReply, []byte, error) {
		reads = append(reads, r.Op+":"+r.Path+r.URL)
		return hostReply{OK: true, Status: 200}, data, nil
	})
	req := testRequest("---\ncover: 'gradient:blue'\n---\n# 图\n\n![中文](图片/示例.png)\n\n![远程](https://example.com/image.png)")
	a, err := renderArticle(req)
	if err != nil {
		t.Fatal(err)
	}
	if len(reads) != 2 || reads[0] != "space.read_file:笔记/图片/示例.png" || reads[1] != "http.request:https://example.com/image.png" {
		t.Fatalf("wrong asset reads: %v", reads)
	}
	if a.Cover == nil || a.Cover.Source != "图片/示例.png" || !strings.Contains(a.Warning, "渐变") {
		t.Fatal("gradient did not fall back to first image")
	}
	if strings.Count(a.HTML, "data:image/png;base64,") != 2 {
		t.Fatal("images not embedded")
	}
}
func TestRejectNonFiniteTypography(t *testing.T) {
	for _, key := range []string{"fontSize", "lineHeight"} {
		for _, value := range []string{"NaN", "+Inf", "-Inf"} {
			req := testRequest("# 标题")
			req.Args[key] = value
			if _, err := renderArticle(req); err == nil {
				t.Fatalf("accepted %s=%s", key, value)
			}
		}
	}
}
