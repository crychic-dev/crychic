// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package delayed

import (
	"encoding/json/v2"
	"testing"
	"time"

	"maunium.net/go/mautrix"

	"crychic/internal/matrix/mxmodel"
)

func TestParseSupport(t *testing.T) {
	t.Parallel()
	flags := func(names ...string) *mautrix.RespVersions {
		v := &mautrix.RespVersions{UnstableFeatures: map[string]bool{}}
		for _, n := range names {
			v.UnstableFeatures[n] = true
		}
		return v
	}
	const (
		stableCap   = `"m.delayed_events":{"max_delay_ms":86400000,"max_scheduled":10}`
		unstableCap = `"org.matrix.msc4140.delayed_events":{"max_delay_ms":3600000,"max_scheduled":2}`
	)
	day := 24 * time.Hour
	tests := []struct {
		name     string
		caps     string
		versions *mautrix.RespVersions
		want     mxmodel.DelayedSupport
	}{
		{"nothing advertised", `{}`, nil, mxmodel.DelayedSupport{}},
		{"bare unstable flag is the draft", `{}`, flags("org.matrix.msc4140"), mxmodel.DelayedSupport{API: mxmodel.DelayedLegacy}},
		{"stable flag without capability is off", `{}`, flags("org.matrix.msc4140", "org.matrix.msc4140.stable"), mxmodel.DelayedSupport{}},
		{"stable capability", `{` + stableCap + `}`, nil, mxmodel.DelayedSupport{API: mxmodel.DelayedStable, MaxDelay: day, MaxScheduled: 10}},
		{"stable capability wins", `{` + stableCap + `,` + unstableCap + `}`, flags("org.matrix.msc4140"), mxmodel.DelayedSupport{API: mxmodel.DelayedStable, MaxDelay: day, MaxScheduled: 10}},
		{"unstable capability", `{` + unstableCap + `}`, flags("org.matrix.msc4140"), mxmodel.DelayedSupport{API: mxmodel.DelayedUnstable, MaxDelay: time.Hour, MaxScheduled: 2}},
		{"unstable capability with stable flag", `{` + unstableCap + `}`, flags("org.matrix.msc4140.stable"), mxmodel.DelayedSupport{API: mxmodel.DelayedStable, MaxDelay: time.Hour, MaxScheduled: 2}},
		{"zero delay turns it off", `{"m.delayed_events":{"max_delay_ms":0,"max_scheduled":10}}`, flags("org.matrix.msc4140"), mxmodel.DelayedSupport{}},
		{"zero count turns it off", `{"m.delayed_events":{"max_delay_ms":1000,"max_scheduled":0}}`, nil, mxmodel.DelayedSupport{}},
		{"missing limit turns it off", `{"m.delayed_events":{"max_delay_ms":1000}}`, nil, mxmodel.DelayedSupport{}},
		{"malformed capability is off", `{"m.delayed_events":{"max_delay_ms":"soon","max_scheduled":1}}`, nil, mxmodel.DelayedSupport{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var caps map[string]any
			if err := json.Unmarshal([]byte(tt.caps), &caps); err != nil {
				t.Fatal(err)
			}
			if got := ParseSupport(caps, tt.versions); got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
