// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"
	"fmt"
	"image"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/config"
	"pingwink/internal/matrix"
	"pingwink/internal/state"
	"pingwink/internal/ui/components/avatar"
	"pingwink/internal/ui/runtime"
)

func TestPortraitProjection(t *testing.T) {
	bitmap := image.NewRGBA(image.Rect(0, 0, 2, 2))
	vector, still, animation := []byte("<svg/>"), []byte("frame"), []byte("sequence")
	if picture(nil) != nil || picture(&matrix.MediaImage{}) != nil {
		t.Fatal("empty image accepted")
	}
	if p := picture(&matrix.MediaImage{RGBA: bitmap}); p.Pixels != bitmap {
		t.Fatal("copied pixels")
	}
	if p := picture(&matrix.MediaImage{SVG: vector}); &p.Vector[0] != &vector[0] {
		t.Fatal("vector lost")
	}
	media := &matrix.MediaImage{Animated: animation}
	if p := picture(media); &p.Still[0] != &animation[0] {
		t.Fatal("no first frame")
	}
	media.Still = still
	if p := picture(media); &p.Still[0] != &still[0] {
		t.Fatal("cached still not preferred")
	}
}

type pictures struct {
	t    *testing.T
	seen map[avatar.Request]int
}

func (p pictures) Peek(r avatar.Request) *avatar.Picture {
	p.seen[r]++
	return &avatar.Picture{Pixels: image.NewRGBA(image.Rect(0, 0, 3, 3))}
}
func (p pictures) Fetch(context.Context, avatar.Request) *avatar.Picture {
	p.t.Error("fetch after hit")
	return nil
}

type browserFixture struct {
	*nsgotest.App
	*runtime.Account
	pictures
	refresh func()
	allowed bool
}

func showPictures(t *testing.T, width core.Points, seed func(*state.Store)) *browserFixture {
	f := &browserFixture{pictures: pictures{t, make(map[avatar.Request]int)}}
	p := config.DefaultPreferences()

	prefs := config.NewPrefsStore(t.TempDir(), p)
	f.App = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		revision := core.NewSignal(cx, 0)
		f.refresh = func() { revision.Update(func(i int) int { return i + 1 }) }
		f.Account = testAccount(t, t.Context(), revision.Get)
		f.Store.WithLock(seed)
		f.Pictures = f.pictures
		f.InvitePictures = func() bool { return f.allowed }
		return Pages{Design: runtime.BindDesign(cx, runtime.Desktop{}, prefs), Current: func() *runtime.Account { return f.Account },
			Navigation: runtime.Navigation{Preferences: prefs.Get}}.Mount(cx)
	}, nsgotest.Size(width, 367), nsgotest.Locale("en"))
	return f
}

func (f *browserFixture) sync() { f.Post(f.refresh); f.Settle() }

func TestPortraitOnlyForVisibleRooms(t *testing.T) {
	for _, compact := range []bool{false, true} {
		t.Run(map[bool]string{true: "compact", false: "wide"}[compact], func(t *testing.T) {
			f := showPictures(t, testWidth(compact), func(s *state.Store) {
				clear(s.Rooms)
				for i := range 100 {
					key := id.RoomID(fmt.Sprintf("!%03d:test", i))
					s.Rooms[key] = &state.Room{ID: key, Name: fmt.Sprintf("Room %03d", i), AvatarMXC: id.ContentURIString(fmt.Sprintf("mxc://test/%03d", i)), SortingTimestamp: time.Unix(1000-int64(i), 0)}
				}
			})
			edge := 42
			check := func() {
				t.Helper()
				viewport := f.Find("id:rooms").WindowFrame()
				mounted := f.QueryMounted("id:browser-room")
				want := map[avatar.Request]int{}
				partial := false
				for _, v := range mounted {
					b := v.WindowFrame()
					bottom := viewport.Origin.Y + viewport.Size.Height
					if b.Origin.Y >= bottom || b.Origin.Y+b.Size.Height <= viewport.Origin.Y {
						continue
					}
					partial = partial || b.Origin.Y < viewport.Origin.Y || b.Origin.Y+b.Size.Height > bottom
					fields := strings.Fields(v.Props.Label)
					if len(fields) < 2 || fields[0] != "Room" {
						t.Fatalf("unexpected row %q", v.Props.Label)
					}
					want[avatar.Request{URI: id.ContentURIString("mxc://test/" + fields[1]), Pixels: edge}] = 1
				}
				if !partial || len(want) == 0 || len(mounted) <= len(want) || !maps.Equal(f.seen, want) {
					t.Fatalf("mounted %d, partial %v, visible %v requested %v", len(mounted), partial, want, f.seen)
				}
			}
			check()
			clear(f.seen)
			f.ScrollTo("id:rooms", core.Point{Y: 1789})
			check()
			clear(f.seen)
			f.sync()
			if len(f.seen) != 0 {
				t.Fatal("ordinary revision refetched visible pictures")
			}
		})
	}
}

func TestBrowserInvitationPicturePermission(t *testing.T) {
	for _, compact := range []bool{false, true} {
		t.Run(map[bool]string{true: "compact", false: "wide"}[compact], func(t *testing.T) {
			inv := state.Invite{RoomID: "!inv:test", Name: "Invite", Inviter: "@sender:test", AvatarMXC: "mxc://test/invite", Reason: "Join the garden"}
			f := showPictures(t, testWidth(compact), func(s *state.Store) {
				s.Invites[inv.RoomID] = inv
				s.Rooms["!garden:test"].AvatarMXC = "mxc://test/garden"
			})
			edge := 42
			f.Press("id:invitations")
			if len(f.seen) != 1 || f.seen[avatar.Request{URI: "mxc://test/garden", Pixels: edge}] != 1 {
				t.Fatal(f.seen)
			}
			const row = "id:browser-invitation"
			if f.Find(row+" >> id:portrait-initial").Text != "I" {
				t.Fatal("missing initial")
			}
			f.allowed = true
			f.sync()
			if len(f.seen) != 2 || f.seen[avatar.Request{URI: inv.AvatarMXC, Pixels: edge}] != 1 || f.Exists(row+" >> id:portrait-initial") {
				t.Fatal(f.seen)
			}
			f.Find(row + " >> id:portrait-image")
			f.allowed = false
			f.sync()
			if f.Exists(row+" >> id:portrait-image") || f.Find(row+" >> id:portrait-initial").Text != "I" {
				t.Fatal("permission loss retained pixels")
			}
			f.Press(row)
			f.Find("text:Join the garden")
			f.Key("escape")
			if f.Exists("text:Join the garden") {
				t.Fatal("invitation not dismissed")
			}
			f.Press(row)
			f.Store.WithLock(func(s *state.Store) { inv.Inviter = "@other:test"; s.Invites[inv.RoomID] = inv })
			f.sync()
			if f.Exists("text:Join the garden") || f.Exists("id:composer") {
				t.Fatal("preview followed a replacement or opened history")
			}
		})
	}
}

func TestDirectInvitationPortraitRequiresPermission(t *testing.T) {
	f := showPictures(t, 900, func(s *state.Store) {
		s.Invites["!dm:test"] = state.Invite{RoomID: "!dm:test", IsDirect: true, Name: "Direct", InviterAvatarMXC: "mxc://test/direct"}
		s.Invites["!group:test"] = state.Invite{RoomID: "!group:test", Name: "Group", InviterAvatarMXC: "mxc://test/not-a-room"}
	})
	f.Press("id:invitations")
	if len(f.seen) > 0 {
		t.Fatal("unauthorized access")
	}
	f.allowed = true
	f.sync()
	if len(f.seen) != 1 || f.seen[avatar.Request{URI: "mxc://test/direct", Pixels: 42}] != 1 {
		t.Fatal(f.seen)
	}
	f.allowed = false
	f.sync()
	if f.Exists("id:portrait-image") {
		t.Fatal("retained disallowed picture")
	}
}

func TestHistoryPortraitAdmission(t *testing.T) {
	f := showPictures(t, 900, func(s *state.Store) {
		s.UpsertMessageLocked("!garden:test", &state.Message{RoomID: "!garden:test", EventID: "$mine", Sender: s.Account.UserID, Timestamp: time.Unix(3700, 0), Body: "Mine", SenderAvatarMXC: "mxc://test/me"})
		s.UpsertMessageLocked("!garden:test", &state.Message{RoomID: "!garden:test", EventID: "$follow", Sender: s.Account.UserID, Timestamp: time.Unix(3710, 0), Body: "Later", SenderAvatarMXC: "mxc://test/follower"})
		s.Rooms["!space:test"] = &state.Room{ID: "!space:test", Name: "Space", IsSpace: true, AvatarMXC: "mxc://test/space"}
		s.Spaces = []state.Space{{ID: "!space:test", Name: "Space", Kind: state.SpaceMatrix}}
	})
	f.Find("id:space-tabs")
	f.Press("id:browser-room")
	f.Find("id:history >> id:portrait-image")
	if len(f.seen) != 1 || f.seen[avatar.Request{URI: "mxc://test/me", Pixels: 36}] != 1 {
		t.Fatal(f.seen)
	}
	f.Resize(360, 600)
	f.Find("id:history >> id:portrait-image")
	f.Store.WithLock(func(s *state.Store) { s.Rooms["!garden:test"].AvatarMXC = "mxc://test/hidden" })
	f.sync()
	if len(f.seen) != 1 {
		t.Fatal("hidden pane looked up picture", f.seen)
	}
	f.Press("id:back")
	f.Find("id:rooms >> id:portrait-image")
	if f.seen[avatar.Request{URI: "mxc://test/hidden", Pixels: 42}] != 1 {
		t.Fatal(f.seen)
	}
}
