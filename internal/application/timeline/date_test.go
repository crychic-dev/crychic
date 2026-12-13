// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package timeline

import (
	"testing"
	"time"

	"maunium.net/go/mautrix/id"
)

func TestDateIntent(t *testing.T) {
	s := fixture()
	r := open(t, s)
	day := time.Date(2026, 3, 29, 12, 0, 0, 0, time.FixedZone("local", 3600))
	if r.BeginDate(time.Time{}) != nil || !r.Jump("$old") {
		t.Fatal("bad admission")
	}
	old := r.BeginLookup()
	l := r.BeginDate(day)
	if l == nil || old.Context().Err() == nil || l.Day() != day || l.View() != r.View() || l.Event() != "" || !l.Explicit() || l.Marker() {
		t.Fatal("wrong date ticket")
	}
	replace(s, "$one", "$two")
	r.Refresh()
	r.Reflow()
	if _, ok := r.Pending().Resolve(); ok || l.Context().Err() != nil || r.BeginLookup() != nil {
		t.Fatal("hydration settled an unresolved date")
	}
	if !l.Accept(func() (id.EventID, bool) { return "$two", false }) || !r.Pending().Explicit() {
		t.Fatal("local date hit lost")
	}
	expect(t, r, Placement{Event: "$two"})
	for _, change := range []string{"date", "event", "end", "cancel", "input", "stream", "close"} {
		t.Run(change, func(t *testing.T) {
			store := fixture("$one")
			reader := open(t, store)
			request := reader.BeginDate(day)
			switch change {
			case "date":
				reader.BeginDate(day.AddDate(0, 0, 1))
			case "event":
				reader.Jump("$one")
			case "end":
				reader.ReturnToLive(nil)
			case "cancel":
				request.Cancel()
			case "input":
				reader.Interrupt()
			case "stream":
				installFocus(store, "$other", "$other")
			case "close":
				reader.Close()
			}
			if request.Accept(func() (id.EventID, bool) { t.Fatal("obsolete date installed"); return "", false }) || request.Fail() || request.Context().Err() == nil {
				t.Fatal("obsolete intent survived")
			}
			if change == "date" && reader.Pending() == nil || reader.CanRetryRestore() {
				t.Fatal("late response changed retry or successor")
			}
		})
	}
}
