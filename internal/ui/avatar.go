// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"crychic/internal/backend"

	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"crychic/internal/state"

	"crychic/internal/matrix/mxmedia"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
	"crychic/internal/ui/mediaview"
)

// avatarMediaRef names mxc at one size for every avatar, so each is fetched,
// decoded and kept once however many places show it.
func avatarMediaRef(mxc id.ContentURIString) mxmedia.Ref {
	return mxmedia.Ref{MXC: mxc, Use: mxmedia.Avatar, Size: 96}
}

// adwAvatar renders a circular or squircle avatar. A cached avatar renders
// on the first frame; colored initials show while it loads.
func (a *App) adwAvatar(
	cx *core.Scope,
	mxc func() id.ContentURIString,
	abbr func() string,
	colorIdx func() int,
	size core.Points,
	radius core.Points,
	fontSize core.Points,
) core.Node {
	return a.adwAvatarForService(cx, nil, mxc, abbr, colorIdx, size, radius, fontSize)
}

func (a *App) adwAvatarForService(
	cx *core.Scope,
	svc func() backend.Service,
	mxc func() id.ContentURIString,
	abbr func() string,
	colorIdx func() int,
	size core.Points,
	radius core.Points,
	fontSize core.Points,
) core.Node {
	// Room read markers and previews change independently of the avatar.
	ref := core.NewMemo(cx, func() mxmedia.Ref { return avatarMediaRef(mxc()) })
	avatar := a.mediaSource().TrackFor(cx, svc, ref.Get, nil)

	return core.View{
		Style: core.Style{
			Width:          core.Pt(size),
			Height:         core.Pt(size),
			CornerRadius:   radius,
			Overflow:       core.Hidden,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
		},
		Children: []core.Node{
			avatar.View(mediaview.Spec{
				FadeKey: avatar.Request,
				Fit:     core.Cover,
				Style:   core.Style{Width: core.Pt(size), Height: core.Pt(size)},
				Placeholder: func(*core.Scope) core.Node {
					return core.View{
						StyleFunc: func() core.Style {
							return core.Style{
								Width:          core.Pt(size),
								Height:         core.Pt(size),
								Background:     a.roles().IdentityColor(colorIdx()),
								AlignItems:     core.AlignCenter,
								JustifyContent: core.JustifyCenter,
							}
						},
						Children: []core.Node{
							core.Text{
								ContentFunc: abbr,
								Style: core.Style{
									Color:      theme.ColorOnIdentity,
									FontSize:   fontSize,
									FontWeight: core.FontWeightBold,
								},
							},
						},
					}
				},
			}),
		},
	}
}

// userPresence returns the latest Matrix presence reported for uid.
func (a *App) userPresence(uid id.UserID) state.PresenceState {
	if uid == "" {
		return state.PresenceUnknown
	}
	return readPresence(a, func(st *state.Store) state.PresenceState { return st.Presence[uid] })
}

// userStatusMessage returns the presence status message uid has set, if any.
func (a *App) userStatusMessage(uid id.UserID) string {
	return readPresence(a, func(st *state.Store) string { return st.StatusMessages[uid] })
}

// adwAvatarBadge renders a small circular avatar overlapping the bottom-right
// corner of a parent avatar, matching the bridge indicator on room avatars.
func (a *App) adwAvatarBadge(
	cx *core.Scope,
	mxc func() id.ContentURIString,
	abbr func() string,
	colorIdx func() int,
	size core.Points,
	ringColor func() core.Color,
	tooltip func() string,
) core.Node {
	return core.View{
		Tooltip: kit.Tooltip(tooltip),
		StyleFunc: func() core.Style {
			return core.Style{
				Position:     core.Absolute,
				Right:        core.Pt(kit.Pt(cx, -2)),
				Bottom:       core.Pt(kit.Pt(cx, -2)),
				CornerRadius: kit.Pt(cx, 999),
				BorderWidth:  kit.Pt(cx, 2),
				BorderColor:  ringColor(),
			}
		},
		Children: []core.Node{
			a.adwAvatar(cx, mxc, abbr, colorIdx, size, kit.Pt(cx, 999), size/2),
		},
	}
}

// adwAvatarWithPresence renders a large circular user avatar with a Matrix
// presence dot at the bottom-right edge when the user's homeserver reports
// them as online (green), unavailable/idle (yellow), or offline (grey).
// Users with unknown/unsupported presence render with no dot.
func (a *App) adwAvatarWithPresence(
	cx *core.Scope,
	userID func() id.UserID,
	mxc func() id.ContentURIString,
	abbr func() string,
	colorIdx func() int,
	size core.Points,
	fontSize core.Points,
	ringColor func() core.Color,
) core.Node {
	dotSize := kit.Pt(cx, core.Points(10))
	if size >= kit.Pt(cx, 34) {
		dotSize = kit.Pt(cx, 11)
	}
	presence := func() state.PresenceState {
		if userID == nil {
			return state.PresenceUnknown
		}
		return a.userPresence(userID())
	}

	statusMsg := func() string {
		if userID == nil {
			return ""
		}
		return a.userStatusMessage(userID())
	}

	return core.View{
		Tooltip: core.Show{
			When: func() bool { return statusMsg() != "" },
			Then: func(cx *core.Scope) core.Node { return kit.Tooltip(statusMsg) },
		},
		Style: core.Style{
			Width:      core.Pt(size),
			Height:     core.Pt(size),
			FlexShrink: core.NoShrink,
			Position:   core.Relative,
		},
		Children: []core.Node{
			a.adwAvatar(cx, mxc, abbr, colorIdx, size, kit.Pt(cx, 999), fontSize),
			core.Show{
				When: func() bool {
					return presence() != state.PresenceUnknown
				},
				Then: func(cx *core.Scope) core.Node {
					return core.View{
						StyleFunc: func() core.Style {
							p := a.roles()
							bg := p.TextMuted
							switch presence() {
							case state.PresenceOnline:
								bg = p.Success
							case state.PresenceUnavailable:
								bg = p.Warning
							}
							return core.Style{
								Position:     core.Absolute,
								Right:        core.Pt(-1),
								Bottom:       core.Pt(-1),
								Width:        core.Pt(dotSize),
								Height:       core.Pt(dotSize),
								CornerRadius: kit.Pt(cx, 999),
								Background:   bg,
								BorderWidth:  kit.Pt(cx, 2),
								BorderColor:  ringColor(),
							}
						},
					}
				},
			},
		},
	}
}
