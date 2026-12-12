package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/andybalholm/cascadia"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	gh "github.com/yuin/goldmark/renderer/html"
	"golang.org/x/net/html"
	"gopkg.in/yaml.v3"
)

type Asset struct {
	Source, MIME string
	Data         []byte
}
type Article struct {
	Title, Author, Digest, HTML, Text, Warning string
	Values                                     map[string]any
	Root                                       *html.Node
	Assets                                     map[string]Asset
	Cover                                      *Asset
}

var wiki = regexp.MustCompile(`!\[\[([^\]\n]+)\]\]`)
var colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func renderArticle(req Request) (*Article, error) {
	if len(req.Document.Text) > 4<<20 {
		return nil, fmt.Errorf("文章超过 4 MiB，请拆分后导出")
	}
	source := strings.ReplaceAll(req.Document.Text, "\r\n", "\n")
	meta := map[string]any{}
	if strings.HasPrefix(source, "---\n") {
		if end := strings.Index(source[4:], "\n---"); end >= 0 {
			tail := source[4+end+4:]
			if tail == "" || strings.HasPrefix(tail, "\n") {
				if e := yaml.Unmarshal([]byte(source[4:4+end]), &meta); e != nil {
					return nil, fmt.Errorf("frontmatter 格式错误：请检查 YAML")
				}
				source = strings.TrimPrefix(tail, "\n")
			}
		}
	}
	var b bytes.Buffer
	md := goldmark.New(goldmark.WithExtensions(extension.GFM), goldmark.WithRendererOptions(gh.WithUnsafe()))
	if e := md.Convert([]byte(source), &b); e != nil {
		return nil, e
	}
	root, e := html.Parse(strings.NewReader("<html><body><section>" + b.String() + "</section></body></html>"))
	if e != nil {
		return nil, e
	}
	body := findTag(root, "body")
	clean(body)
	expandWiki(body)
	a := &Article{Root: body, Assets: map[string]Asset{}, Values: map[string]any{}}
	title := str(meta, "title")
	if title == "" {
		if h := findTag(body, "h1"); h != nil {
			title = nodeText(h)
		}
	}
	if title == "" {
		title = strings.TrimSuffix(path.Base(req.Document.Path), path.Ext(req.Document.Path))
	}
	defaults := map[string]string{"theme": "journal", "color": "", "fontSize": "16", "lineHeight": "1.8", "css": "", "title": title, "author": str(meta, "author"), "digest": str(meta, "description"), "cover": str(meta, "cover")}
	if str(meta, "summary") != "" {
		defaults["digest"] = str(meta, "summary")
	}
	for k, v := range defaults {
		if x, ok := req.Args[k]; ok {
			if s, ok := x.(string); ok {
				v = s
			}
		}
		a.Values[k] = v
	}
	a.Title = str(a.Values, "title")
	a.Author = str(a.Values, "author")
	a.Digest = str(a.Values, "digest")
	theme := str(a.Values, "theme")
	if theme != "journal" && theme != "minimal" && theme != "warm" {
		return nil, fmt.Errorf("未知主题")
	}
	accent := str(a.Values, "color")
	if accent == "" {
		accent = defaultAccent(theme)
	}
	if !colorPattern.MatchString(accent) {
		return nil, fmt.Errorf("主题色须为 #RRGGBB")
	}
	size, e := strconv.ParseFloat(str(a.Values, "fontSize"), 64)
	if e != nil || math.IsNaN(size) || math.IsInf(size, 0) || size < 12 || size > 24 {
		return nil, fmt.Errorf("字号须为 12–24")
	}
	lh, e := strconv.ParseFloat(str(a.Values, "lineHeight"), 64)
	if e != nil || math.IsNaN(lh) || math.IsInf(lh, 0) || lh < 1.2 || lh > 2.5 {
		return nil, fmt.Errorf("行距须为 1.2–2.5")
	}
	var first *Asset
	var imageErr error
	walk(body, func(n *html.Node) {
		if imageErr != nil || n.Type != html.ElementNode || n.Data != "img" {
			return
		}
		src := attr(n, "src")
		asset, err := loadAsset(req, src)
		if err != nil {
			imageErr = fmt.Errorf("图片 %q：%w", src, err)
			return
		}
		uri := "data:" + asset.MIME + ";base64," + base64.StdEncoding.EncodeToString(asset.Data)
		a.Assets[uri] = asset
		setAttr(n, "src", uri)
		if first == nil {
			x := asset
			first = &x
		}
	})
	if imageErr != nil {
		return nil, imageErr
	}
	cover := str(a.Values, "cover")
	if strings.HasPrefix(cover, "gradient:") {
		a.Warning = "渐变封面不是图片，已尝试使用正文首图。"
		cover = ""
	}
	if cover != "" {
		asset, err := loadAsset(req, cover)
		if err != nil {
			return nil, fmt.Errorf("封面：%w", err)
		}
		a.Cover = &asset
	} else {
		a.Cover = first
	}
	if a.Cover == nil {
		a.Warning += " 尚无封面图片：可预览/导出，保存公众号草稿前请设置封面。"
	}
	// Explicit metadata is rendered without mutating the snapshot or dropping a heading.
	header := &html.Node{Type: html.ElementNode, Data: "header"}
	h := &html.Node{Type: html.ElementNode, Data: "h1"}
	h.AppendChild(&html.Node{Type: html.TextNode, Data: a.Title})
	header.AppendChild(h)
	if original := findTag(body, "h1"); original != nil && nodeText(original) == a.Title {
		original.Parent.RemoveChild(original)
	}
	if a.Author != "" {
		p := &html.Node{Type: html.ElementNode, Data: "p"}
		p.AppendChild(&html.Node{Type: html.TextNode, Data: a.Author})
		header.AppendChild(p)
	}
	if a.Digest != "" {
		p := &html.Node{Type: html.ElementNode, Data: "blockquote"}
		p.AppendChild(&html.Node{Type: html.TextNode, Data: a.Digest})
		header.AppendChild(p)
	}
	body.InsertBefore(header, body.FirstChild)
	bg := "#ffffff"
	heading := "border-bottom:2px solid " + accent + ";padding-bottom:8px;"
	if theme == "warm" {
		bg = "#fff8ef"
		heading = "border-left:6px solid " + accent + ";padding-left:12px;"
	}
	if theme == "minimal" {
		heading = "font-weight:500;letter-spacing:1px;"
	}
	walk(body, func(n *html.Node) {
		if n.Type != html.ElementNode {
			return
		}
		s := ""
		switch n.Data {
		case "header", "section":
			s = fmt.Sprintf("font-size:%gpx;line-height:%g;color:#292929;background-color:%s;padding:16px;font-family:sans-serif;overflow-wrap:break-word;", size, lh, bg)
		case "h1", "h2", "h3", "h4", "h5", "h6":
			s = "color:" + accent + ";line-height:1.4;margin:24px 0 14px;" + heading
		case "p":
			s = "margin:16px 0;"
		case "blockquote":
			s = "border-left:4px solid " + accent + ";padding:12px 16px;background-color:#f3f3f3;margin:16px 0;"
		case "pre":
			s = "white-space:pre-wrap;overflow-wrap:anywhere;background-color:#f3f3f3;padding:14px;font-size:14px;"
		case "code":
			s = "font-family:monospace;background-color:#f3f3f3;"
		case "img":
			s = "max-width:100%;height:auto;display:block;margin:16px auto;"
		case "table":
			s = "border-collapse:collapse;width:100%;"
		case "th", "td":
			s = "border:1px solid #cccccc;padding:8px;"
		case "a":
			s = "color:" + accent + ";text-decoration:underline;"
		case "li":
			s = "margin:8px 0;"
		}
		if s != "" {
			setAttr(n, "style", s+attr(n, "style"))
		}
	})
	if err := inlineCSS(body, str(a.Values, "css")); err != nil {
		return nil, err
	}
	a.HTML = innerHTML(body)
	a.Text = plainText(body)
	return a, nil
}
func walk(n *html.Node, f func(*html.Node)) {
	f(n)
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		walk(c, f)
		c = next
	}
}
func findTag(n *html.Node, tag string) *html.Node {
	if n.Type == html.ElementNode && n.Data == tag {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if r := findTag(c, tag); r != nil {
			return r
		}
	}
	return nil
}
func attr(n *html.Node, k string) string {
	for _, a := range n.Attr {
		if a.Key == k {
			return a.Val
		}
	}
	return ""
}
func setAttr(n *html.Node, k, v string) {
	for i := range n.Attr {
		if n.Attr[i].Key == k {
			n.Attr[i].Val = v
			return
		}
	}
	n.Attr = append(n.Attr, html.Attribute{Key: k, Val: v})
}
func nodeText(n *html.Node) string {
	var b strings.Builder
	walk(n, func(x *html.Node) {
		if x.Type == html.TextNode {
			b.WriteString(x.Data)
		}
	})
	return b.String()
}
func innerHTML(n *html.Node) string {
	var b bytes.Buffer
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		_ = html.Render(&b, c)
	}
	return b.String()
}
func plainText(n *html.Node) string {
	var b strings.Builder
	var visit func(*html.Node)
	visit = func(x *html.Node) {
		if x.Type == html.ElementNode && x.Data == "table" {
			b.WriteString(tablePlainText(x))
			b.WriteByte('\n')
			return
		}
		if x.Type == html.TextNode {
			b.WriteString(x.Data)
		}
		if x.Data == "img" {
			b.WriteString("[图片：" + attr(x, "alt") + "]")
		}
		if x.Data == "li" {
			b.WriteString("• ")
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			visit(c)
		}
		switch x.Data {
		case "p", "h1", "h2", "h3", "h4", "h5", "h6", "li", "pre", "blockquote", "tr", "br", "header", "section", "div":
			b.WriteString("\n")
		case "td", "th":
			b.WriteString(" | ")
		}
	}
	visit(n)
	return strings.TrimSpace(b.String())
}
func tablePlainText(table *html.Node) string {
	var rows []string
	walk(table, func(row *html.Node) {
		if row.Type != html.ElementNode || row.Data != "tr" {
			return
		}
		var cells []string
		for cell := row.FirstChild; cell != nil; cell = cell.NextSibling {
			if cell.Type != html.ElementNode || (cell.Data != "td" && cell.Data != "th") {
				continue
			}
			value := strings.TrimSuffix(plainText(cell), " |")
			cells = append(cells, strings.Join(strings.Fields(value), " "))
		}
		if len(cells) > 0 {
			rows = append(rows, strings.Join(cells, " | "))
		}
	})
	return strings.Join(rows, "\n")
}
func safeURL(s string) bool {
	u, e := url.Parse(strings.TrimSpace(s))
	return e == nil && (u.Scheme == "" || u.Scheme == "https" || u.Scheme == "http" || u.Scheme == "mailto")
}
func clean(n *html.Node) {
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		if c.Type == html.CommentNode || c.Type == html.ElementNode && strings.Contains("|script|style|iframe|object|embed|link|meta|base|", "|"+c.Data+"|") {
			n.RemoveChild(c)
			c = next
			continue
		}
		if c.Type == html.ElementNode {
			var attrs []html.Attribute
			for _, a := range c.Attr {
				switch a.Key {
				case "src":
					if c.Data == "img" && (safeURL(a.Val) || strings.HasPrefix(a.Val, "data:image/")) {
						attrs = append(attrs, a)
					}
				case "href":
					if c.Data == "a" && safeURL(a.Val) {
						attrs = append(attrs, a)
					}
				case "alt", "title", "width", "height", "colspan", "rowspan", "class", "id":
					attrs = append(attrs, a)
				case "style":
					if v, e := safeDeclarations(a.Val); e == nil {
						a.Val = v
						attrs = append(attrs, a)
					}
				}
			}
			c.Attr = attrs
		}
		clean(c)
		c = next
	}
}

var allowedCSS = map[string]bool{}

func init() {
	for _, s := range strings.Fields("color background-color font-size font-family font-weight font-style line-height letter-spacing text-align text-decoration text-indent margin margin-top margin-bottom margin-left margin-right padding padding-top padding-bottom padding-left padding-right border border-left border-right border-top border-bottom border-color border-width border-style border-radius max-width width height white-space word-break overflow-wrap border-collapse") {
		allowedCSS[s] = true
	}
}
func safeDeclarations(s string) (string, error) {
	var b strings.Builder
	for _, d := range strings.Split(s, ";") {
		if strings.TrimSpace(d) == "" {
			continue
		}
		v := strings.SplitN(d, ":", 2)
		if len(v) != 2 {
			return "", fmt.Errorf("CSS 声明格式错误")
		}
		k := strings.ToLower(strings.TrimSpace(v[0]))
		value := strings.TrimSpace(v[1])
		low := strings.ToLower(value)
		if !allowedCSS[k] || strings.ContainsAny(low, "\\{}<>@") || strings.Contains(low, "url(") || strings.Contains(low, "expression") || strings.Contains(low, "/*") || strings.Contains(low, "!important") {
			return "", fmt.Errorf("不支持或不安全的 CSS 属性：%s", k)
		}
		b.WriteString(k + ":" + value + ";")
	}
	return b.String(), nil
}
func inlineCSS(root *html.Node, css string) error {
	for strings.TrimSpace(css) != "" {
		i := strings.Index(css, "{")
		j := strings.Index(css, "}")
		if i < 0 || j < i {
			return fmt.Errorf("CSS 必须使用 selector { property: value; }")
		}
		sel, e := cascadia.Compile(strings.TrimSpace(css[:i]))
		if e != nil {
			return fmt.Errorf("CSS 选择器无效")
		}
		decl, e := safeDeclarations(css[i+1 : j])
		if e != nil {
			return e
		}
		walk(root, func(n *html.Node) {
			if n.Type == html.ElementNode && sel.Match(n) {
				setAttr(n, "style", attr(n, "style")+decl)
			}
		})
		css = css[j+1:]
	}
	return nil
}
func loadAsset(req Request, src string) (Asset, error) {
	var b []byte
	var e error
	if strings.HasPrefix(src, "data:image/") {
		parts := strings.SplitN(src, ",", 2)
		if len(parts) != 2 || !strings.HasSuffix(parts[0], ";base64") {
			return Asset{}, fmt.Errorf("仅支持 base64 图片")
		}
		b, e = base64.StdEncoding.DecodeString(parts[1])
	} else if strings.HasPrefix(src, "https://") || strings.HasPrefix(src, "http://") {
		var rep hostReply
		rep, b, e = callHost(hostRequest{Op: "http.request", Method: "GET", URL: src}, nil)
		if e == nil && (rep.Status < 200 || rep.Status >= 300) {
			return Asset{}, fmt.Errorf("远程图片 HTTP %d", rep.Status)
		}
	} else {
		decoded, err := url.PathUnescape(src)
		if err != nil {
			return Asset{}, fmt.Errorf("图片路径编码错误")
		}
		if decoded == "" || strings.Contains(decoded, ":") || strings.Contains(decoded, "\\") {
			return Asset{}, fmt.Errorf("图片路径无效")
		}
		// Goldmark percent-encodes local image URLs; keep the original readable path.
		src = decoded
		candidates := []string{}
		if strings.HasPrefix(decoded, "/") {
			candidates = append(candidates, path.Clean(strings.TrimPrefix(decoded, "/")))
		} else {
			candidates = append(candidates, path.Join(path.Dir(req.Document.Path), decoded))
			if strings.HasPrefix(decoded, "assets/") {
				candidates = append(candidates, path.Clean(decoded))
			}
		}
		for _, p := range candidates {
			if p == ".." || strings.HasPrefix(p, "../") {
				return Asset{}, fmt.Errorf("图片不能越出空间")
			}
			_, b, e = callHost(hostRequest{Op: "space.read_file", SpaceID: req.ActiveSpace, Path: p}, nil)
			if e == nil {
				break
			}
		}
	}
	if e != nil {
		return Asset{}, e
	}
	if len(b) > 12<<20 {
		return Asset{}, fmt.Errorf("图片超过 12 MiB")
	}
	cfg, _, e := image.DecodeConfig(bytes.NewReader(b))
	if e != nil {
		return Asset{}, fmt.Errorf("图片格式不支持，仅支持 PNG/JPEG/GIF")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 24_000_000 {
		return Asset{}, fmt.Errorf("图片像素过大（最多 2400 万）")
	}
	return Asset{Source: src, MIME: http.DetectContentType(b), Data: b}, nil
}
