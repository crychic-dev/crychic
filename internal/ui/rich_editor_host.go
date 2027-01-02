// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"crychic/internal/matrix/mxmedia"
	"crychic/internal/state"
	"crychic/internal/ui/kit"
	"crychic/internal/ui/mediaview"
	"crychic/internal/ui/richedit"

	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"
)

func (a *App) resolveRichUserName(uid id.UserID, rid id.RoomID) string {
	if uid == "" {
		return ""
	}
	a.observeAccountState()
	return readMembers(a, func(st *state.Store) string {
		if rid != "" {
			for _, m := range st.Members[rid] {
				if m.UserID == uid && m.DisplayName != "" {
					return m.DisplayName
				}
			}
		}
		if st.Account.UserID == uid {
			return st.Account.DisplayName
		}
		return ""
	})
}

// resolveRichUser describes uid as a member of rid, with label for a name when
// it is not one.
func (a *App) resolveRichUser(uid id.UserID, rid id.RoomID, label string) richedit.Pill {
	pill := richedit.Pill{Name: label}
	a.observeAccountState()
	withMembersStore(a, func(st *state.Store) {
		if rid != "" {
			for _, m := range st.Members[rid] {
				if m.UserID == uid {
					if m.DisplayName != "" {
						pill.Name = m.DisplayName
					}
					pill.MXC, pill.ColorIndex, pill.Abbr = m.AvatarMXC, m.ColorIndex, m.Abbr
					return
				}
			}
		}
		if st.Account.UserID == uid {
			if pill.Name == "" {
				pill.Name = st.Account.DisplayName
			}
			pill.MXC = st.Account.AvatarMXC
		}
	})
	return pill
}

func (a *App) richEditorHost() richedit.Host {
	host := richedit.Host{
		UserName: a.resolveRichUserName,
		User:     a.resolveRichUser,
		Room: func(target, label string) richedit.Pill {
			r := a.resolveRoomTarget(target, label)
			return richedit.Pill{Known: r.known, IsSpace: r.isSpace, Name: r.name, Abbr: r.abbr, MXC: r.mxc, ColorIndex: r.colorIdx}
		},
		EmojiPacks: a.customEmojiPacks,
		EmojiPicker: func(cx *core.Scope, opts richedit.EmojiPicker) core.Node {
			return a.emojiPickerPanel(cx, emojiPickerOptions{
				RoomID: opts.RoomID, AllowCustomPacks: true, Width: opts.Width, Height: opts.Height,
				OnCancel: opts.OnCancel, OnBackspace: opts.OnBackspace, OnSelect: opts.OnSelect, OnSelectCustom: opts.OnSelectCustom,
			})
		},
		PillAvatar:       a.adwPillAvatar,
		UnknownRoomBadge: a.adwUnknownRoomPillBadge,
		Picture: func(cx *core.Scope, ref func() mxmedia.Ref, fallback func(*core.Scope) core.Node) core.Node {
			return a.mediaSource().Track(cx, ref, nil).View(mediaview.Spec{Fit: core.Contain, Style: kit.FillBox, Failed: fallback, Placeholder: fallback})
		},
		CodeStyle:    a.messageCodeStyle,
		DiagramTheme: a.diagramTheme,
		WindowWidth:  a.logicalWidth,
	}
	if a.composerMarkdownMode != nil {
		host.MarkdownMode, host.SetMarkdownMode = a.composerMarkdownMode.Get, a.setComposerMarkdownMode
	}
	return host
}
