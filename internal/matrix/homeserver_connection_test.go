// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/rs/zerolog"
	"maunium.net/go/mautrix"

	"crychic/internal/config"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
)

func TestHomeserverConnectionObservesMatrixTLS(t *testing.T) {
	t.Parallel()
	const versionsPath = "/_matrix/client/versions"
	for _, test := range []struct {
		name     string
		server   func(http.Handler) *httptest.Server
		trusted  bool
		redirect bool
		want     mxmodel.HomeserverTLSStatus
	}{
		{"TLS", httptest.NewTLSServer, true, false, mxmodel.HomeserverTLSVerified},
		{"certificate error", httptest.NewTLSServer, false, false, mxmodel.HomeserverTLSCertificateError},
		{"HTTP", httptest.NewServer, false, false, mxmodel.HomeserverPlainHTTP},
		{"cross-origin redirect", httptest.NewTLSServer, true, true, mxmodel.HomeserverTLSUnconfirmed},
	} {
		t.Run(test.name, func(t *testing.T) {
			versions := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"versions":["v1.11"]}`)
			})
			var handler http.Handler = versions
			if test.redirect {
				target := httptest.NewServer(versions)
				t.Cleanup(target.Close)
				handler = http.RedirectHandler(target.URL+versionsPath, http.StatusFound)
			}
			server := test.server(handler)
			t.Cleanup(server.Close)
			service, err := NewService(config.Dirs{Data: t.TempDir()}, zerolog.Nop(), state.NewStore(), nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(service.Stop)
			address := server.URL
			if test.trusted {
				service.client.Client.Client = server.Client()
			}
			service.client.Client.HomeserverURL, err = url.Parse(address)
			if err != nil {
				t.Fatal(err)
			}
			if test.want != mxmodel.HomeserverPlainHTTP && service.Conn().HomeserverConnectionStatus(address) != mxmodel.HomeserverTLSUnconfirmed {
				t.Fatal("HTTPS reported as confirmed without a request")
			}
			_, err = service.client.Client.Versions(mautrix.WithMaxRetries(context.Background(), 0))
			if (err != nil) != (test.want == mxmodel.HomeserverTLSCertificateError) {
				t.Fatalf("versions request: %v", err)
			}
			if got := service.Conn().HomeserverConnectionStatus(address); got != test.want {
				t.Fatalf("connection status = %v, want %v", got, test.want)
			}
			if got := service.Conn().HomeserverConnectionStatus("https://other.example.org"); got != mxmodel.HomeserverTLSUnconfirmed {
				t.Fatalf("other homeserver status = %v, want unconfirmed", got)
			}
		})
	}
}
