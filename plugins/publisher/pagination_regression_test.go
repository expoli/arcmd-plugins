//go:build !(wasip1 && wasm)

package main

import (
	"strings"
	"testing"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

func TestCardShortParagraphRemainsOnOnePage(t *testing.T) {
	normal, heading, err := fontFaces()
	if err != nil {
		t.Fatal(err)
	}
	defer normal.Close()
	defer heading.Close()
	first := strings.Repeat("甲", 450)
	second := strings.Repeat("短段落要完整", 10)
	pages, err := paginate([]cardBlock{{Text: first}, {Text: second}}, &Article{}, normal, heading)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) < 2 {
		t.Fatal("fixture did not cross a page boundary")
	}
	paragraphPages := map[int]bool{}
	var content strings.Builder
	for i, page := range pages {
		for _, line := range page {
			content.WriteString(line.Text)
			if strings.ContainsAny(line.Text, "短段落要完整") {
				paragraphPages[i] = true
			}
		}
	}
	if content.String() != first+second {
		t.Fatal("pagination changed the text")
	}
	if len(paragraphPages) != 1 {
		t.Fatalf("short paragraph split across %d pages", len(paragraphPages))
	}
}

func TestCardWrappedPunctuationStaysWithText(t *testing.T) {
	normal, heading, err := fontFaces()
	if err != nil {
		t.Fatal(err)
	}
	defer normal.Close()
	defer heading.Close()
	text := strings.Repeat("中文排版，应该保留标点。", 10)
	width := font.MeasureString(normal, "中文排版").Ceil()
	lines := wrapText(text, normal, width)
	if strings.Join(lines, "") != text {
		t.Fatal("wrapping dropped or reordered characters")
	}
	for _, line := range lines {
		first, _ := utf8.DecodeRuneInString(line)
		if strings.ContainsRune("，。！？；：、", first) {
			t.Fatalf("line begins with closing punctuation: %q", line)
		}
		if font.MeasureString(normal, line) > fixed.I(width) {
			t.Fatalf("line exceeds card width: %q", line)
		}
	}
}
