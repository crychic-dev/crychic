// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package runtime

import (
	"cmp"
	"context"
	"slices"

	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/application/composer"
	"pingwink/internal/application/session"
	"pingwink/internal/application/timeline"
	"pingwink/internal/config"
	"pingwink/internal/locales"
	"pingwink/internal/state"
	"pingwink/internal/ui/client/workspace"
	"pingwink/internal/ui/components/avatar"
	"pingwink/internal/ui/design/gtk"
	"pingwink/internal/ui/features/account/profile"
	"pingwink/internal/ui/features/account/signin"
	"pingwink/internal/ui/features/chat/history"
	"pingwink/internal/ui/features/rooms/browser"
	"pingwink/internal/ui/foundation/typography"
)

type Account struct {
	Profile        profile.Operations
	Pictures       avatar.Cache
	InvitePictures func() bool
	Lifetime       context.Context
	User           id.UserID
	Store          *state.Store
	Revision       func() int
	Available      func() bool
	Verify         func(context.Context, string) error
	Prepare        func(*timeline.Page) (func() bool, func(context.Context), error)
	Deliver        func(*state.TimelineView, composer.Draft, bool) composer.Delivery
	Save           func(*state.TimelineView, *state.TimelineSnapshot, state.Reading)
}

type Navigation struct {
	Backgrounds    BackgroundFiles
	Preferences    func() config.Preferences
	SaveAppearance func(func(*config.Preferences)) config.Preferences
	SaveState      func() config.SaveState
	RetrySave      func()
}

// Ready checks the effect set before attaching any task. Verification is a
// separate account state and never selects a different binding by itself.
func (a Account) Ready() bool {
	return a.Lifetime != nil && a.Lifetime.Err() == nil && a.User != "" && a.Store != nil && a.Revision != nil &&
		a.Pictures != nil && a.InvitePictures != nil && a.Available != nil && a.Verify != nil && a.Prepare != nil && a.Deliver != nil && a.Save != nil
}

func Workspace(cx *core.Scope, a Account, nav Navigation) core.Node {
	tasks := session.New(a.Lifetime, a.User)
	available := a.Available
	a.Available = func() bool { return tasks.Context().Err() == nil && available() }
	cx.Cleanup(tasks.Close)
	verified := core.NewMemo(cx, func() bool { a.Revision(); return a.Available() })
	sessionOwner := cx
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if !verified.Get() {
			return signin.Recovery(cx, a.Verify)
		}
		return mount(cx, a, tasks, nav, sessionOwner)
	})
}

type visit struct {
	reader *timeline.Reader
	target state.TimelineTarget
	update *core.Signal[int]
}

func (v *visit) changed() { v.update.Update(func(n int) int { return n + 1 }) }

func mount(cx *core.Scope, a Account, tasks *session.Session, nav Navigation, sessionOwner *core.Scope) core.Node {
	var p config.Preferences
	cx.Untrack(func() { p = nav.Preferences() })
	active := core.NewSignal[*visit](cx, nil)
	browsing := core.NewSignal(cx, false)
	visits := make(map[state.TimelineTarget]*visit)
	cx.Cleanup(func() {
		for _, v := range visits {
			v.reader.Close()
		}
	})
	composing := gtk.ObserveComposition(cx)
	drafts := tasks.Drafts()
	scopes := func() []state.Space {
		a.Revision()
		var spaces []state.Space
		a.Store.WithRLock(func(st *state.Store) { spaces = slices.Clone(st.Spaces) })
		return spaces
	}
	all := &browser.Visit{Scope: state.RoomScope{Kind: state.ScopeAll}}
	path := core.NewSignal(cx, all)
	cx.Effect(func() {
		a.Revision()
		v := path.Get()
		for v != nil && !v.Valid(a.Store) {
			v = v.Parent
		}
		path.Set(cmp.Or(v, all))
	})
	var entries accountEntries
	background := newBackdrop(cx, p, nav.Backgrounds)
	accountButton, dialog, modal := entries.settings(cx, a, tasks, nav, composing, background)
	current := func() id.RoomID {
		if v := active.Get(); v != nil {
			return v.target.Room
		}
		return ""
	}
	load := func(v *visit, retry bool) {
		if active.GetUntracked() != v || !a.Available() {
			return
		}
		page := v.reader.BeginPage(timeline.Older, retry)
		if page == nil {
			return
		}
		go func() {
			install, publish, err := a.Prepare(page)
			cx.Post(func() {
				if !a.Available() || page.Context().Err() != nil {
					return
				}
				if err != nil {
					page.Finish(err)
				} else if page.Accept(install) {
					publish(v.reader.Context())
				}
				v.reader.Refresh()
				v.changed()
			})
		}()
	}
	open := func(room id.RoomID, event id.EventID) {
		if composing() || modal() || !a.Available() {
			return
		}
		target := state.TimelineTarget{Room: room}
		v := visits[target]
		if v == nil || !v.reader.Refresh() {
			r := timeline.Open(tasks.Context(), a.Store, target)
			if r == nil {
				return
			}
			v = &visit{reader: r, target: target, update: core.NewSignal(cx, 0)}
			visits[target] = v
		}
		if event != "" {
			snap := v.reader.Snapshot()
			i, found := snap.Index.Find(event)
			if !found {
				return
			}
			item, ok := v.reader.Item(snap, i)
			if !ok || item.Message == nil || item.Message.IsRedacted || item.Message.DecryptionError != "" || !v.reader.Jump(event) {
				return
			}
			v.changed()
		}
		browsing.Set(false)
		active.Set(v)
		if v.reader.Snapshot().Initial {
			load(v, false)
		}
	}
	cx.Effect(func() {
		a.Revision()
		if v := active.Get(); v != nil {
			if !v.reader.Refresh() {
				delete(visits, v.target)
				active.Set(nil)
			} else {
				v.changed()
			}
		}
	})
	geometry := func() (core.Points, bool) {
		scale := core.Points(max(1, cx.Env().FontScale()))
		available := cx.Env().Window().Width - (100 + 260*scale)
		minList := 64 + 192*scale
		return min(available, max(minList, core.Points(p.LeftSidebarWidth))), available >= minList
	}
	preview := core.NewSignal(cx, state.Invite{})
	model := browser.Model{Visit: path, Spaces: scopes, Active: current, Open: open,
		Pictures: a.Pictures,
		Visible: func() bool {
			_, wide := geometry()
			return (wide || active.Get() == nil || browsing.Get()) && a.Available()
		},
		Picture: a.browserPicture, Invitations: a.invitations,
		Inspect: func(i state.Invite) {
			if !a.Available() {
				return
			}
			if current, ok := currentInvitation(a.Store, i); ok {
				preview.Set(current)
			}
		},
		Query: func(scope state.RoomScope, search bool) state.RoomList {
			a.Revision()
			if search {
				return a.Store.SearchRooms()
			}
			return a.Store.RoomList(scope, state.RoomFilter{}, state.RoomOrderActivity)
		},
		WatchDraft: func(t state.TimelineTarget, fn func(string)) func() {
			fn(drafts.Draft(t).Text)
			return drafts.WatchText(t, fn)
		},
	}
	browserPane := workspace.New(cx, model, browsing, func() bool {
		return !composing() && !modal() && preview.Get().RoomID == "" && a.Available()
	})
	sidebar := core.View{StyleFunc: func() core.Style {
		w, wide := geometry()
		s := gtk.Fill()
		if wide {
			s = core.Style{Width: core.Pt(w)}
		} else if active.Get() != nil && !browsing.Get() {
			s.Display = core.DisplayNone
		}
		s.Background = gtk.Colors(cx).Sidebar
		return s
	}, Children: []core.Node{browserPane, accountButton(cx, &entries.sidebar)}}
	chat := core.Dynamic(func(cx *core.Scope) core.Node {
		v := active.Get()
		if v == nil {
			empty := gtk.Line(cx, func() string { return locales.ErrNoRoomSelected(cx) }, typography.Heading)
			empty.TestID = "no-room"
			return gtk.Center(empty)
		}
		name := func() string {
			a.Revision()
			n := string(v.target.Room)
			a.Store.WithRLock(func(st *state.Store) {
				if room := st.Rooms[v.target.Room]; room != nil {
					n = cmp.Or(room.Name, n)
				}
			})
			return n
		}
		back := func() {
			if !composing() && !modal() && active.Get() == v {
				active.Set(nil)
			}
		}
		cx.OnKey("escape", back)
		title := gtk.Line(cx, name, typography.Heading)
		title.TestID = "room-title"
		title.LabelFunc = name
		backButton := gtk.Action(cx, "back", func() string { return locales.CommonBack(cx) }, back)
		backButton.StyleFunc = func() core.Style {
			s := gtk.Flat(cx)
			if _, wide := geometry(); wide {
				s.Display = core.DisplayNone
			}
			return s
		}
		header := core.View{Style: core.Style{Direction: core.Row, Padding: core.Symmetric(6, 12), MinHeight: core.Pt(48), AlignItems: core.AlignCenter, Gap: 6}, Children: []core.Node{
			backButton,
			core.View{Style: gtk.Fill(), Children: []core.Node{title}},
			core.Dynamic(func(cx *core.Scope) core.Node {
				if _, wide := geometry(); wide {
					return nil
				}
				return core.View{Style: core.Style{FlexShrink: core.Shrink(1)}, Children: []core.Node{accountButton(cx, &entries.compact)}}
			}),
		}}
		// Draft and selection changes wake the visit, not every history row.
		snapshot := core.NewMemo(cx, func() *state.TimelineSnapshot {
			v.update.Get()
			return v.reader.Snapshot()
		})
		feed := history.Feed{Background: background.view.Get, Reader: v.reader, Pictures: a.Pictures, Available: a.Available, Snapshot: snapshot.Get,
			Move:    func() *timeline.Movement { v.update.Get(); return v.reader.Pending() },
			Earlier: func() { load(v, false) }, Save: a.Save}
		retry := core.Dynamic(func(cx *core.Scope) core.Node {
			v.update.Get()
			if !v.reader.PageFailed(timeline.Older) {
				return nil
			}
			return gtk.Action(cx, "retry-page", func() string { return locales.MsgRetry(cx) }, func() { load(v, true) })
		})
		editor := v.editor(a, tasks, active, sessionOwner, modal)
		editor.Room = name
		return core.View{Style: gtk.Fill(), Children: []core.Node{header, retry, feed.List(cx), editor.Mount(cx)}}
	})
	detail := core.View{OnFocusIn: func() { browsing.Set(false) }, StyleFunc: func() core.Style {
		s := gtk.Fill()
		if _, wide := geometry(); !wide {
			if active.Get() == nil {
				s.Display = core.DisplayNone
			} else if browsing.Get() {
				// Keep the mounted list's viewport while search covers the
				// conversation. A zero-sized list loses its measured anchor.
				return core.Style{Position: core.Absolute, Visibility: core.VisibilityHidden,
					Top: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0), Right: core.Pt(0)}
			}
		}
		return s
	}, Children: []core.Node{chat}}
	s := gtk.Fill()
	s.Direction = core.Row
	return core.View{Style: s, Children: []core.Node{sidebar, detail, invitationPreview(cx, a, preview), dialog}}
}
