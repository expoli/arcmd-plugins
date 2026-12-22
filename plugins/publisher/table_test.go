//go:build !(wasip1 && wasm)

package main

import (
	"strings"
	"testing"
)

func TestTableRowsStayReadableInCardsAndCopy(t *testing.T) {
	a, err := renderArticle(testRequest("# 表格\n\n| 项目 | 结果 |\n| --- | --- |\n| 中文 | 可读 |\n| 代码 | 保留 |"))
	if err != nil {
		t.Fatal(err)
	}
	want := "项目 | 结果\n中文 | 可读\n代码 | 保留"
	if !strings.Contains(a.Text, want) {
		t.Fatalf("copy lost row structure: %q", a.Text)
	}
	found := false
	for _, block := range cardBlocks(a.Root) {
		if strings.HasPrefix(block.Text, "［表格") {
			found = true
			if block.Text != "［表格转为逐行文本，列以 | 分隔］\n"+want {
				t.Fatalf("card table contains layout whitespace or broken rows: %q", block.Text)
			}
		}
	}
	if !found {
		t.Fatal("table block missing")
	}
}
