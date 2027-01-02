// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/updater"

	"crychic"
	"crychic/internal/config"
	"crychic/internal/state"
)

func offerUpdate(a *App) {
	r := updater.Release{Version: "canary-20270101.000000-aaaaaaa", Notes: updater.Notes{Markdown: "### Features\n- **ui:** One\n- Two\n- Three\n- Four\n- Five\n- Six\n- Seven\n"}}
	a.update.offer.Set(&updater.Update{Release: r, Releases: []updater.Release{r}, Size: 23 << 20})
}

// A found update marks the downloads button without stretching its icon and heads the downloads list.
func TestFoundUpdateIsListedWithDownloads(t *testing.T) {
	t.Parallel()
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), loggedInStoreForI18nTest())
	app := nsgotest.Start(t, a.Root, nsgotest.Size(1000, 900), nsgotest.Idiom(core.IdiomDesktop))
	app.Settle()
	if app.Exists("id:sidebar-update-badge") {
		t.Fatal("badge without an update")
	}
	dlBtn := app.Find("id:sidebar-transfers")
	if b := dlBtn.Bounds().Size; b.Width != 32 || b.Height != 32 {
		t.Fatalf("downloads button size = %v, want 32x32", b)
	}
	if len(dlBtn.Children) != 1 || dlBtn.Children[0].Bounds().Size != (core.Size{Width: 16, Height: 16}) {
		t.Fatalf("downloads icon size = %v, want 16x16", dlBtn.Children[0].Bounds().Size)
	}

	offerUpdate(a)
	app.Settle()
	badge := app.Find("id:sidebar-update-badge")
	btnBox, badgeBox := dlBtn.Bounds(), badge.Bounds()
	if badgeBox.Origin.X < btnBox.Origin.X || badgeBox.Origin.Y < btnBox.Origin.Y ||
		badgeBox.Origin.X+badgeBox.Size.Width > btnBox.Origin.X+btnBox.Size.Width ||
		badgeBox.Origin.Y+badgeBox.Size.Height > btnBox.Origin.Y+btnBox.Size.Height {
		t.Fatalf("update badge %+v overflows downloads button %+v", badgeBox, btnBox)
	}
	if dlBtn.Children[0].Bounds().Size != (core.Size{Width: 16, Height: 16}) {
		t.Fatalf("downloads icon stretched with badge: %v", dlBtn.Children[0].Bounds().Size)
	}

	a.downloadsOpen.Set(true)
	app.Settle()
	app.Find("id:downloads-update")
	app.Find(`id:downloads-update >> text:"Download"`)
	if app.Exists(`id:downloads-update >> text:"0 B"`) {
		t.Fatal("unexpected 0 B in update row")
	}

	// Page-only updates (Size == 0) never show "0 B" and open their release page.
	a.update.offer.Set(&updater.Update{
		Release: updater.Release{Version: "v0.9.0", Page: "https://example.org/release"},
	})
	app.Settle()
	if app.Exists(`id:downloads-update >> text:"0 B"`) {
		t.Fatal("page-only update rendered 0 B")
	}
}

func TestTruncateNotesDocument(t *testing.T) {
	t.Parallel()
	doc := textview.ParseWith("### Features\n\n- One\n- Two\n- Three\n\n### Fixes\n\n- Four\n", textview.Options{NoHTML: true})
	short, truncated := truncateNotesDocument(doc, 5)
	if !truncated {
		t.Fatal("expected truncation")
	}
	// Cutoff lands right on the second heading; orphan heading must be dropped.
	if got := len(short.Blocks); got != 2 {
		t.Fatalf("kept blocks = %d, want 2 (no orphan heading)", got)
	}
}

// The details close Downloads (no stacked modals), render Markdown notes, and fold long notes until asked.
func TestUpdateDetailsFoldLongNotes(t *testing.T) {
	t.Parallel()
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), loggedInStoreForI18nTest())
	app := nsgotest.Start(t, a.Root, nsgotest.Size(1000, 900), nsgotest.Idiom(core.IdiomDesktop))
	offerUpdate(a)
	a.downloadsOpen.Set(true)
	app.Settle()
	app.Press("id:downloads-update")
	app.Settle()
	if a.downloadsOpen.GetUntracked() {
		t.Fatal("downloads dialog stayed open under update details")
	}
	app.Find(`role:dialog >> text:"canary-20270101.000000-aaaaaaa"`)
	if app.Exists(`text:"Six"`) {
		t.Fatal("long notes shown unfolded")
	}
	app.Press(`text:"Show All"`)
	app.Settle()
	app.Find(`text:"Seven"`)
}

func startUpdateDownload(t *testing.T) (*App, *nsgotest.App, chan struct{}) {
	t.Helper()
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), loggedInStoreForI18nTest())
	app := nsgotest.Start(t, a.Root, nsgotest.Size(1000, 900), nsgotest.Idiom(core.IdiomDesktop), nsgotest.Environment(core.Environment{OS: core.OSLinux}))
	app.Update = func(bool) core.UpdateCheck {
		return core.UpdateCheck{
			Version: "1.1", Download: "https://example.org/update.deb", Size: 1000,
			Releases: []core.UpdateRelease{{Version: "1.1", Notes: []core.UpdateNotes{{Text: "- One\n- Two\n- Three\n- Four\n- Five\n- Six\n- Seven"}}}},
		}
	}
	finish := make(chan struct{})
	app.DownloadUpdate = func(ctx context.Context, _ core.UpdateCheck, progress func(int64, int64)) error {
		progress(400, 1000)
		select {
		case <-finish:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	a.rootCx.Post(func() { a.checkForUpdate(a.rootCx, false) })
	app.Settle()
	app.Press(`text:"Show All"`)
	app.Press(`role:dialog >> text:"Download"`)
	app.WaitUntil(5*time.Second, func() bool { return updater.Status(a.rootCx).Loaded == 400 })
	app.Find(`role:dialog >> text:"400 B / 1000 B (40%)"`)
	app.Find(`role:dialog >> text:"Seven"`)
	if a.downloadsOpen.GetUntracked() {
		t.Fatal("download opened transfers")
	}
	return a, app, finish
}

func TestUpdateDetailsStayOpenThroughInstall(t *testing.T) {
	t.Parallel()
	a, app, finish := startUpdateDownload(t)
	a.activeCall.Set(state.ActiveCall{Phase: state.CallConnected})
	close(finish)
	app.WaitUntil(5*time.Second, func() bool { return app.Exists(`role:dialog >> text:"Restart Now"`) })
	app.Find(`role:dialog >> text:"Seven"`)
	if a.toastText.GetUntracked() != "" || a.activeModals.Get() != 1 {
		t.Fatal("download completion duplicated the visible update details")
	}
	if app.Enabled(`text:"Restart Now"`) {
		t.Fatal("restart enabled during a call")
	}
	a.activeCall.Set(state.ActiveCall{})
	app.Settle()
	app.InstallPackage = func(string) error { return errors.New("install cancelled") }
	app.Press(`text:"Restart Now"`)
	app.WaitUntil(5*time.Second, func() bool { return a.toastText.GetUntracked() == "Could not install the update" })
	app.Find(`role:dialog >> text:"Seven"`)
	app.InstallPackage = nil
	app.Press(`text:"Restart Now"`)
	app.WaitUntil(5*time.Second, func() bool { return app.Restarts == 1 })
	if len(app.Installs) != 2 || a.update.detailOpen.GetUntracked() {
		t.Fatal("retry did not finish the update")
	}
}

func TestCloseUpdateDetailsDuringDownload(t *testing.T) {
	prev := crychic.Channel
	crychic.Channel = "canary"
	t.Cleanup(func() { crychic.Channel = prev })
	a, app, finish := startUpdateDownload(t)
	app.Press(`role:dialog >> label:"Close"`)
	a.openSettingsTab("about")
	app.Settle()
	app.Press("id:settings-update-check")
	app.Find(`role:dialog >> text:"Download in Background"`)
	if a.downloadsOpen.GetUntracked() {
		t.Fatal("about opened transfers instead of the download in progress")
	}
	close(finish)
	app.WaitUntil(5*time.Second, func() bool { return app.Exists(`role:dialog >> text:"Install on Quit"`) })
	app.Press(`label:"Update Ready" >> label:"Close"`)
	app.RequestQuit(false)
	if len(app.Installs) != 0 {
		t.Fatal("closing the dialog scheduled an install")
	}
}

func TestBackgroundUpdateReturnsThroughTransfers(t *testing.T) {
	t.Parallel()
	a, app, finish := startUpdateDownload(t)
	app.Press(`text:"Download in Background"`)
	app.Settle()
	close(finish)
	app.WaitUntil(5*time.Second, func() bool { return a.toastText.GetUntracked() == "Update Ready" })
	if app.Exists("role:dialog") || len(app.Installs) != 0 {
		t.Fatal("background download prompted or installed without a user action")
	}
	app.Press("id:sidebar-transfers")
	app.Press("id:downloads-update")
	app.Find(`role:dialog >> text:"Seven"`)
	app.Press(`text:"Install on Quit"`)
	app.Settle()
	if app.Exists("role:dialog") || len(app.Installs) != 0 {
		t.Fatal("install on quit left a dialog open or installed immediately")
	}
	app.RequestQuit(false)
	if len(app.Installs) != 1 || app.Restarts != 0 {
		t.Fatal("expected one install without restart on quit")
	}
}
