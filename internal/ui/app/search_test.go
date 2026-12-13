// Copyright (C) 2026 Pingwink Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

func TestWorkspaceSearch(t *testing.T) {
	for _, compact := range []bool{false, true} {
		t.Run(map[bool]string{false: "wide", true: "compact"}[compact], func(t *testing.T) {
			f := newSettings(t, testWidth(compact))
			f.Press("id:browser-room")
			f.Type("id:composer", "hi🌱")
			f.Compose("id:composer", "猫")
			f.Key("ctrl+k")
			if v := f.Find("id:composer"); !v.Focused || v.Composing != "猫" {
				t.Fatal("shortcut interrupted composition")
			}
			f.Commit("id:composer", "猫")
			f.Select("id:composer", 5, 1)
			editor := f.Find("id:composer").ID
			f.account.Store.WithLock(func(s *state.Store) {
				s.Rooms["!chat:test"] = &state.Room{ID: "!chat:test", Name: "Chat", DMUserID: "@lily:test",
					Preview: state.MessagePreview{SenderName: "Lily", Text: "Lemon tea"}}
			})
			f.Post(f.refresh)
			f.Settle()
			f.Key("ctrl+k")
			if !f.Find("id:filter").Focused {
				t.Fatal("shortcut missed search")
			}
			for _, query := range []string{"CHAT", "@lily:test", "lemon TEA"} {
				f.Clear("id:filter")
				f.Type("id:filter", query)
				if rooms := f.Query("id:browser-room"); len(rooms) != 1 || !f.Exists("id:browser-room >> text:Chat") {
					t.Fatalf("search for %q returned %d rooms", query, len(rooms))
				}
			}
			f.Compose("id:filter", "茶")
			f.Key("escape")
			f.Resize(360, 670)
			if v := f.Find("id:filter"); !v.Focused || v.Composing != "茶" {
				t.Fatal("lost search during reflow")
			}
			f.Commit("id:filter", "茶")
			f.Key("escape")
			if v := f.Find("id:composer"); v.ID != editor || !v.Focused || v.Text != "hi🌱猫" || v.Selection != (core.TextRange{Start: 5, End: 1}) {
				t.Fatalf("return changed editor: %d %t %q %+v", v.ID, v.Focused, v.Text, v.Selection)
			}
			f.Press("id:account-settings")
			f.Key("ctrl+k")
			if !f.Exists("id:settings") || f.Exists("id:filter") {
				t.Fatal("search escaped Settings")
			}
			f.Key("escape")
			f.Key("ctrl+k")
			f.Find("id:search-back")
			f.Press("id:search-back")
			f.Find("id:composer")
			if len(f.QueryMounted("id:search-back")) != 0 {
				t.Fatal("search retained its exit control after dismissal")
			}
		})
	}
}

func TestLocalSearchNavigation(t *testing.T) {
	for _, compact := range []bool{false, true} {
		t.Run(map[bool]string{false: "wide", true: "compact"}[compact], func(t *testing.T) {
			f := newSettings(t, testWidth(compact))
			f.account.Store.WithLock(func(s *state.Store) {
				for i := range 45 {
					text := fmt.Sprintf("line %d", i)
					if i == 3 {
						text = "Fresh lemon tea"
					}
					s.UpsertMessageLocked("!garden:test", &state.Message{RoomID: "!garden:test", EventID: id.EventID(fmt.Sprintf("$line%d", i)), Sender: "@lily:test", SenderName: "Lily", Body: text, Timestamp: time.Unix(int64(3700+i), 0)})
				}
			})
			f.Post(f.refresh)
			f.Settle()
			f.Press("id:browser-room")
			f.Settle()
			f.Type("id:composer", "draft")
			before := f.Find("id:composer").ID
			f.Key("ctrl+k")
			f.Type("id:filter", "lemON")
			f.Find("id:browser-room >> text:Lily: Fresh lemon tea")
			f.Key("down")
			if !f.Find("id:browser-room").Props.Selected || !f.Find("id:filter").Focused {
				t.Fatal("arrow did not select a result in place")
			}
			f.Key("enter")
			// The reader resolves its placement on the next display frame.
			f.Advance(time.Second / 60)
			if got := f.Find("id:composer"); got.ID != before || got.Text != "draft" || !got.Focused {
				t.Fatal("search replaced the reader or submitted a draft")
			}
			hit := f.Find("id:history >> text:Fresh lemon tea")
			viewport := f.Find("id:history").WindowFrame()
			y := hit.WindowFrame().Origin.Y
			if y < viewport.Origin.Y || y+hit.WindowFrame().Size.Height > viewport.Origin.Y+viewport.Size.Height {
				t.Fatal("match was mounted but outside the viewport")
			}
			f.Key("ctrl+k")
			f.Type("id:filter", "lemon")
			f.Key("down")
			f.account.Store.WithLock(func(s *state.Store) {
				s.Rooms["!garden:test"].Preview = state.MessagePreview{Kind: state.PreviewText, Text: "Fresh lemon tea"}
				for _, m := range s.Timelines["!garden:test"] {
					if m.EventID == "$line3" {
						m.IsRedacted = true
						s.TimelineRev["!garden:test"]++
					}
				}
			})
			f.Post(f.refresh)
			f.Settle()
			f.Find("text:No matching rooms")
			f.account.Store.WithLock(func(s *state.Store) {
				s.UpsertMessageLocked("!garden:test", &state.Message{RoomID: "!garden:test", EventID: "$another", Sender: "@lily:test", Body: "Another lemon", Timestamp: time.Unix(4000, 0)})
			})
			f.Post(f.refresh)
			f.Settle()
			f.Key("enter")
			if !f.Find("id:filter").Focused {
				t.Fatal("Enter activated a replacement hit")
			}
			f.Key("escape")
			f.Advance(time.Second / 60)
			if !f.Find("id:composer").Focused {
				t.Fatal("lost focus after cancelling search")
			}
		})
	}
}

func TestRoomNameMatchUsesReadableEvents(t *testing.T) {
	f := newSettings(t, 1100)
	f.account.Store.WithLock(func(s *state.Store) {
		const room = "!garden:test"
		s.Rooms[room].Preview = state.MessagePreview{Kind: state.PreviewText, Text: "Garden secret"}
		for i, body := range []string{"Garden path", "Garden pond", "See you", "Garden secret"} {
			s.UpsertMessageLocked(room, &state.Message{RoomID: room, EventID: id.EventID(fmt.Sprintf("$garden%d", i)),
				Sender: "@lily:test", SenderName: "Lily", Body: body, IsRedacted: i == 3, Timestamp: time.Unix(3700+int64(i), 0)})
		}
	})
	f.Post(f.refresh)
	f.Settle()
	f.Key("ctrl+k")
	f.Type("id:filter", "Garden")
	f.Find("id:browser-room >> text:Lily: Garden pond")
	f.Clear("id:filter")
	f.Type("id:filter", "!garden:test")
	f.Find("id:browser-room >> text:Lily: See you")
}

func TestSearchCursorAndOrigin(t *testing.T) {
	f := newSettings(t, 1100)
	f.account.Store.WithLock(func(s *state.Store) {
		for i := range 60 {
			room := id.RoomID(fmt.Sprintf("!chat%02d:test", i))
			s.Rooms[room] = &state.Room{ID: room, Name: fmt.Sprintf("Chat %02d", i), SortingTimestamp: time.Unix(int64(800-i), 0), HistoryStart: state.HistoryReached}
		}
	})
	f.Post(f.refresh)
	f.Settle()
	f.ScrollTo("id:rooms", core.Point{Y: 1250})
	f.Settle()
	top := func() (string, core.Points) {
		t.Helper()
		y := f.Find("id:rooms").WindowFrame().Origin.Y
		for _, v := range f.QueryMounted("id:browser-room") {
			b := v.WindowFrame()
			if b.Origin.Y <= y && b.Origin.Y+b.Size.Height > y {
				return v.Props.Label, b.Origin.Y - y
			}
		}
		t.Fatal("missing top room")
		return "", 0
	}
	initial, dy := top()
	f.Key("ctrl+k")
	f.Key("escape")
	if f.Find("id:filter").Focused {
		t.Fatal("empty search kept focus without an active room")
	}
	f.Key("ctrl+k")
	f.Type("id:filter", "Chat 0")
	f.Key("down")
	f.Key("down")
	f.Key("down")
	f.Key("up")
	var selected string
	for _, v := range f.Query("id:browser-room") {
		if v.Props.Selected {
			selected = v.Props.Label
		}
	}
	if !strings.HasPrefix(selected, "Chat 01") {
		t.Fatal("wrong cursor:", selected)
	}
	f.Key("escape")
	f.Settle()
	if room, y := top(); room != initial || y != dy {
		t.Fatalf("origin %s @ %v became %s @ %v", initial, dy, room, y)
	}
	f.Key("ctrl+k")
	f.Type("id:filter", "Chat 0")
	f.Key("down")
	f.Key("down")
	f.Key("enter")
	if v := f.Find("id:room-title"); v.Text != "Chat 01" {
		t.Fatal("Enter opened", v.Text)
	}
}
