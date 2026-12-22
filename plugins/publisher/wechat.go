package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net/textproto"
	"net/url"
	"path"
	"strings"
	"time"
	"unicode/utf8"
)

type tokenCache struct {
	Token   string `json:"token"`
	Expires int64  `json:"expires"`
}
type draftState struct {
	MediaID string `json:"media_id,omitempty"`
	Pending bool   `json:"pending"`
}
type apiError struct{ Code int }

func (e *apiError) Error() string {
	hint := "请在公众号后台检查接口权限及参数"
	switch e.Code {
	case 40001, 40014, 42001:
		hint = "access_token 无效或过期，请再次点击保存"
	case 40125, 40013:
		hint = "请检查 AppID / AppSecret"
	case 48001, 48002, 50001:
		hint = "公众号未获该接口权限"
	case 40164:
		hint = "请在公众号后台配置出口 IP 白名单"
	case 45009:
		hint = "接口调用超限，请稍后再试"
	}
	return fmt.Sprintf("公众号接口错误 %d：%s", e.Code, hint)
}
func apiRequest(method, endpoint, token, contentType string, body []byte) (map[string]any, error) {
	rawURL := "https://api.weixin.qq.com/cgi-bin/" + endpoint
	if token != "" {
		sep := "?"
		if strings.Contains(endpoint, "?") {
			sep = "&"
		}
		rawURL += sep + "access_token=" + url.QueryEscape(token)
	}
	rep, b, e := callHost(hostRequest{Op: "http.request", Method: method, URL: rawURL, Headers: map[string]string{"Content-Type": contentType}, NoRedirect: true}, body)
	if e != nil {
		return nil, fmt.Errorf("公众号网络请求未确认完成，请检查网络及权限")
	}
	if rep.Status < 200 || rep.Status >= 300 {
		return nil, fmt.Errorf("公众号 HTTP %d，请检查网络及服务状态", rep.Status)
	}
	var result map[string]any
	if json.Unmarshal(b, &result) != nil {
		return nil, fmt.Errorf("公众号响应无法解析，结果未确认")
	}
	if code, _ := result["errcode"].(float64); code != 0 {
		return nil, &apiError{Code: int(code)}
	}
	return result, nil
}
func tokenFor(appID, appSecret string) (string, string, error) {
	h := sha256.Sum256([]byte(appID))
	key := "wechat-token-" + hex.EncodeToString(h[:12])
	var cache tokenCache
	if e := getState(key, &cache); e != nil {
		return "", key, e
	}
	if cache.Token != "" && cache.Expires > time.Now().Unix()+120 {
		return cache.Token, key, nil
	}
	// Stable token endpoint keeps credentials out of URL and avoids forced refresh.
	b, _ := json.Marshal(map[string]any{"grant_type": "client_credential", "appid": appID, "secret": appSecret, "force_refresh": false})
	result, e := apiRequest("POST", "stable_token", "", "application/json", b)
	if e != nil {
		return "", key, e
	}
	token := str(result, "access_token")
	expires, _ := result["expires_in"].(float64)
	if token == "" || expires <= 120 {
		return "", key, fmt.Errorf("公众号未返回有效 token")
	}
	cache = tokenCache{Token: token, Expires: time.Now().Unix() + int64(expires)}
	if e = putState(key, cache); e != nil {
		return "", key, e
	}
	return token, key, nil
}
func uploadAsset(asset Asset, token string, cover bool) (string, error) {
	if asset.MIME == "image/gif" && !cover {
		im, _, err := image.Decode(bytes.NewReader(asset.Data))
		if err != nil {
			return "", err
		}
		var converted bytes.Buffer
		if err = png.Encode(&converted, im); err != nil {
			return "", err
		}
		asset.Data = converted.Bytes()
		asset.MIME = "image/png"
	}
	limit := 1 << 20
	if cover {
		limit = 10 << 20
	}
	if len(asset.Data) > limit {
		return "", fmt.Errorf("公众号图片超过接口限制（%d MiB）", limit>>20)
	}
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	ext := map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif"}[asset.MIME]
	if ext == "" {
		return "", fmt.Errorf("公众号图片仅支持 PNG/JPEG/GIF")
	}
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="media"; filename="image`+ext+`"`)
	h.Set("Content-Type", asset.MIME)
	part, e := w.CreatePart(h)
	if e != nil {
		return "", e
	}
	if _, e = part.Write(asset.Data); e != nil {
		return "", e
	}
	if e = w.Close(); e != nil {
		return "", e
	}
	endpoint := "media/uploadimg"
	field := "url"
	if cover {
		endpoint = "material/add_material?type=image"
		field = "media_id"
	}
	r, e := apiRequest("POST", endpoint, token, w.FormDataContentType(), b.Bytes())
	if e != nil {
		return "", e
	}
	value := str(r, field)
	if value == "" {
		return "", fmt.Errorf("公众号图片接口缺少 %s", field)
	}
	if !cover && (!strings.HasPrefix(value, "https://") && !strings.HasPrefix(value, "http://")) {
		return "", fmt.Errorf("公众号返回无效图片地址")
	}
	return value, nil
}
func saveDraft(req Request, a *Article) (Response, error) {
	if strings.TrimSpace(a.Title) == "" || utf8.RuneCountInString(a.Title) > 32 {
		return Response{}, fmt.Errorf("公众号标题须为 1–32 个字符")
	}
	if utf8.RuneCountInString(a.Author) > 16 {
		return Response{}, fmt.Errorf("公众号作者最多 16 个字符")
	}
	if utf8.RuneCountInString(a.Digest) > 128 {
		return Response{}, fmt.Errorf("公众号摘要最多 128 个字符")
	}
	if a.Cover == nil {
		return Response{}, fmt.Errorf("保存草稿需要封面图片，请设置封面路径或在正文插入图片")
	}
	if strings.TrimSpace(req.ActiveSpace) == "" || strings.TrimSpace(req.Document.Path) == "" {
		return Response{}, fmt.Errorf("缺少空间或文档路径，无法安全关联草稿")
	}
	appID, e := secret("appId")
	if e != nil {
		return Response{}, e
	}
	appSecret, e := secret("appSecret")
	if e != nil {
		return Response{}, e
	}
	if appID == "" || appSecret == "" {
		return Response{}, fmt.Errorf("请在插件设置中填写公众号 AppID 和 AppSecret")
	}
	h := sha256.Sum256([]byte(appID + "\x00" + req.ActiveSpace + "\x00" + path.Clean(req.Document.Path)))
	key := "draft-" + hex.EncodeToString(h[:])
	var state draftState
	if e = getState(key, &state); e != nil {
		return Response{}, e
	}
	if state.Pending {
		return Response{}, fmt.Errorf("上次草稿请求结果不确定，已阻止重复提交。请先在公众号后台核实，再按 README 恢复状态；不要直接重复新增")
	}
	token, tokenKey, e := tokenFor(appID, appSecret)
	if e != nil {
		return Response{}, e
	}
	fail := func(err error) (Response, error) {
		if ae, ok := err.(*apiError); ok && (ae.Code == 40001 || ae.Code == 40014 || ae.Code == 42001) {
			if clearErr := putState(tokenKey, tokenCache{}); clearErr != nil {
				return Response{}, fmt.Errorf("token 无效且缓存清除失败，请检查宿主状态存储权限")
			}
		}
		return Response{}, err
	}
	content := a.HTML
	for uri, asset := range a.Assets {
		remote, err := uploadAsset(asset, token, false)
		if err != nil {
			return fail(err)
		}
		content = strings.ReplaceAll(content, uri, strings.ReplaceAll(remote, "&", "&amp;"))
	}
	if len(content) > 20000 {
		return Response{}, fmt.Errorf("公众号正文 HTML 超过 20000 字节")
	}
	thumb, e := uploadAsset(*a.Cover, token, true)
	if e != nil {
		return fail(e)
	}
	article := map[string]any{"title": a.Title, "author": a.Author, "digest": a.Digest, "content": content, "thumb_media_id": thumb, "need_open_comment": 0, "only_fans_can_comment": 0}
	endpoint := "draft/add"
	payload := map[string]any{"articles": []any{article}}
	if state.MediaID != "" {
		endpoint = "draft/update"
		payload = map[string]any{"media_id": state.MediaID, "index": 0, "articles": article}
	}
	b, e := json.Marshal(payload)
	if e != nil {
		return Response{}, e
	}
	// Persist intent BEFORE the non-idempotent request. No automatic retries.
	state.Pending = true
	if e = putState(key, state); e != nil {
		return Response{}, e
	}
	result, e := apiRequest("POST", endpoint, token, "application/json", b)
	if e != nil {
		if _, confirmed := e.(*apiError); confirmed {
			state.Pending = false
			if err := putState(key, state); err != nil {
				return Response{}, fmt.Errorf("接口拒绝请求，但状态恢复失败，请检查状态存储")
			}
			return fail(e)
		}
		return Response{}, fmt.Errorf("草稿提交结果不确定，已锁定重复提交。请在公众号后台核实（未自动重试）")
	}
	if state.MediaID == "" {
		state.MediaID = str(result, "media_id")
		if state.MediaID == "" {
			return Response{}, fmt.Errorf("草稿响应缺少 media_id，已锁定重复新增，请到公众号后台核实")
		}
	}
	state.Pending = false
	if e = putState(key, state); e != nil {
		return Response{}, fmt.Errorf("公众号已接受草稿，但本地状态保存失败；已保留提交锁，请核实后台，media_id=%s", state.MediaID)
	}
	return Response{Toast: "公众号草稿已保存（未发表）", Status: "media_id: " + state.MediaID}, nil
}
