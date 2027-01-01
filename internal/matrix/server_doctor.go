// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"slices"
	"strings"

	"crychic/internal/matrix/calls"
	"crychic/internal/matrix/mxmodel"
)

// DiagnoseServer lists what info shows will be missing or unreliable,
// unavailable features first. A part the server did not answer yields no
// finding, since its absence proves nothing.
func DiagnoseServer(info *ServerInfo) []mxmodel.ServerFinding {
	if info == nil {
		return nil
	}
	versionsEP := info.endpointIndex("/versions")
	var out []mxmodel.ServerFinding
	add := func(f mxmodel.ServerFeature, s mxmodel.ServerFindingSeverity, c mxmodel.ServerFindingCause, ep int) {
		out = append(out, mxmodel.ServerFinding{Feature: f, Severity: s, Cause: c, Endpoint: ep})
	}
	if info.Versions != nil {
		rtc := info.RTC.Support
		if rtc.API == calls.RTCUnsupported {
			add(mxmodel.ServerFeatureCalls, mxmodel.ServerFindingUnavailable, mxmodel.CauseNoCallSignaling, versionsEP)
		} else {
			if !info.Remote && info.RTC.MediaChecked && len(info.RTC.Media) == 0 {
				add(mxmodel.ServerFeatureCalls, mxmodel.ServerFindingUnavailable, mxmodel.CauseNoCallMedia, info.endpointIndex("/transports"))
			}
			if slices.Contains(rtc.Missing, calls.RTCFeatureStickyEvents) {
				add(mxmodel.ServerFeatureCalls, mxmodel.ServerFindingUnavailable, mxmodel.CauseNoStickyEvents, versionsEP)
			}
			if !info.Remote && info.Capabilities != nil && !rtc.Delayed.Available() {
				add(mxmodel.ServerFeatureCalls, mxmodel.ServerFindingDegraded, mxmodel.CauseNoDelayedEvents, info.endpointIndex("/capabilities"))
			}
		}
		if !info.Versions.SlidingSync {
			add(mxmodel.ServerFeatureSync, mxmodel.ServerFindingDegraded, mxmodel.CauseNoSlidingSync, versionsEP)
		}
	}
	slices.SortStableFunc(out, func(a, b mxmodel.ServerFinding) int { return int(a.Severity) - int(b.Severity) })
	return out
}

func (info *ServerInfo) endpointIndex(suffix string) int {
	return slices.IndexFunc(info.Endpoints, func(e ServerEndpoint) bool { return strings.HasSuffix(e.Path, suffix) })
}
