// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, you can obtain one at http://mozilla.org/MPL/2.0/.

package hicli

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
)

func TestSendDoesNotStopTyping(t *testing.T) {
	ts := newSendTestServer(t)
	synctest.Test(t, func(t *testing.T) {
		server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.Contains(r.URL.Path, "/send/") {
				t.Errorf("unexpected request during send: %s", r.URL.Path)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"event_id":"$sent"}`))
		}))
		ts.client.Client.Client = server.Client()
		evt := ts.send(t)
		if sc := ts.waitComplete(t, evt.TransactionID); sc.Error != nil || sc.Event.ID != "$sent" {
			t.Fatalf("send = %s, %v", sc.Event.ID, sc.Error)
		}
		synctest.Wait()
	})
}
