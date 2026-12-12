package main

import (
	"golang.org/x/net/html"
	"path"
	"strconv"
	"strings"
)

// Expand only rendered prose, never fenced, indented, inline or raw HTML code.
func expandWiki(n *html.Node) {
	if n.Type == html.ElementNode && (n.Data == "code" || n.Data == "pre") {
		return
	}
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		if c.Type == html.TextNode {
			matches := wiki.FindAllStringIndex(c.Data, -1)
			pos := 0
			for _, m := range matches {
				if m[0] > pos {
					n.InsertBefore(&html.Node{Type: html.TextNode, Data: c.Data[pos:m[0]]}, c)
				}
				parts := strings.SplitN(c.Data[m[0]+3:m[1]-2], "|", 2)
				img := &html.Node{Type: html.ElementNode, Data: "img"}
				setAttr(img, "src", parts[0])
				setAttr(img, "alt", path.Base(parts[0]))
				if len(parts) > 1 {
					if width, err := strconv.Atoi(parts[1]); err == nil && width > 0 && width <= 4096 {
						setAttr(img, "width", parts[1])
					}
				}
				n.InsertBefore(img, c)
				pos = m[1]
			}
			if len(matches) > 0 {
				if pos < len(c.Data) {
					n.InsertBefore(&html.Node{Type: html.TextNode, Data: c.Data[pos:]}, c)
				}
				n.RemoveChild(c)
			}
		} else {
			expandWiki(c)
		}
		c = next
	}
}
