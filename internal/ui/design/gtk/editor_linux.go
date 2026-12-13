// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package gtk

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/ebitengine/purego"
	"github.com/nsgo-dev/nsgo/core"

	"pingwink/internal/appearance"
	paint "pingwink/internal/ui/foundation/color"
)

var nativeEditors = core.NewKey[func(func())]("pingwink.nativeEditors", nil)

// EnableNativeEditors is a desktop-window capability, not part of the
// design inherited by a separately mounted preview.
func EnableNativeEditors(cx *core.Scope) { nativeEditors.Provide(cx, appearance.PostGTK) }

func bindEditor(cx *core.Scope, input *core.Input) {
	post := nativeEditors.Use(cx)
	if post == nil {
		return
	}
	focused := core.NewSignal(cx, false)
	enter, leave := input.OnFocus, input.OnBlur
	input.OnFocus = func() {
		focused.Set(true)
		if enter != nil {
			enter()
		}
	}
	input.OnBlur = func() {
		focused.Set(false)
		if leave != nil {
			leave()
		}
	}
	cx.Effect(func() {
		if !focused.Get() {
			return
		}
		window, ok := cx.Env().NativeWindow()
		if !ok && cx.Env().Lifecycle() != core.LifecycleActive {
			return
		}
		colors := Colors(cx)
		cx.Cleanup(applyEditor(post, loadEditors, window, colors))
	})
}

// Only immutable paint values and a window identity cross to GLib.
// The queue is ordered, so even disposal during installation releases it.
func applyEditor(post func(func()), api func() *editorAPI, window core.NativeHandle, colors paint.Surfaces) func() {
	var cancelled atomic.Bool
	var remove func() // GLib only
	post(func() {
		if !cancelled.Load() {
			remove = api().install(window, colors)
		}
	})
	return func() {
		if cancelled.Swap(true) {
			return
		}
		post(func() {
			if remove != nil {
				remove()
			}
		})
	}
}

// nsgo gives each editor a process-wide number. Its display provider
// resets descendant styling, including the menu's background and spacing.
func editorCSS(name string, p paint.Surfaces) string {
	digits, ok := strings.CutPrefix(name, "nsgo-input-")
	n, err := strconv.ParseUint(digits, 10, 64)
	if !ok || err != nil || n == 0 || strconv.FormatUint(n, 10) != digits {
		return ""
	}
	var b strings.Builder
	rule := func(target, style string, args ...any) {
		b.WriteString("#" + name + " " + target + " { ")
		fmt.Fprintf(&b, style, args...)
		b.WriteString(" }\n")
	}
	rule("selection", "background-color:#%08x; color:#%08x;", uint32(p.Selection), uint32(p.Text))
	rule("popover contents", "background-color:#%08x; padding:6px; border-radius:12px;", uint32(p.Popup))
	rule("popover modelbutton", "padding:6px 12px; min-height:24px; border-radius:6px;")
	for _, state := range []struct {
		selector  string
		fill, ink core.Color
	}{
		{"", 0, p.Text},
		{":hover", p.Hover, p.Text},
		{":focus-visible", p.Hover, p.Text},
		{":active", p.Active, p.Text},
		{":disabled", 0, p.Secondary},
	} {
		item := "popover modelbutton" + state.selector
		rule(item, "background-color:#%08x; color:#%08x; opacity:1;", uint32(state.fill), uint32(state.ink))
		rule(item+" label", "color:#%08x; opacity:1;", uint32(state.ink))
		rule(item+" accelerator", "color:#%08x; background-color:transparent; margin:0 12px; opacity:1;", uint32(state.ink))
	}
	rule("popover modelbutton:focus-visible", "outline:2px solid #%08x; outline-offset:-2px;", uint32(p.Focus))
	return b.String()
}

type editorAPI struct {
	windows                              func() uintptr
	count                                func(uintptr) uint32
	item                                 func(uintptr, uint32) uintptr
	active                               func(uintptr) int32
	surface, xid, focus, parent, display func(uintptr) uintptr
	name                                 func(uintptr) string
	create                               func() uintptr
	load                                 func(uintptr, string)
	add                                  func(uintptr, uintptr, uint32)
	remove                               func(uintptr, uintptr)
	unref                                func(uintptr)
}

var loadEditors = sync.OnceValue(func() *editorAPI {
	lib, err := purego.Dlopen("libgtk-4.so.1", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return nil
	}
	g := &editorAPI{}
	for _, binding := range []struct {
		name string
		fn   any
	}{
		{"gtk_window_get_toplevels", &g.windows},
		{"g_list_model_get_n_items", &g.count},
		{"g_list_model_get_item", &g.item},
		{"gtk_window_is_active", &g.active},
		{"gtk_native_get_surface", &g.surface},
		{"gtk_window_get_focus", &g.focus},
		{"gtk_widget_get_parent", &g.parent},
		{"gtk_widget_get_display", &g.display},
		{"gtk_widget_get_name", &g.name},
		{"gtk_css_provider_new", &g.create},
		{"gtk_css_provider_load_from_string", &g.load},
		{"gtk_style_context_add_provider_for_display", &g.add},
		{"gtk_style_context_remove_provider_for_display", &g.remove},
		{"g_object_unref", &g.unref},
	} {
		addr, err := purego.Dlsym(lib, binding.name)
		if err != nil {
			_ = purego.Dlclose(lib)
			return nil
		}
		purego.RegisterFunc(binding.fn, addr)
	}
	if addr, err := purego.Dlsym(lib, "gdk_x11_surface_get_xid"); err == nil {
		purego.RegisterFunc(&g.xid, addr)
	}
	return g
})

// On X11 require the exact XID even if some other window is active.
// Wayland supplies no handle, so only a unique active window qualifies.
func (g *editorAPI) owner(w uintptr, window core.NativeHandle) bool {
	if window.Handle == 0 {
		return window.Kind == core.NativeHandleNone && g.active(w) != 0
	}
	if window.Kind != core.NativeHandleX11 || g.xid == nil {
		return false
	}
	s := g.surface(w)
	return s != 0 && g.xid(s) == window.Handle
}

func (g *editorAPI) install(window core.NativeHandle, colors paint.Surfaces) func() {
	if g == nil {
		return nil
	}
	list := g.windows()
	if list == 0 {
		return nil
	}
	var target uintptr
	for i := range g.count(list) {
		w := g.item(list, i)
		if w == 0 {
			continue
		}
		if !g.owner(w, window) {
			g.unref(w)
			continue
		}
		if target != 0 {
			g.unref(w)
			g.unref(target)
			return nil
		}
		target = w
	}
	if target == 0 {
		return nil
	}
	defer g.unref(target)
	// GtkEntry focuses its inner GtkText, whereas GtkTextView owns focus.
	for widget := g.focus(target); widget != 0 && widget != target; widget = g.parent(widget) {
		css := editorCSS(g.name(widget), colors)
		if css == "" {
			continue
		}
		display := g.display(widget)
		if display == 0 {
			return nil
		}
		provider := g.create()
		if provider == 0 {
			return nil
		}
		g.load(provider, css)
		g.add(display, provider, 801) // immediately above nsgo's editor reset
		return func() { g.remove(display, provider); g.unref(provider) }
	}
	return nil
}
