package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
)

func main() {
	var req Request
	b, err := io.ReadAll(io.LimitReader(os.Stdin, 16<<20))
	if err == nil {
		err = json.Unmarshal(b, &req)
	}
	var resp Response
	if err == nil {
		resp, err = handleRequest(req)
	}
	if err != nil {
		resp = Response{Toast: err.Error(), Status: err.Error()}
	}
	if err := json.NewEncoder(os.Stdout).Encode(resp); err != nil {
		fmt.Fprintln(os.Stderr, "响应编码失败")
		os.Exit(1)
	}
}

func handleRequest(req Request) (Response, error) {
	if req.Document == nil {
		return Response{}, fmt.Errorf("请打开文章，并授权读取当前文档")
	}
	rememberStyle := req.Command == "preview" && len(req.Args) > 0
	var err error
	req, err = withSavedStyle(req)
	if err != nil {
		return Response{}, err
	}
	a, err := renderArticle(req)
	if err != nil {
		return Response{}, err
	}
	switch req.Command {
	case "preview", "":
		if rememberStyle {
			if err := saveStyle(a.Values); err != nil {
				return Response{}, err
			}
		}
		return Response{Preview: &Preview{Title: a.Title, HTML: a.HTML, Text: a.Text, Filename: "article.html", Fields: fields(), Values: a.Values, RefreshCommand: "preview", Actions: []Action{{Title: "复制排版", Command: "copy"}, {Title: "保存公众号草稿", Command: "save-draft"}, {Title: "小红书分页预览", Command: "preview-cards"}, {Title: "导出小红书 PNG ZIP", Command: "export-png"}}}, Status: a.Warning}, nil
	case "copy":
		return Response{Clipboard: &Clipboard{HTML: a.HTML, Text: a.Text}, Toast: "已复制排版"}, nil
	case "save-draft":
		return saveDraft(req, a)
	case "preview-cards":
		return cards(a, true)
	case "export-png":
		return exportCards(a)
	default:
		return Response{}, fmt.Errorf("未知发布助手命令")
	}
}
