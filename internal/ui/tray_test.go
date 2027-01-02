// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"maunium.net/go/mautrix/id"

	"crychic/assets"
	"crychic/internal/config"
	"crychic/internal/state"
)

func startTrayApp(t *testing.T, permission core.NotificationPermission) (*App, *nsgotest.App) {
	t.Helper()
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), state.NewStore())
	env := core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive}
	app := nsgotest.StartApp(t, func(cx *core.Scope) {
		nsgo.SetMainView(cx, a.Root)
		a.InstallTray(cx)
	}, nsgotest.Size(800, 600), nsgotest.Environment(env))
	// The user changes the permission in the system's settings, then comes back.
	app.NotificationPermission = permission
	env.Lifecycle = core.LifecycleBackground
	app.SetEnvironment(env)
	env.Lifecycle = core.LifecycleActive
	app.SetEnvironment(env)
	return a, app
}

func trayNotificationsItem(t *testing.T, app *nsgotest.App) nsgotest.MenuItem {
	t.Helper()
	app.ClickTrayIndex(0, core.MouseButtonRight)
	for _, item := range app.PopupMenu {
		if item.Label == "Show Notifications" {
			return item
		}
	}
	t.Fatalf("tray menu has no Show Notifications item: %+v", app.PopupMenu)
	return nsgotest.MenuItem{}
}

func TestTrayTogglesNotifications(t *testing.T) {
	t.Parallel()
	a, app := startTrayApp(t, core.NotificationsGranted)

	if item := trayNotificationsItem(t, app); !item.Checkable || !item.Checked || item.Disabled {
		t.Fatalf("item = %+v, want checked and enabled", item)
	}
	app.ChoosePopup("Show Notifications")
	app.Settle()
	if a.accountPrefs().Get().Notifications.Enabled {
		t.Fatal("notifications still enabled after unchecking")
	}

	if item := trayNotificationsItem(t, app); item.Checked {
		t.Fatalf("item = %+v, want unchecked", item)
	}
	app.ChoosePopup("Show Notifications")
	app.Settle()
	if !a.accountPrefs().Get().Notifications.Enabled {
		t.Fatal("notifications still disabled after checking")
	}
}

func TestTrayNotificationsDisabledWhenUnavailable(t *testing.T) {
	t.Parallel()
	_, app := startTrayApp(t, core.NotificationsUnavailable)

	if item := trayNotificationsItem(t, app); !item.Disabled || item.Checked {
		t.Fatalf("item = %+v, want disabled and unchecked", item)
	}
}

func TestTrayIconByOS(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		os           core.OS
		wantIcon     []byte
		wantTemplate bool
	}{
		{name: "linux uses monochrome tray view", os: core.OSLinux, wantIcon: nil, wantTemplate: false},
		{name: "macos uses template png", os: core.OSMacOS, wantIcon: assets.TrayTemplateIcon(assets.TrayStateRead), wantTemplate: true},
		{name: "windows uses color png", os: core.OSWindows, wantIcon: assets.TrayColorIcon(assets.TrayStateRead), wantTemplate: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), state.NewStore())
			env := core.Environment{OS: tc.os, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive}
			app := nsgotest.StartApp(t, func(cx *core.Scope) {
				nsgo.SetMainView(cx, a.Root)
				a.InstallTray(cx)
			}, nsgotest.Size(800, 600), nsgotest.Environment(env))

			trays := app.Trays()
			if len(trays) != 1 {
				t.Fatalf("len(Trays) = %d, want 1", len(trays))
			}
			if !bytes.Equal(trays[0].Icon, tc.wantIcon) {
				t.Fatalf("tray icon len = %d, want len %d", len(trays[0].Icon), len(tc.wantIcon))
			}
			if trays[0].Template != tc.wantTemplate {
				t.Fatalf("tray template = %v, want %v", trays[0].Template, tc.wantTemplate)
			}
		})
	}
}

func trayIconSignature(t *testing.T, app *nsgotest.App, os core.OS) string {
	t.Helper()
	tray := app.Tray("index:0")
	if os == core.OSLinux {
		if !tray.HasView || tray.Surface == nil {
			t.Fatalf("linux tray has no view: %+v", tray)
		}
		views := tray.Surface.Query("id:tray-status-icon")
		if len(views) != 1 {
			t.Fatalf("linux tray has %d status icons, want 1", len(views))
		}
		return fmt.Sprint(views[0].Ops)
	}
	return fmt.Sprintf("%v:%x", tray.Template, tray.Icon)
}

func TestTrayIconTracksUnreadState(t *testing.T) {
	t.Parallel()
	const room = id.RoomID("!room:example.org")
	for _, tc := range []struct {
		name string
		os   core.OS
	}{
		{name: "linux", os: core.OSLinux},
		{name: "macos", os: core.OSMacOS},
		{name: "windows", os: core.OSWindows},
	} {
		t.Run(tc.name, func(t *testing.T) {
			os := tc.os
			a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), state.NewStore())
			a.store.WithLock(func(st *state.Store) {
				st.Rooms[room] = &state.Room{ID: room}
			})
			env := core.Environment{OS: os, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive}
			app := nsgotest.StartApp(t, func(cx *core.Scope) {
				nsgo.SetMainView(cx, a.Root)
				a.InstallTray(cx)
			}, nsgotest.Size(800, 600), nsgotest.Environment(env))
			app.Settle()

			expectIcon := func(state assets.TrayState) {
				t.Helper()
				tray := app.Tray("index:0")
				if os == core.OSLinux {
					if !tray.HasView || tray.Surface == nil || tray.Icon != nil || tray.Template {
						t.Fatalf("linux tray = %+v, want monochrome view", tray)
					}
					return
				}
				wantIcon, wantTemplate := assets.TrayColorIcon(state), false
				if os == core.OSMacOS {
					wantIcon, wantTemplate = assets.TrayTemplateIcon(state), true
				}
				if !bytes.Equal(tray.Icon, wantIcon) || tray.Template != wantTemplate {
					t.Fatalf("tray icon template=%v len=%d, want template=%v len=%d", tray.Template, len(tray.Icon), wantTemplate, len(wantIcon))
				}
			}
			apply := func(name string, want assets.TrayState, mutate func(*state.Store)) {
				t.Helper()
				a.store.WithLock(mutate)
				a.NotifyStateChanged()
				waitUntil(t, app, name, func() bool {
					return a.trayStatus != nil && a.trayStatus.GetUntracked() == want
				})
				app.Settle()
				expectIcon(want)
			}

			expectIcon(assets.TrayStateRead)
			read := trayIconSignature(t, app, os)

			apply("muted ordinary unread", assets.TrayStateUnread, func(st *state.Store) {
				st.Rooms[room].NotifyLevel = state.RoomNotifyMute
				st.Rooms[room].UnreadMessages = 1
			})
			normal := trayIconSignature(t, app, os)
			if normal == read {
				t.Fatal("tray icon did not change for ordinary unread")
			}

			apply("muted mention", assets.TrayStateImportant, func(st *state.Store) {
				st.Rooms[room].UnreadMentions = 1
			})
			important := trayIconSignature(t, app, os)
			if important == normal || important == read {
				t.Fatal("tray icon did not change for mention")
			}

			apply("room read", assets.TrayStateRead, func(st *state.Store) {
				st.Rooms[room] = &state.Room{ID: room}
			})
			if got := trayIconSignature(t, app, os); got != read {
				t.Fatal("tray icon did not return to the read state")
			}

			apply("quiet by default", assets.TrayStateUnread, func(st *state.Store) {
				st.Rooms[room].UnreadMessages = 1
			})
			apply("notified by default", assets.TrayStateImportant, func(st *state.Store) {
				st.Rooms[room].UnreadNotifs = 1
			})
			if got := trayIconSignature(t, app, os); got != important {
				t.Fatal("unmuted room did not use the important state")
			}

			apply("unmuted read", assets.TrayStateRead, func(st *state.Store) {
				st.Rooms[room] = &state.Room{ID: room}
			})

			apply("mentions-only unread", assets.TrayStateUnread, func(st *state.Store) {
				st.Rooms[room].NotifyLevel = state.RoomNotifyMentions
				st.Rooms[room].UnreadMessages = 1
			})
			if got := trayIconSignature(t, app, os); got != normal {
				t.Fatal("mentions-only room did not use the ordinary unread state")
			}
			apply("mentions-only highlight", assets.TrayStateImportant, func(st *state.Store) {
				st.Rooms[room].UnreadHighlights = 1
			})
			if got := trayIconSignature(t, app, os); got != important {
				t.Fatal("mentions-only highlight did not use the important state")
			}
			apply("mentions-only read", assets.TrayStateRead, func(st *state.Store) {
				st.Rooms[room] = &state.Room{ID: room}
			})

			apply("invite", assets.TrayStateImportant, func(st *state.Store) {
				st.Invites["!invite:example.org"] = state.Invite{RoomID: "!invite:example.org"}
			})
			if got := trayIconSignature(t, app, os); got != important {
				t.Fatal("tray icon did not use the important invite state")
			}

			apply("invite cleared", assets.TrayStateRead, func(st *state.Store) {
				delete(st.Invites, "!invite:example.org")
			})
			if got := trayIconSignature(t, app, os); got != read {
				t.Fatal("tray icon did not return to read after clearing the invite")
			}

			a.accountPrefs().SetRoomNotifyOverride(string(room), config.RoomNotifyOff)
			apply("device off unread", assets.TrayStateUnread, func(st *state.Store) {
				st.Rooms[room].UnreadNotifs = 1
			})
			if got := trayIconSignature(t, app, os); got != normal {
				t.Fatal("device off room did not use the ordinary unread state")
			}
		})
	}
}

func TestTraySymbolRasterizesCurrentColor(t *testing.T) {
	t.Parallel()
	for _, state := range []assets.TrayState{assets.TrayStateRead, assets.TrayStateUnread, assets.TrayStateImportant} {
		svg := assets.TraySymbol(state)
		for _, tc := range []struct {
			name  string
			color core.Color
			wantR uint8
		}{
			{name: "black", color: core.RGB(0x000000), wantR: 0x00},
			{name: "white", color: core.RGB(0xffffff), wantR: 0xff},
		} {
			t.Run(tc.name, func(t *testing.T) {
				img, err := core.RasterizeSVG(svg, 32, 32, tc.color)
				if err != nil {
					t.Fatalf("RasterizeSVG(%s): %v", tc.name, err)
				}
				opaque := 0
				for y := range 32 {
					for x := range 32 {
						c := img.RGBAAt(x, y)
						if c.A == 255 {
							opaque++
							if c.R != tc.wantR || c.G != tc.wantR || c.B != tc.wantR {
								t.Fatalf("opaque pixel (%d,%d) = %+v, want monochrome %#02x", x, y, c, tc.wantR)
							}
						}
					}
				}
				if opaque == 0 {
					t.Fatalf("RasterizeSVG(%s) produced no opaque pixels", tc.name)
				}
			})
		}
	}
}
