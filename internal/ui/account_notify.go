// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"crychic/internal/backend"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"crychic/internal/locales"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/ui/kit"
)

// accountNotifyGroups renders the notification settings every device of the
// account shares. A change shows at once and stays shown until the writes
// it started finish and the rules are read back.
func (a *App) accountNotifyGroups(cx *core.Scope) []core.Node {
	pending := core.NewSignal[*mxmodel.AccountNotifySettings](cx, nil)
	inflight := 0
	current := func() mxmodel.AccountNotifySettings {
		if p := pending.Get(); p != nil {
			return *p
		}
		a.observeService()
		if a.matrix == nil {
			return mxmodel.AccountNotifySettings{}
		}
		return a.matrix.AccountNotifySettings()
	}
	muted := func() bool { return current().Muted }
	apply := func(edit func(*mxmodel.AccountNotifySettings)) {
		if a.matrix == nil {
			return
		}
		next := current()
		edit(&next)
		if a.runMatrixOp(cx, matrixOp{
			Work: func(ctx context.Context, svc backend.Service) error {
				return svc.SetAccountNotifySettings(ctx, next)
			},
			Finally: func() {
				inflight--
				if inflight == 0 {
					pending.Set(nil)
				}
			},
			ErrToast: locales.RoomNotifyUpdateFailed,
		}) {
			inflight++
			pending.Set(&next)
		}
	}
	switchRow := func(title func() string, checked func() bool, disabled func() bool, onChange func(bool)) core.Node {
		return a.adwSwitchRowFunc(cx, title, nil, checked, disabled, onChange)
	}
	levelRow := func(title func() string, all func(mxmodel.AccountNotifySettings) bool, set func(*mxmodel.AccountNotifySettings, bool)) core.Node {
		option := func(label func() string, wantAll bool) adwToggleOption {
			return adwToggleOption{
				LabelFunc: label,
				Active:    func() bool { return all(current()) == wantAll },
				OnPress: func() {
					if !muted() && all(current()) != wantAll {
						apply(func(s *mxmodel.AccountNotifySettings) { set(s, wantAll) })
					}
				},
			}
		}
		return core.View{
			StyleFunc: func() core.Style {
				st := core.Style{}
				if muted() {
					st.Opacity = core.Alpha(0.5)
				}
				return st
			},
			Children: []core.Node{
				a.adwTitledToggleRow(cx, title, []adwToggleOption{
					option(func() string { return locales.RoomNotifyAll(cx) }, true),
					option(func() string { return locales.RoomNotifyMentions(cx) }, false),
				}),
			},
		}
	}

	shared := kit.PreferencesGroup(cx, func() string { return locales.RoomNotifyAllDevices(cx) }, nil,
		switchRow(func() string { return locales.SettingsNotifAccount(cx) },
			func() bool { return !current().Muted }, nil,
			func(on bool) { apply(func(s *mxmodel.AccountNotifySettings) { s.Muted = !on }) }),
		levelRow(func() string { return locales.SettingsNotifGroupChats(cx) },
			func(s mxmodel.AccountNotifySettings) bool { return s.GroupsAll },
			func(s *mxmodel.AccountNotifySettings, v bool) { s.GroupsAll = v }),
		levelRow(func() string { return locales.SettingsNotifDirectMessages(cx) },
			func(s mxmodel.AccountNotifySettings) bool { return s.DMsAll },
			func(s *mxmodel.AccountNotifySettings, v bool) { s.DMsAll = v }),
		switchRow(func() string { return locales.SettingsNotifMentions(cx) },
			func() bool { return current().UserMentions }, muted,
			func(on bool) { apply(func(s *mxmodel.AccountNotifySettings) { s.UserMentions = on }) }),
		switchRow(func() string { return locales.SettingsNotifRoomMentions(cx) },
			func() bool { return current().RoomMentions }, muted,
			func(on bool) { apply(func(s *mxmodel.AccountNotifySettings) { s.RoomMentions = on }) }),
		switchRow(func() string { return locales.SettingsNotifInvitations(cx) },
			func() bool { return current().Invites }, muted,
			func(on bool) { apply(func(s *mxmodel.AccountNotifySettings) { s.Invites = on }) }),
		switchRow(func() string { return locales.SettingsNotifSoundDMs(cx) },
			func() bool { return current().SoundDMs }, muted,
			func(on bool) { apply(func(s *mxmodel.AccountNotifySettings) { s.SoundDMs = on }) }),
		switchRow(func() string { return locales.SettingsNotifSoundMentions(cx) },
			func() bool { return current().SoundMentions }, muted,
			func(on bool) { apply(func(s *mxmodel.AccountNotifySettings) { s.SoundMentions = on }) }),
	)

	newKeyword := core.NewSignal(cx, "")
	addKeyword := func() {
		kw := strings.TrimSpace(newKeyword.Get())
		if kw == "" || a.matrix == nil {
			return
		}
		if !mxmodel.ValidNotifyKeyword(kw) {
			a.showToast(locales.SettingsNotifKeywordSlash(cx))
			return
		}
		a.runMatrixOp(cx, matrixOp{
			Work: func(ctx context.Context, svc backend.Service) error {
				return svc.AddNotifyKeyword(ctx, kw)
			},
			ErrToast: locales.SettingsNotifKeywordAddFailed,
			OnOK: func() {
				if strings.TrimSpace(newKeyword.Get()) == kw {
					newKeyword.Set("")
				}
			},
		})
	}
	removeKeyword := func(kw string) {
		a.runMatrixOp(cx, matrixOp{
			Work: func(ctx context.Context, svc backend.Service) error {
				return svc.RemoveNotifyKeyword(ctx, kw)
			},
			ErrToast: locales.SettingsNotifKeywordRemoveFailed,
		})
	}
	keywordList := core.NewMemo(cx, func() string { return strings.Join(current().Keywords, "\x00") })
	keywords := core.Dynamic(func(cx *core.Scope) core.Node {
		joined := keywordList.Get()
		rows := []core.Node{
			switchRow(func() string { return locales.SettingsNotifKeywords(cx) },
				func() bool { return current().KeywordsOn },
				func() bool { return muted() || joined == "" },
				func(on bool) { apply(func(s *mxmodel.AccountNotifySettings) { s.KeywordsOn = on }) }),
		}
		if joined != "" {
			for _, k := range strings.Split(joined, "\x00") {
				kw := k
				rows = append(rows, a.adwActionRow(cx, kw, nil,
					kit.IconButton(cx, lucide.Trash, func() string { return locales.SettingsNotifKeywordRemove(cx) }, nil, func() { removeKeyword(kw) }), nil))
			}
		}
		rows = append(rows, a.adwEntryRowFunc(cx, func() string { return locales.SettingsNotifKeywordAdd(cx) }, nil, newKeyword, false, addKeyword))
		return kit.PreferencesGroup(cx, func() string { return locales.SettingsNotifKeywords(cx) }, nil, rows...)
	})
	return []core.Node{shared, keywords}
}
