package main

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"runtime"
	"strings"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/net/html"
)

//go:embed font.b64
var fontBase64 string

//go:embed FONT-LICENSE.txt
var fontLicense string

const cardWidth = 1080
const cardHeight = 1440
const pageBottom = 1320
const maxPages = 100

type cardBlock struct {
	Text, Image string
	Heading     bool
}
type cardLine struct {
	Text, Image string
	Heading     bool
	Height      int
}
type cardPage []cardLine

func cardBlocks(root *html.Node) []cardBlock {
	var out []cardBlock
	var buf strings.Builder
	flush := func() {
		if strings.TrimSpace(buf.String()) != "" {
			out = append(out, cardBlock{Text: strings.TrimSpace(buf.String())})
		}
		buf.Reset()
	}
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.TextNode {
			buf.WriteString(n.Data)
			return
		}
		switch n.Data {
		case "img":
			flush()
			out = append(out, cardBlock{Image: attr(n, "src")})
			return
		case "h1", "h2", "h3", "h4", "h5", "h6":
			flush()
			out = append(out, cardBlock{Text: nodeText(n), Heading: true})
			return
		case "pre":
			flush()
			out = append(out, cardBlock{Text: nodeText(n)})
			return
		case "table":
			flush()
			out = append(out, cardBlock{Text: "［表格转为逐行文本，列以 | 分隔］\n" + plainText(n)})
			return
		case "li":
			flush()
			buf.WriteString("• ")
		case "br":
			buf.WriteByte('\n')
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			visit(c)
		}
		switch n.Data {
		case "p", "li", "blockquote", "section", "div", "header":
			flush()
		}
	}
	visit(root)
	flush()
	return out
}
func fontFaces() (font.Face, font.Face, error) {
	b, e := base64.StdEncoding.DecodeString(fontBase64)
	if e != nil {
		return nil, nil, e
	}
	collection, e := opentype.ParseCollection(b)
	if e != nil {
		return nil, nil, e
	}
	f, e := collection.Font(2)
	if e != nil {
		return nil, nil, e
	}
	normal, e := opentype.NewFace(f, &opentype.FaceOptions{Size: 36, DPI: 72, Hinting: font.HintingNone})
	if e != nil {
		return nil, nil, e
	}
	heading, e := opentype.NewFace(f, &opentype.FaceOptions{Size: 52, DPI: 72, Hinting: font.HintingNone})
	return normal, heading, e
}
func wrapText(text string, face font.Face, width int) []string {
	var lines []string
	for _, paragraph := range strings.Split(strings.ReplaceAll(text, "\t", "    "), "\n") {
		var line []rune
		for _, r := range paragraph {
			candidate := append(append([]rune(nil), line...), r)
			if len(line) > 0 && font.MeasureString(face, string(candidate)) > fixed.I(width) {
				cut := len(line)
				// Keep closing punctuation with the preceding character where it fits.
				if strings.ContainsRune("，。！？；：、）》】」』〕〉…,.!?;:%％", r) && cut > 1 {
					cut--
					for cut > 0 && strings.ContainsRune("，。！？；：、）》】」』〕〉…,.!?;:%％", line[cut]) {
						cut--
					}
					if cut == 0 || font.MeasureString(face, string(append(append([]rune(nil), line[cut:]...), r))) > fixed.I(width) {
						cut = len(line)
					}
				}
				lines = append(lines, string(line[:cut]))
				line = append(append([]rune(nil), line[cut:]...), r)
			} else {
				line = candidate
			}
		}
		lines = append(lines, string(line))
	}
	return lines
}
func paginate(blocks []cardBlock, a *Article, normal, heading font.Face) ([]cardPage, error) {
	pages := []cardPage{{}}
	y := 110
	add := func(line cardLine) error {
		if y+line.Height > pageBottom {
			pages = append(pages, cardPage{})
			y = 110
		}
		if len(pages) > maxPages {
			return fmt.Errorf("分页超过 %d 页，请拆分文章", maxPages)
		}
		pages[len(pages)-1] = append(pages[len(pages)-1], line)
		y += line.Height
		return nil
	}
	for _, b := range blocks {
		if b.Image != "" {
			asset, ok := a.Assets[b.Image]
			if !ok {
				return nil, fmt.Errorf("分页图片数据缺失")
			}
			cfg, _, e := image.DecodeConfig(bytes.NewReader(asset.Data))
			if e != nil {
				return nil, e
			}
			h := int(float64(cfg.Height) * 920 / float64(cfg.Width))
			if h > 700 {
				h = 700
			}
			if h < 60 {
				h = 60
			}
			if e = add(cardLine{Image: b.Image, Height: h + 32}); e != nil {
				return nil, e
			}
			continue
		}
		face := normal
		height := 58
		if b.Heading {
			face = heading
			height = 80
		}
		if b.Text == "" {
			continue
		}
		lines := wrapText(b.Text, face, 920)
		blockHeight := len(lines) * height
		// Move ordinary paragraphs as a whole. Only blocks taller than a page split.
		if blockHeight <= pageBottom-110 && y > 110 && y+blockHeight > pageBottom {
			pages = append(pages, cardPage{})
			y = 110
			if len(pages) > maxPages {
				return nil, fmt.Errorf("分页超过 %d 页，请拆分文章", maxPages)
			}
		}
		for _, line := range lines {
			if e := add(cardLine{Text: line, Heading: b.Heading, Height: height}); e != nil {
				return nil, e
			}
		}
		// Spacing must never create a page containing only a blank line.
		if y+24 <= pageBottom {
			if e := add(cardLine{Height: 24}); e != nil {
				return nil, e
			}
		}
	}
	return pages, nil
}
func parseColor(s string) color.RGBA {
	var r, g, b uint8
	_, _ = fmt.Sscanf(s, "#%02x%02x%02x", &r, &g, &b)
	return color.RGBA{r, g, b, 255}
}
func renderPage(page cardPage, index, total int, a *Article, normal, heading font.Face) ([]byte, error) {
	canvas := image.NewRGBA(image.Rect(0, 0, cardWidth, cardHeight))
	bg := color.RGBA{255, 255, 255, 255}
	theme := str(a.Values, "theme")
	if theme == "warm" {
		bg = color.RGBA{255, 248, 239, 255}
	}
	if theme == "journal" {
		bg = color.RGBA{245, 247, 242, 255}
	}
	draw.Draw(canvas, canvas.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)
	accentValue := str(a.Values, "color")
	if accentValue == "" {
		accentValue = defaultAccent(theme)
	}
	accent := parseColor(accentValue)
	draw.Draw(canvas, image.Rect(64, 54, 1016, 64), image.NewUniform(accent), image.Point{}, draw.Src)
	y := 110
	for _, line := range page {
		if line.Image != "" {
			asset := a.Assets[line.Image]
			im, _, e := image.Decode(bytes.NewReader(asset.Data))
			if e != nil {
				return nil, e
			}
			h := line.Height - 32
			w := int(float64(im.Bounds().Dx()) * float64(h) / float64(im.Bounds().Dy()))
			if w > 920 {
				w = 920
			}
			rect := image.Rect((cardWidth-w)/2, y, (cardWidth+w)/2, y+h)
			xdraw.ApproxBiLinear.Scale(canvas, rect, im, im.Bounds(), draw.Over, nil)
		} else {
			face := normal
			ink := color.RGBA{40, 40, 40, 255}
			if line.Heading {
				face = heading
				ink = accent
			}
			d := font.Drawer{Dst: canvas, Src: image.NewUniform(ink), Face: face, Dot: fixed.P(80, y+face.Metrics().Ascent.Ceil())}
			d.DrawString(line.Text)
		}
		y += line.Height
	}
	d := font.Drawer{Dst: canvas, Src: image.NewUniform(accent), Face: normal, Dot: fixed.P(80, 1380)}
	d.DrawString(fmt.Sprintf("%02d / %02d", index+1, total))
	var b bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if e := encoder.Encode(&b, canvas); e != nil {
		return nil, e
	}
	return b.Bytes(), nil
}
func cards(a *Article, preview bool) (Response, error) {
	normal, heading, e := fontFaces()
	if e != nil {
		return Response{}, fmt.Errorf("CJK 字体加载失败：%w", e)
	}
	defer normal.Close()
	defer heading.Close()
	blocks := cardBlocks(a.Root)
	body, e := paginate(blocks, a, normal, heading)
	if e != nil {
		return Response{}, e
	}
	// Cover may span multiple pages for very long titles: never crop or drop text.
	coverBlocks := []cardBlock{{Text: a.Title, Heading: true}, {Text: a.Author}, {Text: a.Digest}}
	coverArticle := *a
	coverArticle.Assets = map[string]Asset{}
	for k, v := range a.Assets {
		coverArticle.Assets[k] = v
	}
	if a.Cover != nil {
		coverArticle.Assets["cover"] = *a.Cover
		coverBlocks = append(coverBlocks, cardBlock{Image: "cover"})
	}
	cover, e := paginate(coverBlocks, &coverArticle, normal, heading)
	if e != nil {
		return Response{}, e
	}
	pages := append(cover, body...)
	if len(pages) > maxPages {
		return Response{}, fmt.Errorf("卡片超过 %d 页", maxPages)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	var markup strings.Builder
	for i, page := range pages {
		data, err := renderPage(page, i, len(pages), &coverArticle, normal, heading)
		if err != nil {
			return Response{}, err
		}
		name := fmt.Sprintf("%03d.png", i+1)
		if preview {
			markup.WriteString(`<figure><img style="max-width:100%;width:540px;height:auto" alt="` + name + `" src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(data) + `"><figcaption>` + name + `</figcaption></figure>`)
			if markup.Len()+len(a.Text) > 16<<20 {
				return Response{}, fmt.Errorf("分页预览超过 16 MiB，请拆分文章")
			}
		} else {
			entry, err := zw.Create(name)
			if err != nil {
				return Response{}, err
			}
			if _, err = entry.Write(data); err != nil {
				return Response{}, err
			}
			if out.Len() > 16<<20 {
				return Response{}, fmt.Errorf("PNG ZIP 超过 16 MiB，请拆分文章")
			}
		}
		runtime.GC()
	}
	if preview {
		return Response{Preview: &Preview{Title: "小红书分页预览", HTML: markup.String(), Text: a.Text, Fields: cardFields(), Values: a.Values, RefreshCommand: "preview-cards", Actions: []Action{{Title: "导出 PNG ZIP", Command: "export-png"}, {Title: "公众号预览", Command: "preview"}}}, Status: "真实 PNG 预览；表格转逐行文本，特殊块保留文本，代码自动折行。"}, nil
	}
	for _, file := range []struct{ name, text string }{{"文案.txt", a.Title + "\n\n" + a.Text}, {"FONT-LICENSE.txt", fontLicense}, {"说明.txt", "1080×1440 PNG；首张为封面。表格按行保留并用 | 分列；代码按字符折行，特殊块保留可见文本。表情/罕见扩展汉字可能无字形。"}} {
		entry, err := zw.Create(file.name)
		if err != nil {
			return Response{}, err
		}
		if _, err = entry.Write([]byte(file.text)); err != nil {
			return Response{}, err
		}
	}
	if e = zw.Close(); e != nil {
		return Response{}, e
	}
	if out.Len() > 16<<20 {
		return Response{}, fmt.Errorf("ZIP 超过 16 MiB")
	}
	return Response{Files: []File{{Name: "xiaohongshu-cards.zip", MediaType: "application/zip", Data: out.Bytes()}, {Name: "文案.txt", MediaType: "text/plain;charset=utf-8", Data: []byte(a.Title + "\n\n" + a.Text)}}, Toast: fmt.Sprintf("已生成 %d 张真实 PNG（1080×1440）", len(pages))}, nil
}
func exportCards(a *Article) (Response, error) { return cards(a, false) }
