// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"pingwink/internal/application/composer"
	"pingwink/internal/application/timeline"
	"pingwink/internal/config"
	"pingwink/internal/state"
	"pingwink/internal/ui/components/avatar"
	"pingwink/internal/ui/runtime"
)

type noPictures struct{ t *testing.T }

func (n noPictures) Peek(avatar.Request) *avatar.Picture {
	n.t.Error("unexpected picture lookup")
	return nil
}
func (n noPictures) Fetch(context.Context, avatar.Request) *avatar.Picture {
	n.t.Error("unexpected picture fetch")
	return nil
}

func testAccount(t *testing.T, ctx context.Context, revision func() int) *runtime.Account {
	st := state.NewStore()
	const room = "!garden:test"
	st.WithLock(func(s *state.Store) {
		s.Account = state.AccountState{UserID: "@me:test", DeviceID: "DEVICE", LoggedIn: true, Verified: true}
		s.Rooms[room] = &state.Room{ID: room, Name: "Garden", HistoryStart: state.HistoryReached}
		s.UpsertMessageLocked(room, &state.Message{RoomID: room, EventID: "$event", Sender: "@bob:test", Body: "Hello", Timestamp: time.Unix(3600, 0)})
	})
	return &runtime.Account{Lifetime: ctx, User: "@me:test", Store: st, Revision: revision, Pictures: noPictures{t}, InvitePictures: func() bool { return false },
		Available: func() bool {
			var ok bool
			st.WithRLock(func(s *state.Store) { ok = s.Account.Verified })
			return ok
		},
		Verify: func(context.Context, string) error { t.Error("automatic verification"); return context.Canceled },
		Prepare: func(*timeline.Page) (func() bool, func(context.Context), error) {
			t.Error("unexpected pagination")
			return nil, nil, context.Canceled
		},
		Deliver: func(*state.TimelineView, composer.Draft, bool) composer.Delivery {
			t.Error("unexpected delivery")
			return func(context.Context, *state.TimelineView, state.TimelineStream) error { return context.Canceled }
		},
		Save: func(_ *state.TimelineView, _ *state.TimelineSnapshot, p state.Reading) {
			if p.Through != "" || p.End {
				t.Error("automatic read acknowledgment")
			}
		},
	}
}

func TestProductionPages(t *testing.T) {
	for _, compact := range []bool{false, true} {
		t.Run(map[bool]string{true: "compact", false: "wide"}[compact], func(t *testing.T) {
			p := config.DefaultPreferences()
			prefs := config.NewPrefsStore(t.TempDir(), p)
			var sync func()
			var account *runtime.Account
			clock := core.NewManualClock(time.Unix(7200, 0))
			ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				rev := core.NewSignal(cx, 0)
				sync = func() { rev.Update(func(i int) int { return i + 1 }) }
				account = testAccount(t, t.Context(), rev.Get)
				pages := Pages{Design: runtime.BindDesign(cx, runtime.Desktop{}, prefs), Current: func() *runtime.Account { return account },
					Navigation: runtime.Navigation{Preferences: prefs.Get}}
				return pages.Mount(cx)
			}, nsgotest.Clock(clock), nsgotest.Size(testWidth(compact), 700), nsgotest.Locale("en"))
			if !compact {
				ui.Find("id:no-room")
			}
			ui.Find("id:room-browser")
			ui.Press("id:browser-room")
			ui.Find("text:Hello")
			title := ui.Find("id:room-title")
			if title.Props.Label != "Garden" || (!compact && !ui.Find("id:browser-room").Props.Selected) {
				t.Fatal("wrong room selection")
			}
			ui.Type("id:composer", "keep")
			field := ui.Find("id:composer").ID
			account.Store.WithLock(func(s *state.Store) { s.Rooms["!garden:test"].Name = "New name" })
			ui.Post(sync)
			ui.Settle()
			if got := ui.Find("id:room-title"); got.ID != title.ID || got.Props.Label != "New name" {
				t.Fatal("ordinary sync remounted title or left stale label")
			}
			ui.Resize(360, 700)
			ui.Resize(1100, 700)
			if got := ui.Find("id:composer"); got.ID != field || got.Text != "keep" || !ui.Find("id:browser-room").Props.Selected {
				t.Fatal("lost editor or room during reflow")
			}
			account.Store.WithLock(func(s *state.Store) { delete(s.Rooms, "!garden:test"); s.DropTimelinesLocked("!garden:test") })
			ui.Post(sync)
			ui.Settle()
			ui.Resize(1040, 700)
			ui.Find("id:no-room")
			if ui.Exists("id:composer") {
				t.Fatal("retained departed room")
			}
		})
	}
}

func TestSameAccountBetweenObservations(t *testing.T) {
	prefs := config.NewPrefsStore(t.TempDir(), config.DefaultPreferences())
	first, cancel := context.WithCancel(t.Context())
	defer cancel()
	var replace, closeWindow, refresh func()
	var a *runtime.Account
	started := make(chan context.Context, 1)
	finish := make(chan struct{})
	returned := make(chan struct{})
	ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		revision := core.NewSignal(cx, 0)
		refresh = func() { revision.Update(func(i int) int { return i + 1 }) }
		a = testAccount(t, first, revision.Get)
		a.Deliver = func(_ *state.TimelineView, d composer.Draft, formatted bool) composer.Delivery {
			if d.Text != "old" || !formatted {
				t.Error("submission did not capture the draft")
			}
			return func(ctx context.Context, _ *state.TimelineView, _ state.TimelineStream) error {
				started <- ctx
				defer close(returned)
				select {
				case <-finish:
				case <-t.Context().Done():
				}
				return nil
			}
		}
		current := core.NewSignal(cx, a)
		replace = func() { current.Set(testAccount(t, t.Context(), revision.Get)) }
		visible := core.NewSignal(cx, true)
		closeWindow = func() { visible.Set(false) }
		p := Pages{Design: runtime.BindDesign(cx, runtime.Desktop{}, prefs), Current: current.Get,
			Navigation: runtime.Navigation{Preferences: prefs.Get}}
		return core.Dynamic(func(cx *core.Scope) core.Node {
			if !visible.Get() {
				return core.Text{TestID: "closed", Content: "closed"}
			}
			return p.Mount(cx)
		})
	}, nsgotest.Size(1024, 600), nsgotest.Locale("en"))
	ui.Press("id:browser-room")
	ui.Type("id:composer", "old")
	a.Store.WithLock(func(s *state.Store) { s.Account.Verified = false })
	ui.Post(refresh)
	ui.Settle()
	ui.Find("id:recovery")
	if ui.Exists("id:composer") {
		t.Fatal("unverified workspace")
	}
	a.Store.WithLock(func(s *state.Store) { s.Account.Verified = true })
	ui.Post(refresh)
	ui.Settle()
	ui.Press("id:browser-room")
	if ui.Find("id:composer").Text != "old" {
		t.Fatal("verification change discarded draft")
	}
	ui.Press("id:send")
	var task context.Context
	select {
	case task = <-started:
	case <-time.After(time.Second):
		t.Fatal("no delivery")
	}
	cancel()
	if task.Err() == nil {
		t.Fatal("old task active before next observation")
	}
	ui.Post(replace)
	ui.Settle()
	ui.Find("id:no-room")
	ui.Press("id:browser-room")
	if ui.Find("id:composer").Text != "" {
		t.Fatal("draft exposed across sign-ins")
	}
	ui.Type("id:composer", "new")
	close(finish)
	select {
	case <-returned:
	case <-time.After(time.Second):
		t.Fatal("old submission blocked")
	}
	ui.Settle()
	if ui.Find("id:composer").Text != "new" {
		t.Fatal("late completion consumed current input")
	}
	ui.Post(closeWindow)
	ui.Settle()
	ui.Find("id:closed")
	ui.Post(refresh)
	ui.Settle()
	if ui.Exists("id:composer") {
		t.Fatal("disposed workspace resurrected")
	}
}

func TestIncompleteWindowInputs(t *testing.T) {
	ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		p := Pages{Current: func() *runtime.Account { t.Error("read account without preferences"); return nil }}
		return p.Mount(cx)
	})
	ui.Find("id:account-unavailable")
}

func TestUnavailableAccountDoesNotMount(t *testing.T) {
	prefs := config.NewPrefsStore(t.TempDir(), config.DefaultPreferences())
	ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		a := testAccount(t, t.Context(), func() int { return 0 })
		a.Deliver = nil
		p := Pages{Design: runtime.BindDesign(cx, runtime.Desktop{}, prefs), Current: func() *runtime.Account { return a }, Navigation: runtime.Navigation{Preferences: prefs.Get}}
		return p.Mount(cx)
	})
	ui.Find("id:account-unavailable")
	if ui.Exists("id:browser-room") || ui.Exists("id:server") {
		t.Fatal("invalid effects selected a fallback")
	}
}
