// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"slices"
	"testing"

	"crychic/internal/matrix/mxmodel"
)

func TestDiagnoseServer(t *testing.T) {
	t.Parallel()
	endpoints := []ServerEndpoint{
		{Path: "/_matrix/client/versions"},
		{Path: "/_matrix/client/v3/capabilities"},
		{Path: "/_matrix/client/unstable/org.matrix.msc4143/rtc/transports"},
	}
	healthyRTC := ServerRTC{
		Support:      mxmodel.RTCSupport{API: mxmodel.RTCStable, Delayed: mxmodel.DelayedSupport{API: mxmodel.DelayedStable}},
		Media:        []string{"wss://sfu"},
		MediaChecked: true,
	}
	type got struct {
		Cause    mxmodel.ServerFindingCause
		Endpoint int
	}
	tests := []struct {
		name string
		info ServerInfo
		want []got
	}{
		{
			name: "healthy",
			info: ServerInfo{Versions: &ServerVersions{SlidingSync: true}, Capabilities: &mxmodel.ServerCapabilityInfo{}, RTC: healthyRTC, Endpoints: endpoints},
		},
		{
			name: "unanswered parts prove nothing",
			info: ServerInfo{},
		},
		{
			name: "no calls and no sliding sync",
			info: ServerInfo{
				Versions:  &ServerVersions{},
				RTC:       ServerRTC{Support: mxmodel.RTCSupport{Missing: []mxmodel.RTCFeature{mxmodel.RTCFeatureMatrixRTC, mxmodel.RTCFeatureStickyEvents}}},
				Endpoints: endpoints,
			},
			want: []got{{mxmodel.CauseNoCallSignaling, 0}, {mxmodel.CauseNoSlidingSync, 0}},
		},
		{
			name: "missing call features, and delayed events degrade calls",
			info: ServerInfo{
				Versions:     &ServerVersions{SlidingSync: true},
				Capabilities: &mxmodel.ServerCapabilityInfo{},
				RTC: ServerRTC{
					Support:      mxmodel.RTCSupport{API: mxmodel.RTCUnstable, Missing: []mxmodel.RTCFeature{mxmodel.RTCFeatureStickyEvents}},
					MediaChecked: true,
				},
				Endpoints: endpoints,
			},
			want: []got{{mxmodel.CauseNoCallMedia, 2}, {mxmodel.CauseNoStickyEvents, 0}, {mxmodel.CauseNoDelayedEvents, 1}},
		},
		{
			name: "remote skips account-only checks",
			info: ServerInfo{
				Remote:   true,
				Versions: &ServerVersions{SlidingSync: true},
				RTC:      ServerRTC{Support: mxmodel.RTCSupport{API: mxmodel.RTCStable}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotList []got
			for _, f := range DiagnoseServer(&tt.info) {
				gotList = append(gotList, got{f.Cause, f.Endpoint})
			}
			if !slices.Equal(gotList, tt.want) {
				t.Fatalf("got %v, want %v", gotList, tt.want)
			}
		})
	}
}
