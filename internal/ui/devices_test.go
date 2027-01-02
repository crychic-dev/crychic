// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"crychic/internal/matrix/uia"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"maunium.net/go/mautrix/id"

	"crychic/internal/config"
	"crychic/internal/matrix"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
)

var devicesTestNow = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

func devicesTestList() []mxmodel.OwnDeviceInfo {
	return []mxmodel.OwnDeviceInfo{
		{DeviceID: "CUR", DisplayName: "Laptop", IsCurrent: true, Verified: true, TrustState: id.TrustStateCrossSignedVerified, LastSeen: devicesTestNow},
		{DeviceID: "PHONE", DisplayName: "Phone", LastSeen: devicesTestNow.Add(-time.Hour), LastSeenIP: "192.0.2.1", Fingerprint: "AAAA"},
		{DeviceID: "NOSEEN", DisplayName: "Unknown"},
		{DeviceID: "OLD", DisplayName: "Old Tablet", LastSeen: devicesTestNow.Add(-91 * 24 * time.Hour)},
	}
}

func TestGroupOwnDevices(t *testing.T) {
	t.Parallel()
	g := groupOwnDevices(devicesTestList(), devicesTestNow)
	if g.current == nil || g.current.DeviceID != "CUR" {
		t.Fatalf("current = %+v", g.current)
	}
	ids := func(list []mxmodel.OwnDeviceInfo) []id.DeviceID {
		var out []id.DeviceID
		for _, d := range list {
			out = append(out, d.DeviceID)
		}
		return out
	}
	if got := ids(g.active); !slices.Equal(got, []id.DeviceID{"PHONE", "NOSEEN"}) {
		t.Fatalf("active = %v", got)
	}
	if got := ids(g.inactive); !slices.Equal(got, []id.DeviceID{"OLD"}) {
		t.Fatalf("inactive = %v", got)
	}
}

// newDevicesTestApp opens the Devices tab. setup installs hooks before the list loads.
func newDevicesTestApp(t *testing.T, setup ...func(*App)) (*App, *nsgotest.App) {
	t.Helper()
	st := state.NewStore()
	st.WithLock(func(s *state.Store) {
		s.Account = state.AccountState{Initialized: true, LoggedIn: true, Verified: true, UserID: "@alice:example.org", SyncStatus: "ok"}
	})
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	a.nowFn = func() time.Time { return devicesTestNow }
	serviceFor(a).GetOwnDevicesFn = func(context.Context) ([]mxmodel.OwnDeviceInfo, error) { return devicesTestList(), nil }
	serviceFor(a).AccountManagementFn = func(context.Context) (*mxmodel.AccountManagement, error) { return nil, nil }
	for _, fn := range setup {
		fn(a)
	}
	app := nsgotest.Start(t, a.Root, nsgotest.Size(1000, 700))
	app.Advance(0)
	a.openSettingsTab("devices")
	waitUntil(t, app, "devices loaded", func() bool { return !a.ownDevices.loading.GetUntracked() })
	app.Settle()
	return a, app
}

func TestDevicesPageGroupsAndInactiveCollapse(t *testing.T) {
	t.Parallel()
	_, app := newDevicesTestApp(t)
	requireTexts(t, app, "This Device", "Laptop", "Other Devices", "Phone", "Unknown", "Inactive Devices", "Not used for more than 90 days", "1 device")
	if slices.Contains(app.Texts(), "Old Tablet") {
		t.Fatal("inactive devices should start collapsed")
	}
	app.Press("text:1 device")
	app.Settle()
	requireTexts(t, app, "Old Tablet")
}

func TestDeviceDetailsDialogOpensFromRow(t *testing.T) {
	t.Parallel()
	_, app := newDevicesTestApp(t)
	app.Press("label:Phone")
	app.Settle()
	requireTexts(t, app, "Session ID", "PHONE", "Verification", "Unverified", "IP Address", "192.0.2.1")
}

func TestCurrentDeviceDetailsFollowTrustChain(t *testing.T) {
	t.Parallel()
	a, app := newDevicesTestApp(t, func(a *App) {
		a.store.WithLock(func(st *state.Store) {
			st.Account.DeviceID = "CUR"
			st.Account.TrustChain = state.MatrixTrustChain{
				Loaded: true, MasterKey: "master", FirstMasterKey: "master", SelfSigningKey: "signer", DeviceKey: "device",
				SelfSigningSignature: state.SignatureValid, DeviceSignature: state.SignatureMissing, MasterKeyDeviceSignature: state.SignatureValid,
			}
		})
	})
	app.Press("label:Laptop")
	app.Settle()
	app.Find(`role:dialog Laptop >> text:"Unverified"`)

	app.Post(func() {
		a.store.WithLock(func(st *state.Store) {
			st.Account.TrustChain.DeviceSignature = state.SignatureValid
		})
		a.NotifyStateChanged()
	})
	app.Settle()
	app.Find(`role:dialog Laptop >> text:"Verified"`)
}

func TestDeviceDetailsRename(t *testing.T) {
	t.Parallel()
	a, app := newDevicesTestApp(t)
	var gotID id.DeviceID
	var gotName string
	serviceFor(a).RenameOwnDeviceFn = func(_ context.Context, deviceID id.DeviceID, name string) error {
		gotID, gotName = deviceID, name
		return nil
	}
	app.Press("label:Phone")
	app.Settle()
	app.Type("role:dialog Phone >> role:textbox", " 2 ")
	app.Press("id:device-save-name")
	waitUntil(t, app, "device renamed", func() bool { return gotName != "" })
	app.Settle()
	if gotID != "PHONE" || gotName != "Phone 2" {
		t.Fatalf("rename(%q, %q)", gotID, gotName)
	}
	if dev, _ := a.ownDevices.ownDevice("PHONE"); dev.DisplayName != "Phone 2" {
		t.Fatalf("listed name = %q", dev.DisplayName)
	}
}

func TestDeviceDetailsVerify(t *testing.T) {
	t.Parallel()
	a, app := newDevicesTestApp(t)
	started := make(chan struct{}, 1)
	serviceFor(a).StartSelfVerificationFn = func(context.Context) error {
		started <- struct{}{}
		return nil
	}

	app.Press("label:Laptop")
	app.Settle()
	if slices.Contains(app.Texts(), "Verify Device") {
		t.Fatal("this device should not offer verification")
	}
	a.dismissModal("device-details")
	app.Settle()

	app.Press("label:Unknown")
	app.Settle()
	if slices.Contains(app.Texts(), "Verify Device") {
		t.Fatal("a device without encryption keys should not offer verification")
	}
	a.dismissModal("device-details")
	app.Settle()

	app.Press("label:Phone")
	app.Settle()
	app.Press("text:Verify Device")
	waitUntil(t, app, "verification started", func() bool { return len(started) == 1 })
	if a.hasModal("device-details") {
		t.Fatal("device details should close when verification starts")
	}
}

func TestDeviceSignOutWithPassword(t *testing.T) {
	t.Parallel()
	var calls []*uia.Auth
	var gotIDs []id.DeviceID
	a, app := newDevicesTestApp(t, func(a *App) {
		serviceFor(a).DeleteOwnDevicesFn = func(_ context.Context, deviceIDs []id.DeviceID, auth *uia.Auth) error {
			calls = append(calls, auth)
			gotIDs = deviceIDs
			switch {
			case auth == nil:
				return &uia.RequiredError{Session: "S", PasswordFlow: true}
			case auth.Password != "pw":
				return &uia.RequiredError{Session: "S", PasswordFlow: true, Rejected: true}
			}
			return nil
		}
	})
	app.Press("label:Phone")
	app.Settle()
	app.Press("id:device-sign-out")
	app.Settle()
	requireTexts(t, app, "Phone will be signed out.")

	confirm := "id:device-sign-out-confirm"
	app.Press(confirm)
	waitUntil(t, app, "password asked", func() bool { return slices.Contains(app.Texts(), "Password") })

	app.Type("role:dialog Sign Out Devices? >> role:textbox", "bad")
	app.Press(confirm)
	waitUntil(t, app, "rejected", func() bool { return slices.Contains(app.Texts(), "Authentication failed") })

	app.Type("role:dialog Sign Out Devices? >> role:textbox", "pw")
	app.Press(confirm)
	waitUntil(t, app, "signed out", func() bool { return !a.hasModal("device-sign-out") })
	if len(calls) != 3 || calls[2].Session != "S" || calls[2].Password != "pw" || !slices.Equal(gotIDs, []id.DeviceID{"PHONE"}) {
		t.Fatalf("calls = %+v, ids = %v", calls, gotIDs)
	}
	if a.hasModal("device-details") {
		t.Fatal("device details should close after sign-out")
	}
	if got := a.toastText.Get(); got != "Signed out 1 device" {
		t.Fatalf("toast = %q", got)
	}
}

func TestDeviceSignOutOthers(t *testing.T) {
	t.Parallel()
	var gotIDs []id.DeviceID
	_, app := newDevicesTestApp(t, func(a *App) {
		serviceFor(a).DeleteOwnDevicesFn = func(_ context.Context, deviceIDs []id.DeviceID, _ *uia.Auth) error {
			gotIDs = deviceIDs
			return nil
		}
	})
	app.Press("text:Sign Out of Other Devices")
	app.Settle()
	requireTexts(t, app, "3 devices will be signed out.")
	app.Press("id:device-sign-out-confirm")
	waitUntil(t, app, "signed out", func() bool { return gotIDs != nil })
	if !slices.Equal(gotIDs, []id.DeviceID{"PHONE", "NOSEEN", "OLD"}) {
		t.Fatalf("ids = %v", gotIDs)
	}
}

func TestDeviceSignOutOpensAccountManagement(t *testing.T) {
	t.Parallel()
	_, app := newDevicesTestApp(t, func(a *App) {
		serviceFor(a).AccountManagementFn = func(context.Context) (*mxmodel.AccountManagement, error) {
			return &mxmodel.AccountManagement{
				URI:     "https://auth.example.org/account",
				Actions: []mxmodel.AccountManagementAction{matrix.AccountManagementActionDeviceDelete, matrix.AccountManagementActionDeviceList},
			}, nil
		}
		serviceFor(a).DeleteOwnDevicesFn = func(context.Context, []id.DeviceID, *uia.Auth) error {
			t.Fatal("OAuth 2.0 servers must not get delete requests")
			return nil
		}
	})
	app.Press("text:Sign Out of Other Devices")
	app.Settle()
	app.Press("label:Phone")
	app.Settle()
	app.Press("id:device-sign-out")
	app.Settle()
	want := []string{
		"https://auth.example.org/account?action=org.matrix.devices_list",
		"https://auth.example.org/account?action=org.matrix.device_delete&device_id=PHONE",
	}
	if !slices.Equal(app.OpenedURLs, want) {
		t.Fatalf("opened = %v", app.OpenedURLs)
	}
}

func TestDeviceDetailsActionsFitOnNarrowAndroidPhone(t *testing.T) {
	t.Parallel()
	st := state.NewStore()
	st.WithLock(func(s *state.Store) {
		s.Account = state.AccountState{Initialized: true, LoggedIn: true, Verified: true, UserID: "@alice:example.org", SyncStatus: "ok"}
	})
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	a.nowFn = func() time.Time { return devicesTestNow }
	serviceFor(a).GetOwnDevicesFn = func(context.Context) ([]mxmodel.OwnDeviceInfo, error) { return devicesTestList(), nil }
	serviceFor(a).AccountManagementFn = func(context.Context) (*mxmodel.AccountManagement, error) { return nil, nil }
	env := core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone, Locale: "en-US"}
	app := nsgotest.Start(t, a.Root, nsgotest.Size(360, 800), nsgotest.Environment(env))
	app.Advance(0)
	a.openSettingsTab("devices")
	waitUntil(t, app, "devices loaded", func() bool { return !a.ownDevices.loading.GetUntracked() })
	app.Settle()

	app.Press("label:Phone")
	app.Settle()

	signOutView := app.Find("id:device-sign-out")
	dialog := enclosingDialogBounds(t, signOutView)
	verify := app.Find("role:button Verify Device").WindowFrame()
	signOut := signOutView.WindowFrame()
	inset := a.uiPt(20)

	for _, tc := range []struct {
		name  string
		frame core.Bounds
	}{
		{"Verify Device", verify},
		{"Sign Out", signOut},
	} {
		if tc.frame.Origin.X < dialog.Origin.X+inset || tc.frame.Origin.X+tc.frame.Size.Width > dialog.Origin.X+dialog.Size.Width-inset {
			t.Fatalf("%s frame %+v overflows dialog content area (dialog=%+v inset=%v)", tc.name, tc.frame, dialog, inset)
		}
	}
	if signOut.Origin.Y < verify.Origin.Y+verify.Size.Height {
		t.Fatalf("expected Sign Out (%+v) to wrap below Verify Device (%+v) on 360dp Android", signOut, verify)
	}
}

func TestDeviceDetailsActionsStaySideBySideOnDesktop(t *testing.T) {
	t.Parallel()
	_, app := newDevicesTestApp(t)
	app.Press("label:Phone")
	app.Settle()

	signOutView := app.Find("id:device-sign-out")
	dialog := enclosingDialogBounds(t, signOutView)
	verify := app.Find("role:button Verify Device").WindowFrame()
	signOut := signOutView.WindowFrame()
	if verify.Origin.Y != signOut.Origin.Y {
		t.Fatalf("expected side-by-side buttons on desktop: verify=%+v signOut=%+v", verify, signOut)
	}
	if signOut.Origin.X < verify.Origin.X+verify.Size.Width {
		t.Fatalf("buttons overlap on desktop: verify=%+v signOut=%+v", verify, signOut)
	}
	if verify.Origin.X < dialog.Origin.X || signOut.Origin.X+signOut.Size.Width > dialog.Origin.X+dialog.Size.Width {
		t.Fatalf("buttons overflow desktop dialog: verify=%+v signOut=%+v dialog=%+v", verify, signOut, dialog)
	}
}

func enclosingDialogBounds(t *testing.T, v *nsgotest.View) core.Bounds {
	t.Helper()
	for cur := v.Parent; cur != nil; cur = cur.Parent {
		if cur.Props.Role == core.RoleDialog {
			return cur.WindowFrame()
		}
	}
	t.Fatal("no enclosing dialog found")
	return core.Bounds{}
}

func TestDeviceSignOutHiddenWhenUnknown(t *testing.T) {
	t.Parallel()
	_, app := newDevicesTestApp(t, func(a *App) {
		serviceFor(a).AccountManagementFn = func(context.Context) (*mxmodel.AccountManagement, error) {
			return nil, errors.New("network down")
		}
	})
	if slices.Contains(app.Texts(), "Sign Out of Other Devices") {
		t.Fatal("sign-out must stay hidden until the server's OAuth 2.0 support is known")
	}
}
