//go:build !(wasip1 && wasm)

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"io"
	"mime"
	"mime/multipart"
	"strings"
	"testing"
)

func TestDraftStateMachine(t *testing.T) {
	for _, scenario := range []string{"success", "timeout", "token-error"} {
		t.Run(scenario, func(t *testing.T) {
			states := map[string][]byte{}
			var endpoints []string
			adds, updates, tokens := 0, 0, 0
			mockHost(t, func(r hostRequest, b []byte) (hostReply, []byte, error) {
				rep := hostReply{OK: true, Status: 200}
				switch r.Op {
				case "secrets.get":
					rep.Value = "secret-" + r.Key
					return rep, nil, nil
				case "state.get":
					return rep, states[r.Key], nil
				case "state.set":
					states[r.Key] = bytes.Clone(b)
					return rep, nil, nil
				case "http.request":
					if !r.NoRedirect {
						t.Fatal("API redirects must be disabled")
					}
					endpoints = append(endpoints, r.URL)
					switch {
					case strings.Contains(r.URL, "stable_token"):
						tokens++
						if strings.Contains(r.URL, "secret-") {
							t.Fatal("credentials in URL")
						}
						return rep, []byte(`{"access_token":"private-token","expires_in":7200}`), nil
					case strings.Contains(r.URL, "material/add_material"):
						return rep, []byte(`{"media_id":"cover-id"}`), nil
					case strings.Contains(r.URL, "draft/add"), strings.Contains(r.URL, "draft/update"):
						var payload map[string]any
						if err := json.Unmarshal(b, &payload); err != nil {
							t.Fatal(err)
						}
						locked := false
						for key, v := range states {
							if strings.HasPrefix(key, "draft-") {
								var s draftState
								_ = json.Unmarshal(v, &s)
								locked = s.Pending
							}
						}
						if !locked {
							t.Fatal("intent not persisted before submission")
						}
						if strings.Contains(r.URL, "draft/add") {
							adds++
							if _, ok := payload["articles"].([]any); !ok {
								t.Fatal("add payload is not array")
							}
						} else {
							updates++
							if payload["media_id"] != "draft-id" || payload["index"] != float64(0) {
								t.Fatalf("bad update: %v", payload)
							}
							if _, ok := payload["articles"].(map[string]any); !ok {
								t.Fatal("update payload is not object")
							}
						}
						if scenario == "timeout" {
							return rep, nil, fmt.Errorf("timeout private-token secret-appSecret")
						}
						if scenario == "token-error" {
							return rep, []byte(`{"errcode":42001,"errmsg":"private-token secret-appSecret"}`), nil
						}
						return rep, []byte(`{"media_id":"draft-id","errcode":0}`), nil
					}
				}
				t.Fatalf("unexpected call: %+v", r)
				return rep, nil, nil
			})
			req := testRequest("# 标题\n正文")
			a, err := renderArticle(req)
			if err != nil {
				t.Fatal(err)
			}
			a.Cover = &Asset{MIME: "image/png", Data: testPNG(t)}
			first, err := saveDraft(req, a)
			if scenario == "success" {
				if err != nil || !strings.Contains(first.Status, "draft-id") {
					t.Fatalf("add: %v %+v", err, first)
				}
				if _, err = saveDraft(req, a); err != nil {
					t.Fatal(err)
				}
				if adds != 1 || updates != 1 || tokens != 1 {
					t.Fatalf("calls add=%d update=%d token=%d", adds, updates, tokens)
				}
			} else {
				if err == nil {
					t.Fatal("expected failure")
				}
				if strings.Contains(err.Error(), "private-token") || strings.Contains(err.Error(), "secret-appSecret") {
					t.Fatal("secret leaked")
				}
				before := len(endpoints)
				_, retryErr := saveDraft(req, a)
				if retryErr == nil {
					t.Fatal("expected second failure")
				}
				if scenario == "timeout" && (len(endpoints) != before || adds != 1) {
					t.Fatal("uncertain request retried")
				}
				if scenario == "token-error" && (tokens != 2 || adds != 2) {
					t.Fatal("confirmed token error did not clear cache/unlock")
				}
			}
		})
	}
}
func TestBodyGIFConvertedToPNG(t *testing.T) {
	im := image.NewPaletted(image.Rect(0, 0, 2, 2), color.Palette{color.Black, color.White})
	var data bytes.Buffer
	if err := gif.Encode(&data, im, nil); err != nil {
		t.Fatal(err)
	}
	mockHost(t, func(r hostRequest, b []byte) (hostReply, []byte, error) {
		if !strings.Contains(r.URL, "media/uploadimg") {
			t.Fatal(r.URL)
		}
		_, params, err := mime.ParseMediaType(r.Headers["Content-Type"])
		if err != nil {
			t.Fatal(err)
		}
		part, err := multipart.NewReader(bytes.NewReader(b), params["boundary"]).NextPart()
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(part)
		if err != nil {
			t.Fatal(err)
		}
		if part.Header.Get("Content-Type") != "image/png" || part.FileName() != "image.png" {
			t.Fatal("GIF not converted")
		}
		if _, err = png.Decode(bytes.NewReader(raw)); err != nil {
			t.Fatal(err)
		}
		return hostReply{OK: true, Status: 200}, []byte(`{"url":"https://example.com/upload.png"}`), nil
	})
	if _, err := uploadAsset(Asset{MIME: "image/gif", Data: data.Bytes()}, "token", false); err != nil {
		t.Fatal(err)
	}
}
