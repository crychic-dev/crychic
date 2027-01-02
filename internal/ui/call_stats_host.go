// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"crychic/internal/locales"
	"crychic/internal/rtc"
	"crychic/internal/state"
	"crychic/internal/ui/callstats"
	"crychic/internal/ui/kit"

	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"
)

func (a *App) openCallStats() {
	presentPopup(a, "call-stats", struct{}{}, func(cx *core.Scope, _ func() struct{}, _ func()) kit.PopupSpec {
		return kit.PopupSpec{
			TitleFunc: func() string { return locales.CallStatsDialogTitle(cx) },
			Width:     a.uiPt(560),
			Height:    a.uiPt(600),
			Body: []core.Node{
				core.Show{
					When: func() bool { return a.hasModal("call-stats") },
					Then: func(cx *core.Scope) core.Node {
						return a.callStatsHost().DialogBody(cx)
					},
				},
			},
		}
	})
}

func (a *App) resolveCallPeerInfo(ps rtc.CallPeerStreamStats) (name string, avatar id.ContentURIString, colorIdx int) {
	rid := a.activeCall.Get().RoomID
	rc := a.roomCall(rid)
	for _, m := range rc.Participants {
		if (ps.MemberID != "" && m.MemberID == ps.MemberID) || (ps.UserID != "" && m.UserID == ps.UserID) {
			return m.Name, m.AvatarMXC, m.ColorIdx
		}
	}
	if ps.UserID != "" {
		return a.memberName(rid, ps.UserID), "", state.ColorIndexFor(string(ps.UserID))
	}
	return ps.Identity, "", state.ColorIndexFor(ps.Identity)
}

func (a *App) callStatsHost() callstats.Host {
	return callstats.Host{
		Call: a.activeCall.Get,
		Tick: func() { _ = a.callTick.Get() },
		Stats: func() rtc.CallStats {
			if a.callStatsOverride != nil {
				return a.callStatsOverride()
			}
			if a.calls == nil {
				return rtc.CallStats{}
			}
			return a.calls.Stats()
		},
		Peer:        a.resolveCallPeerInfo,
		FailureText: func(cx *core.Scope, call state.ActiveCall) string { return a.callFailureText(locales.For(cx), call) },
		StatusText:  func(cx *core.Scope) string { return a.callStatusText(locales.For(cx)) },
		QualityIcon: a.callQualityIcon,
		WhileInCall: a.callAction,
		OpenDialog:  a.openCallStats,
		Avatar: func(cx *core.Scope, mxc func() id.ContentURIString, abbr func() string, colorIdx func() int, size, radius, fontSize core.Points) core.Node {
			return a.adwAvatar(cx, mxc, abbr, colorIdx, size, radius, fontSize)
		},
	}
}
