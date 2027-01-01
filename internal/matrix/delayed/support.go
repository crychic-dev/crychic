// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package delayed

import (
	"encoding/json/v2"
	"time"

	"maunium.net/go/mautrix"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/msc"
)

type capabilityLimits struct {
	MaxDelayMS   *int64 `json:"max_delay_ms"`
	MaxScheduled *int64 `json:"max_scheduled"`
}

// ParseSupport picks the MSC4140 dialect from the capability
// (stable name first) and the /versions flags. Per MSC4140 an absent
// capability, or a zero or missing limit, means the feature is off; only a
// server that advertises the bare unstable flag without any capability is
// taken to speak the pre-acceptance draft.
func ParseSupport(custom map[string]any, versions *mautrix.RespVersions) mxmodel.DelayedSupport {
	api := mxmodel.DelayedStable
	raw, ok := custom[msc.DelayedEventsCapability.Stable]
	if !ok {
		raw, ok = custom[msc.DelayedEventsCapability.Unstable]
		if !versions.Supports(msc.DelayedEventsStableFeature) {
			api = mxmodel.DelayedUnstable
		}
	}
	if !ok {
		if versions.Supports(msc.DelayedEventsFeature) && !versions.Supports(msc.DelayedEventsStableFeature) {
			return mxmodel.DelayedSupport{API: mxmodel.DelayedLegacy}
		}
		return mxmodel.DelayedSupport{}
	}
	var limits capabilityLimits
	data, err := json.Marshal(raw)
	if err != nil || json.Unmarshal(data, &limits) != nil {
		return mxmodel.DelayedSupport{}
	}
	if limits.MaxDelayMS == nil || limits.MaxScheduled == nil || *limits.MaxDelayMS <= 0 || *limits.MaxScheduled <= 0 {
		return mxmodel.DelayedSupport{}
	}
	return mxmodel.DelayedSupport{
		API:          api,
		MaxDelay:     time.Duration(*limits.MaxDelayMS) * time.Millisecond,
		MaxScheduled: int(*limits.MaxScheduled),
	}
}
