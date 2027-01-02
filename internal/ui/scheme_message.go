// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"cmp"
	"context"
	"crychic/internal/config"
	"crychic/internal/locales"
	"crychic/internal/state"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
	"crychic/internal/ui/schemes"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

// isSchemeAttachment reports whether m is a readable .crychic_theme.yaml file message.
func isSchemeAttachment(m *state.Message) bool {
	if !isAttachmentMessage(m) || m.DecryptionError != "" || m.MsgType != string(event.MsgFile) {
		return false
	}
	name := strings.TrimSpace(cmp.Or(m.MediaFilename, m.Body))
	return strings.HasSuffix(strings.ToLower(name), theme.SchemeFileExt)
}

func (a *App) isSchemeImporting(mxc id.ContentURIString) bool {
	if mxc == "" || a.schemeImports == nil {
		return false
	}
	return a.schemeImports.Get()[mxc]
}

func (a *App) setSchemeImporting(mxc id.ContentURIString, active bool) {
	if mxc == "" || a.schemeImports == nil {
		return
	}
	cur := a.schemeImports.GetUntracked()
	next := make(map[id.ContentURIString]bool, len(cur)+1)
	for k, v := range cur {
		next[k] = v
	}
	if active {
		next[mxc] = true
	} else {
		delete(next, mxc)
	}
	a.schemeImports.Set(next)
}

// importSchemeFromMessage fetches a shared .crychic_theme.yaml attachment within
// schemes.MaxFileBytes, validates and saves it, and applies it when readable.
func (a *App) importSchemeFromMessage(cx *core.Scope, m *state.Message) {
	if !isSchemeAttachment(m) {
		return
	}
	mxc := m.MediaMXC
	if a.isSchemeImporting(mxc) {
		return
	}
	if m.MediaSize > schemes.MaxFileBytes {
		a.showToast(locales.AppearanceSchemeInvalid(cx))
		return
	}
	mgr := a.mediaManager()
	if mgr == nil {
		return
	}
	encFile, host := m.MediaFile, a.schemeHost()
	a.setSchemeImporting(mxc, true)
	kit.RunScopedOpResult(a.chatRootScope(), kit.ScopedOpResultOptions[[]byte]{
		CancelOnDispose: true,
		Finally:         func() { a.setSchemeImporting(mxc, false) },
		Guard:           a.sameMatrix(a.matrix),
		Work: func(ctx context.Context) ([]byte, error) {
			return mgr.FetchBoundedBytes(ctx, mxc, encFile, schemes.MaxFileBytes)
		},
		OnDone: func(data []byte, err error) {
			if cx.Disposed() {
				return
			}
			if err != nil {
				host.ShowImportError(cx, err)
				return
			}
			vs, err := host.ImportBytes(data)
			if err != nil {
				host.ShowImportError(cx, err)
				return
			}
			host.ApplyImported(cx, vs, a.isDark(cx))
		},
	})
}

// schemeImportRow renders the flat action row/button shown on .crychic_theme.yaml
// attachments with an in-place spinner while fetching.
func (a *App) schemeImportRow(cx *core.Scope, msgAt func() *state.Message, textScale func() float32, compact bool) core.Node {
	importing := func() bool {
		m := msgAt()
		return m != nil && a.isSchemeImporting(m.MediaMXC)
	}
	label := func() string { return locales.AppearanceImportSchemeAction(cx) }
	pad := kit.EdgesXY(kit.Pt(cx, 11), kit.Pt(cx, 7))
	var radius core.Points
	var margin core.Edges
	if compact {
		pad = kit.EdgesXY(kit.Pt(cx, 10), kit.Pt(cx, 6))
		radius = kit.Pt(cx, 8)
		margin = core.Edges{Left: kit.Pt(cx, 46), Bottom: kit.Pt(cx, 4)}
	}
	return core.View{
		Role:      core.RoleButton,
		LabelFunc: label,
		OnPress:   func(core.PressEvent) { a.importSchemeFromMessage(cx, msgAt()) },
		StyleFunc: func() core.Style {
			p := a.roles()
			return core.Style{
				Direction:    core.Row,
				AlignItems:   core.AlignCenter,
				Gap:          kit.Pt(cx, 7),
				Padding:      pad,
				Margin:       margin,
				CornerRadius: radius,
				Cursor:       core.CursorPointer,
				Hover:        &core.Style{Background: p.Hover},
				Active:       &core.Style{Background: p.Active},
			}
		},
		Children: []core.Node{
			core.Show{
				When: importing,
				Then: func(*core.Scope) core.Node {
					return nsui.Spinner{Size: kit.Pt(cx, 13), LineWidth: kit.Pt(cx, 1.8), Tint: func() core.Color { return a.roles().Accent }}
				},
				Else: func(*core.Scope) core.Node {
					return core.Icon{
						SVG: lucide.Palette(),
						StyleFunc: func() core.Style {
							return core.Style{FontSize: kit.ScalePt(kit.Pt(cx, 14), textScale()), Color: a.roles().TextSecondary}
						},
					}
				},
			},
			core.Text{
				ContentFunc: label,
				MaxLines:    1,
				StyleFunc: func() core.Style {
					return core.Style{
						FontSize:   kit.ScalePt(kit.Pt(cx, 12.5), textScale()),
						FontWeight: core.FontWeightMedium,
						Color:      a.roles().Text,
					}
				},
			},
		},
	}
}

func (a *App) schemeHost() schemes.Host {
	return schemes.Host{
		ConfigDir: a.dirs.Config,
		Schemes:   a.schemes,
		Active:    a.activeSchemes,
		Variant:   a.variant,
		Look:      a.look,
		IsDark:    a.isDark,
		Chosen: func(dark bool) string {
			chosen := a.lightScheme
			if dark {
				chosen = a.darkScheme
			}
			if chosen == nil {
				return ""
			}
			return chosen.Get()
		},
		SetScheme:   a.setScheme,
		Contrast:    func() config.Contrast { return a.contrast.Get() },
		SetContrast: a.setContrast,
		Locked:      a.settingLocked,
		LockedRow:   a.lockedSettingRow,
		Lockable:    a.lockable,
		Share: func(name, subtitle string, data []byte) {
			a.openForwardDialog(&forwardRequest{
				EvtTypes: []string{event.EventMessage.Type},
				File:     &shareFileRequest{Name: name, MIME: "text/yaml", Subtitle: subtitle, Data: data},
			})
		},
		Toast: a.showToast,
	}
}
