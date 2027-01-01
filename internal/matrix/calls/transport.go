// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package calls

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"maunium.net/go/mautrix"

	"crychic/internal/hicli"
	"crychic/internal/hicli/jsoncmd"
	"crychic/internal/matrix/mxerr"
	"crychic/internal/matrix/rtcwire"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/msc"
)

// ParseRTCSupport reads calling support from /versions and the delayed events
// support. Calls need no delayed events, which only make a crashed device
// leave sooner.
func ParseRTCSupport(versions *mautrix.RespVersions, support mxmodel.DelayedSupport) mxmodel.RTCSupport {
	out := mxmodel.RTCSupport{Delayed: support}
	switch {
	case versions.Supports(msc.MatrixRTCStableFeature):
		out.API = mxmodel.RTCStable
	case versions.Supports(msc.MatrixRTCFeature):
		out.API = mxmodel.RTCUnstable
	default:
		out.Missing = append(out.Missing, mxmodel.RTCFeatureMatrixRTC)
	}
	if !versions.Supports(msc.StickyEventsFeature) {
		out.Missing = append(out.Missing, mxmodel.RTCFeatureStickyEvents)
	}
	return out
}

// RTCSupport returns the homeserver's MatrixRTC support for the account.
func (s *Calls) RTCSupport() mxmodel.RTCSupport {
	delayedEvents := s.host.DelayedEvents()
	var versions *mautrix.RespVersions
	if s.client() != nil && s.client().Client != nil {
		versions = s.client().Client.SpecVersions
	}
	return ParseRTCSupport(versions, delayedEvents)
}

// ErrRTCUnsupported means the homeserver lacks a feature calls need.
var ErrRTCUnsupported = errors.New("this homeserver does not support calls")

// ErrNoRTCTransport means the homeserver offers no SFU to publish on.
var ErrNoRTCTransport = errors.New("this homeserver does not offer a call server")

// LiveKitURLs lists the WebSocket URLs of the m.livekit transports.
func LiveKitURLs(transports []jsoncmd.RTCTransport) []string {
	var out []string
	for _, t := range transports {
		if t.Type == rtcwire.LiveKit && (validURL(t.URL, "wss") || validURL(t.URL, "ws")) && !slices.Contains(out, t.URL) {
			out = append(out, t.URL)
		}
	}
	return out
}

func validURL(raw, scheme string) bool {
	u, err := url.Parse(raw)
	return err == nil && u != nil && u.Scheme == scheme && u.Hostname() != "" && u.User == nil && !strings.ContainsAny(raw, "?#\\")
}

// RTCTransports returns the LiveKit SFU URLs the homeserver offers.
func (s *Calls) RTCTransports(ctx context.Context) ([]string, error) {
	if s.client() == nil || s.client().API == nil {
		return nil, mxerr.ErrClientUnavailable
	}
	resp, err := s.client().API.GetRTCTransports(ctx)
	switch {
	case errors.Is(err, hicli.ErrMatrixRTCUnsupported):
		return nil, ErrRTCUnsupported
	case errors.Is(err, mautrix.MUnrecognized) || mxerr.IsHTTPStatus(err, http.StatusNotFound):
		return nil, ErrNoRTCTransport
	case err != nil:
		return nil, err
	}
	urls := LiveKitURLs(resp.Transports)
	if len(urls) == 0 {
		return nil, ErrNoRTCTransport
	}
	return urls, nil
}

// LiveKitToken returns a LiveKit JWT for the SFU at req.URL.
func (s *Calls) LiveKitToken(ctx context.Context, req *mautrix.ReqRTCLivekitGetToken) (string, error) {
	if s.client() == nil || s.client().API == nil {
		return "", mxerr.ErrClientUnavailable
	}
	resp, err := s.client().API.RTCLivekitGetToken(ctx, req)
	if errors.Is(err, hicli.ErrMatrixRTCUnsupported) {
		return "", ErrRTCUnsupported
	} else if err != nil {
		return "", err
	}
	if resp.JWT == "" {
		return "", errors.New("homeserver returned no call token")
	}
	return resp.JWT, nil
}
