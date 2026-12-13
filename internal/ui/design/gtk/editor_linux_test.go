// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package gtk

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	paint "pingwink/internal/ui/foundation/color"
)

func TestNativeEditorRulesBoundToOwner(t *testing.T) {
	p := paint.System(paint.SystemFacts{}).Light
	for _, bad := range []string{"", "nsgo-input-", "nsgo-input-0", "nsgo-input-001", "nsgo-input-+1", "nsgo-input-4-hint", "nsgo-input-3, *", "nsgo-input-６", "nsgo-input-18446744073709551616", "entry"} {
		if editorCSS(bad, p) != "" {
			t.Fatalf("unsafe selector %q", bad)
		}
	}
	p.Text = 0x456789ab
	for _, color := range []struct {
		value core.Color
		want  string
	}{
		{0x8899aaff, "#8899aaff"}, {0xdeadbe42, "#deadbe42"}, {0x00000000, "#00000000"},
	} {
		p.Selection = color.value
		css := editorCSS("nsgo-input-200", p)
		for line := range strings.Lines(css) {
			if !strings.HasPrefix(line, "#nsgo-input-200 ") || strings.Contains(line, ",") {
				t.Fatalf("unscoped rule: %s", line)
			}
		}
		for _, must := range []string{
			"selection { background-color:" + color.want + "; color:#456789ab;",
			"modelbutton:hover label { color:#456789ab;",
			"modelbutton:hover accelerator { color:#456789ab; background-color:transparent; margin:0 12px;",
		} {
			if !strings.Contains(css, must) {
				t.Errorf("missing %s", must)
			}
		}
	}
}

func TestNativeEditorProviderLifetime(t *testing.T) {
	pair := paint.System(paint.SystemFacts{})
	var queue []func()
	post := func(f func()) { queue = append(queue, f) }
	drain := func() {
		for _, f := range queue {
			f()
		}
		queue = nil
	}
	both := false
	var held, installed int
	var css string
	owners := map[uintptr]string{11: "nsgo-input-42", 22: "nsgo-input-57"}
	api := &editorAPI{
		windows: func() uintptr { return 8 },
		count:   func(uintptr) uint32 { return 2 },
		item:    func(_ uintptr, i uint32) uintptr { held++; return uintptr(i + 1) },
		active: func(w uintptr) int32 {
			if w == 1 || both {
				return 1
			}
			return 0
		},
		surface: func(w uintptr) uintptr { return 10 * w },
		xid:     func(s uintptr) uintptr { return 100 + s },
		focus:   func(w uintptr) uintptr { return 11*w - 1 },
		parent: func(widget uintptr) uintptr {
			if widget%11 == 10 {
				return widget + 1
			}
			return 0
		},
		name:    func(widget uintptr) string { return owners[widget] },
		display: func(uintptr) uintptr { return 90 },
		create:  func() uintptr { held++; return 91 },
		load:    func(_ uintptr, s string) { css = s },
		add: func(d, p uintptr, n uint32) {
			if d != 90 || p != 91 || n != 801 || installed != 0 {
				t.Fatal("invalid or overlapping install")
			}
			installed++
		},
		remove: func(d, p uintptr) {
			if d != 90 || p != 91 || installed != 1 {
				t.Fatal("invalid release")
			}
			installed--
		},
		unref: func(uintptr) { held-- },
	}
	x := core.NativeHandle{Kind: core.NativeHandleX11, Handle: 120}
	reject := func(w core.NativeHandle) {
		t.Helper()
		if api.install(w, pair.Light) != nil || held != 0 || installed != 0 {
			t.Fatal("unrelated window modified or leaked")
		}
	}
	reject(core.NativeHandle{Kind: core.NativeHandleX11, Handle: 999})
	reject(core.NativeHandle{Kind: core.NativeHandleWin32, Handle: 120})
	both = true
	reject(core.NativeHandle{})
	both = false
	owners[22] = "nsgo-input-2-hint"
	reject(x)
	owners[22] = "nsgo-input-57"
	load := func() *editorAPI { return api }
	cancel := applyEditor(post, load, x, pair.Dark)
	cancel()
	drain()
	if css != "" || held != 0 {
		t.Fatal("published late")
	}
	first := applyEditor(post, load, core.NativeHandle{}, pair.Light)
	drain()
	if held != 1 || installed != 1 || css != editorCSS(owners[11], pair.Light) {
		t.Fatal("wrong active owner")
	}
	first()
	first()
	second := applyEditor(post, load, x, pair.Dark)
	drain()
	if held != 1 || installed != 1 || css != editorCSS(owners[22], pair.Dark) {
		t.Fatal("wrong owner after focus change")
	}
	second()
	drain()
	if held != 0 || installed != 0 {
		t.Fatal("leaked provider or window")
	}
}

func TestNativeEditorFocusScope(t *testing.T) {
	for _, live := range []bool{false, true} {
		var dark, show *core.Signal[bool]
		calls, entered, left := 0, 0, 0
		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			if live {
				nativeEditors.Provide(cx, func(func()) { calls++ })
			}
			pair := paint.System(paint.SystemFacts{})
			dark = core.NewSignal(cx, false)
			show = core.NewSignal(cx, true)
			NewDesign(cx, func() paint.Pair { return pair }, dark.Get, func() bool { return false }).Attach(cx)
			return core.Show{When: show.Get, Then: func(cx *core.Scope) core.Node {
				text := core.NewSignal(cx, "")
				return Field(cx, core.Input{TestID: "field", Label: "Label", Value: text.Get, OnChange: text.Set, OnFocus: func() { entered++ }, OnBlur: func() { left++ }})
			}}
		})
		check := func(want int) {
			t.Helper()
			app.Settle()
			if !live {
				want = 0
			}
			if calls != want {
				t.Fatalf("live=%v dispatches %d want %d", live, calls, want)
			}
		}
		check(0)
		app.Type("id:field", "abc")
		app.Select("id:field", 1, 2)
		check(1)
		app.Post(func() { dark.Set(true) })
		check(3)
		if s := app.Find("id:field").Selection; s.Start != 1 || s.End != 2 {
			t.Fatal("changed selected range")
		}
		app.Post(func() { show.Set(false) })
		check(4)
		if entered != 1 || left != 1 {
			t.Fatalf("focus callbacks %d %d", entered, left)
		}
	}
}
