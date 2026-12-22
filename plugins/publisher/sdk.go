package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
)

type Document struct {
	Path string `json:"path"`
	Text string `json:"text"`
}
type Request struct {
	Command     string         `json:"command"`
	Args        map[string]any `json:"args"`
	ActiveSpace string         `json:"activeSpace"`
	Document    *Document      `json:"document"`
}
type Response struct {
	Preview   *Preview   `json:"preview,omitempty"`
	Clipboard *Clipboard `json:"clipboard,omitempty"`
	Files     []File     `json:"files,omitempty"`
	Toast     string     `json:"toast,omitempty"`
	Status    string     `json:"status,omitempty"`
}
type Preview struct {
	Title          string         `json:"title"`
	HTML           string         `json:"html"`
	Text           string         `json:"text,omitempty"`
	Filename       string         `json:"filename,omitempty"`
	Fields         []SettingField `json:"fields,omitempty"`
	Values         map[string]any `json:"values,omitempty"`
	RefreshCommand string         `json:"refreshCommand,omitempty"`
	Actions        []Action       `json:"actions,omitempty"`
}
type Clipboard struct {
	HTML string `json:"html,omitempty"`
	Text string `json:"text,omitempty"`
}
type File struct {
	Name      string `json:"name"`
	MediaType string `json:"mediaType"`
	Data      []byte `json:"data"`
}
type Action struct {
	Title   string         `json:"title"`
	Command string         `json:"command"`
	Args    map[string]any `json:"args,omitempty"`
}
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}
type SettingField struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Type    string   `json:"type"`
	Options []Option `json:"options,omitempty"`
}
type hostRequest struct {
	Op         string            `json:"op"`
	Key        string            `json:"key,omitempty"`
	SpaceID    string            `json:"spaceId,omitempty"`
	Path       string            `json:"path,omitempty"`
	Method     string            `json:"method,omitempty"`
	URL        string            `json:"url,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
	NoRedirect bool              `json:"noRedirect,omitempty"`
}
type hostReply struct {
	OK     bool   `json:"ok"`
	Error  string `json:"error"`
	Code   string `json:"code"`
	Status int    `json:"status"`
	Value  string `json:"value"`
}

func callHost(r hostRequest, b []byte) (hostReply, []byte, error) {
	h, e := json.Marshal(r)
	if e != nil {
		return hostReply{}, nil, e
	}
	f := make([]byte, 4+len(h)+len(b))
	binary.BigEndian.PutUint32(f, uint32(len(h)))
	copy(f[4:], h)
	copy(f[4+len(h):], b)
	raw, e := exchangeHostFrame(f)
	if e != nil {
		return hostReply{}, nil, fmt.Errorf("宿主调用失败（%s），请检查权限或网络", r.Op)
	}
	if len(raw) < 4 {
		return hostReply{}, nil, fmt.Errorf("宿主响应不完整")
	}
	n := int(binary.BigEndian.Uint32(raw))
	if n > len(raw)-4 {
		return hostReply{}, nil, fmt.Errorf("宿主响应长度错误")
	}
	var rep hostReply
	if e = json.Unmarshal(raw[4:4+n], &rep); e != nil {
		return rep, nil, e
	}
	if !rep.OK {
		return rep, nil, fmt.Errorf("宿主拒绝 %s（%s），请检查授权", r.Op, rep.Code)
	}
	return rep, raw[4+n:], nil
}
func getState(k string, v any) error {
	_, b, e := callHost(hostRequest{Op: "state.get", Key: k}, nil)
	if e != nil {
		return e
	}
	if len(b) == 0 {
		return nil
	}
	return json.Unmarshal(b, v)
}
func putState(k string, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	_, _, e = callHost(hostRequest{Op: "state.set", Key: k}, b)
	return e
}
func secret(k string) (string, error) {
	r, _, e := callHost(hostRequest{Op: "secrets.get", Key: k}, nil)
	return r.Value, e
}
func fields() []SettingField {
	return []SettingField{
		{ID: "theme", Title: "主题", Type: "select", Options: []Option{{"journal", "纸上杂志"}, {"minimal", "极简蓝"}, {"warm", "暖色手记"}}},
		{ID: "color", Title: "主题色（#RRGGBB）", Type: "string"}, {ID: "fontSize", Title: "字号（12–24）", Type: "string"}, {ID: "lineHeight", Title: "行距（1.2–2.5）", Type: "string"}, {ID: "css", Title: "自定义 CSS（安全声明，支持标签/.class/#id/后代选择器）", Type: "textarea"}, {ID: "title", Title: "标题", Type: "string"}, {ID: "author", Title: "作者", Type: "string"}, {ID: "digest", Title: "摘要", Type: "textarea"}, {ID: "cover", Title: "封面图片路径", Type: "string"},
	}
}
func cardFields() []SettingField {
	var out []SettingField
	for _, f := range fields() {
		if f.ID != "fontSize" && f.ID != "lineHeight" && f.ID != "css" {
			out = append(out, f)
		}
	}
	return out
}
func str(m map[string]any, k string) string { s, _ := m[k].(string); return s }
