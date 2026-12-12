// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"crychic/internal/locales"
	"crychic/internal/matrix"
	"crychic/internal/state"
)

func TestStickersAndPersonalCollectionSettings(t *testing.T) {
	for _, width := range []int{390, 1100} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			app, _, driver := newInviteTestApp(t, width, 740, nil)
			app.openSettingsTab("stickers")
			driver.Settle()
			if width < 600 {
				driver.Press("text:Stickers & Emoji")
				driver.Settle()
			}
			driver.Find("text:Subscribed")
			driver.Find("text:No subscribed packs yet.")
			if driver.Exists("id:personal-sticker-list") {
				t.Fatal("personal list already mounted on subscribed tab")
			}
			driver.Press("text:Personal")
			driver.Settle()
			driver.Find("text:No saved items yet.")
			driver.Press("text:Subscribed")
			driver.Settle()
			driver.Find("text:No subscribed packs yet.")
		})
	}
}

func TestPersonalStickerCollectionSearchAndRemove(t *testing.T) {
	app := &App{}
	var items *core.Signal[[]state.CustomEmoji]
	var initial []state.CustomEmoji
	for i := range 1200 {
		initial = append(initial, state.CustomEmoji{Shortcode: fmt.Sprintf("cat_%04d", i), Body: fmt.Sprintf("Cat %04d", i)})
	}
	initial[1199].Body = "Waving cat"
	driver := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		items = core.NewSignalFunc(cx, initial, slices.Equal)
		return app.imagePackItemsView(cx, "personal-sticker-list", func() string { return locales.ImagePackPersonalEmpty(cx) }, items.Get, func(item state.CustomEmoji, done func(error)) {
			items.Set(slices.DeleteFunc(slices.Clone(items.Get()), func(current state.CustomEmoji) bool { return item.Shortcode == current.Shortcode }))
			done(nil)
		})
	}, nsgotest.Size(390, 520))
	driver.Settle()
	driver.Find("text::cat_0000:")
	driver.Type("label:Search stickers", "waving")
	driver.Settle()
	driver.Find("text::cat_1199:")
	driver.RightClick("text::cat_1199:")
	driver.Settle()
	driver.Press("label:Remove cat_1199")
	driver.Settle()
	driver.Find("text:No matching stickers")
	if len(items.Get()) != 1199 {
		t.Fatal("remove did not update collection")
	}
	driver.Press("label:Clear filter")
	driver.Settle()
	driver.Type("label:Search stickers", ":cat_0760:")
	driver.Settle()
	driver.Find("label:Cat 0760 (:cat_0760:)")
}

func TestSubscribedPackRowClickAndHideIsolation(t *testing.T) {
	a, _, _ := newInviteTestApp(t, 600, 300, nil)
	opened := 0
	pack := matrix.ImagePackSubscription{
		RoomID:    "!cats:example.org",
		StateKey:  "cats",
		Name:      "Cats",
		RoomName:  "Cat Room",
		Count:     3,
		Available: true,
	}
	driver := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		a.rev = core.NewSignal[uint64](cx, 0)
		return a.adwBoxedList(cx, a.subscribedPackRow(cx, pack, func() { opened++ }))
	}, nsgotest.Size(600, 300))
	driver.Settle()
	driver.Press("label:Hide from picker")
	driver.Settle()
	if opened != 0 {
		t.Fatalf("pressing Hide button also opened pack preview (%d)", opened)
	}
	if !isStickerPackHidden(a.prefsStore.Get().HiddenStickerPacks, pack.RoomID, pack.StateKey) {
		t.Fatal("pack was not hidden")
	}
	driver.Press("text:Cats")
	driver.Settle()
	if opened != 1 {
		t.Fatalf("pressing pack row did not open pack preview (%d)", opened)
	}
}
