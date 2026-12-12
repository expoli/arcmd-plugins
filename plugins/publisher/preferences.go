package main

import "fmt"

const styleStateKey = "publisher-style-v1"

var styleKeys = []string{"theme", "color", "fontSize", "lineHeight", "css"}

func withSavedStyle(req Request) (Request, error) {
	var saved map[string]string
	if err := getState(styleStateKey, &saved); err != nil {
		return req, fmt.Errorf("读取发布样式失败：%w", err)
	}
	args := make(map[string]any, len(saved)+len(req.Args))
	for _, key := range styleKeys {
		if value, ok := saved[key]; ok {
			args[key] = value
		}
	}
	for key, value := range req.Args {
		args[key] = value
	}
	req.Args = args
	return req, nil
}

func saveStyle(values map[string]any) error {
	saved := make(map[string]string, len(styleKeys))
	for _, key := range styleKeys {
		saved[key] = str(values, key)
	}
	if err := putState(styleStateKey, saved); err != nil {
		return fmt.Errorf("保存默认样式失败：%w", err)
	}
	return nil
}

func defaultAccent(theme string) string {
	switch theme {
	case "minimal":
		return "#2864b4"
	case "warm":
		return "#b45d42"
	default:
		return "#315b48"
	}
}
