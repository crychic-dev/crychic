// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path"
	"testing"
)

func TestPersonalImageCollectionWritesOnlyActiveAccountData(t *testing.T) {
	for _, profile := range []string{"stable", "legacy", "new"} {
		t.Run(profile, func(t *testing.T) {
			data := map[string]string{}
			typ := accountDataUserEmotes.Type
			if profile == "stable" {
				typ = accountDataImagePack.Type
				data[accountDataUserEmotes.Type] = `{"images":{"old":{"url":"mxc://example.org/old"}}}`
			}
			if profile != "new" {
				data[typ] = `{"images":{},"extension":123}`
			}
			puts := 0
			service := newHicliTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				key := path.Base(r.URL.Path)
				if key != accountDataImagePack.Type && key != accountDataUserEmotes.Type {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
					w.WriteHeader(400)
					return
				}
				switch r.Method {
				case http.MethodGet:
					if value, ok := data[key]; ok {
						io.WriteString(w, value)
						return
					}
					w.WriteHeader(404)
					io.WriteString(w, `{"errcode":"M_NOT_FOUND"}`)
				case http.MethodPut:
					if key != typ {
						t.Errorf("wrote %s; want %s", key, typ)
					}
					body, err := io.ReadAll(r.Body)
					if err != nil {
						t.Error(err)
					}
					puts++
					data[key] = string(body)
					io.WriteString(w, `{}`)
				default:
					t.Errorf("unexpected method %s", r.Method)
					w.WriteHeader(400)
				}
			}))
			ctx := t.Context()
			if err := service.SavePersonalImage(ctx, "cat", "mxc://example.org/cat", true, map[string]any{"is_animated": true}, "Cat"); err != nil {
				t.Fatal(err)
			}
			if err := service.SavePersonalImage(ctx, "cat", "mxc://example.org/other", true, nil, ""); !errors.Is(err, ErrImagePackShortcodeTaken) {
				t.Fatalf("duplicate: %v", err)
			}
			if err := service.RemovePersonalImage(ctx, "cat"); err != nil {
				t.Fatal(err)
			}
			if puts != 2 {
				t.Fatalf("writes=%d", puts)
			}
			var saved map[string]json.RawMessage
			if err := json.Unmarshal([]byte(data[typ]), &saved); err != nil {
				t.Fatal(err)
			}
			if string(saved["images"]) != "{}" || (profile != "new" && string(saved["extension"]) != "123") {
				t.Fatal(data[typ])
			}
		})
	}
}
