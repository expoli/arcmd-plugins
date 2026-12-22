//go:build !(wasip1 && wasm)

package main

import (
	"archive/zip"
	"bytes"
	"image/png"
	"io"
	"strings"
	"testing"

	"golang.org/x/image/math/fixed"
)

func TestChineseGlyphsAndPagination(t *testing.T) {
	normal, heading, err := fontFaces()
	if err != nil {
		t.Fatal(err)
	}
	defer normal.Close()
	defer heading.Close()
	for _, r := range "中文测试标题分页" {
		rect, mask, offset, advance, ok := normal.Glyph(fixed.P(0, 60), r)
		if !ok || mask == nil || rect.Empty() || advance <= 0 {
			t.Fatalf("no actual glyph for %c", r)
		}
		ink := false
		for y := 0; y < rect.Dy(); y++ {
			for x := 0; x < rect.Dx(); x++ {
				_, _, _, a := mask.At(offset.X+x, offset.Y+y).RGBA()
				if a != 0 {
					ink = true
				}
			}
		}
		if !ink {
			t.Fatalf("empty glyph for %c", r)
		}
	}
	text := strings.Repeat("中文分页内容完整0123456789", 200)
	pages, err := paginate([]cardBlock{{Text: text}}, &Article{}, normal, heading)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) < 2 {
		t.Fatal("fixture did not paginate")
	}
	var got strings.Builder
	for _, page := range pages {
		y := 110
		for _, line := range page {
			got.WriteString(line.Text)
			y += line.Height
		}
		if y > pageBottom {
			t.Fatal("page overflow")
		}
	}
	if got.String() != text {
		t.Fatal("pagination dropped or reordered content")
	}
}
func TestCardsExportAndPreview(t *testing.T) {
	req := testRequest("# 中文标题\n\n正文首段\n\n```html\n<!-- 代码保留 -->\n```\n\n<details><summary>摘要</summary><p>折叠内容</p></details>")
	a, err := renderArticle(req)
	if err != nil {
		t.Fatal(err)
	}
	out, err := exportCards(a)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Files) != 2 {
		t.Fatalf("files: %d", len(out.Files))
	}
	for _, f := range out.Files {
		if len(f.Data) > 16<<20 {
			t.Fatalf("file exceeds core limit: %s", f.Name)
		}
	}
	z, err := zip.NewReader(bytes.NewReader(out.Files[0].Data), int64(len(out.Files[0].Data)))
	if err != nil {
		t.Fatal(err)
	}
	pngs := 0
	for _, entry := range z.File {
		r, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(entry.Name, ".png") {
			pngs++
			im, err := png.Decode(bytes.NewReader(b))
			if err != nil {
				t.Fatal(err)
			}
			if im.Bounds().Dx() != 1080 || im.Bounds().Dy() != 1440 {
				t.Fatalf("wrong PNG bounds %v", im.Bounds())
			}
			// Text must contribute visible ink inside the content area, beyond decorations.
			changed := false
			bg := im.At(0, 0)
			br, bgG, bb, ba := bg.RGBA()
			for y := 110; y < 300 && !changed; y++ {
				for x := 80; x < 1000; x++ {
					r, g, b, a := im.At(x, y).RGBA()
					if r != br || g != bgG || b != bb || a != ba {
						changed = true
						break
					}
				}
			}
			if !changed {
				t.Fatal("PNG has no rendered text")
			}
		}
	}
	if pngs < 2 {
		t.Fatal("missing cover/body PNG")
	}
	for _, text := range []string{"正文首段", "<!-- 代码保留 -->", "折叠内容"} {
		if !bytes.Contains(out.Files[1].Data, []byte(text)) {
			t.Fatalf("copy lost %q", text)
		}
	}
	preview, err := cards(a, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range preview.Preview.Fields {
		if f.ID == "css" || f.ID == "fontSize" || f.ID == "lineHeight" {
			t.Fatalf("ineffective field %s", f.ID)
		}
	}
	if strings.Count(preview.Preview.HTML, "data:image/png;base64,") != pngs {
		t.Fatal("preview/export page mismatch")
	}
}
