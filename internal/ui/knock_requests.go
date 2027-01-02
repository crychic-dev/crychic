// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"crychic/internal/backend"
	"fmt"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/matrix/mxerr"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/theme"
	"crychic/internal/ui/format"
	"crychic/internal/ui/kit"
)

// knockTestHooks stands in for the Matrix service in tests.
type knockTestHooks struct {
	requests func(roomID id.RoomID) []mxmodel.KnockRequest
	caps     func(roomID id.RoomID) mxmodel.RoomModerationCaps
	approve  func(ctx context.Context, roomID id.RoomID, userID id.UserID) error
	deny     func(ctx context.Context, roomID id.RoomID, userID id.UserID) error
}

func (a *App) openKnockRequestsDialog(roomID id.RoomID) {
	if roomID == "" {
		return
	}
	presentPopup(a, "knock-requests", roomID, func(cx *core.Scope, currentRoom func() id.RoomID, _ func()) adwPopupSpec {
		return a.buildKnockRequestsPopup(cx, currentRoom)
	})
}

func (a *App) knockModerationCaps(roomID id.RoomID) mxmodel.RoomModerationCaps {
	if h := a.knockHooks; h != nil && h.caps != nil {
		return h.caps(roomID)
	}
	return a.roomModerationCaps(roomID)
}

// roomKnockRequests lists the pending requests to join roomID that the user
// can answer, by approving or by denying them, and none otherwise.
func (a *App) roomKnockRequests(roomID id.RoomID) []mxmodel.KnockRequest {
	a.observeService()
	if roomID == "" {
		return nil
	}
	caps := a.knockModerationCaps(roomID)
	if !caps.CanInvite && !caps.CanKick {
		return nil
	}
	if h := a.knockHooks; h != nil && h.requests != nil {
		return h.requests(roomID)
	}
	if a.matrix == nil {
		return nil
	}
	return a.matrix.GetKnockRequests(context.Background(), roomID)
}

// roomKnockRequestCount counts the pending requests to join roomID that the
// user can answer, cheaply enough to run on every state change.
func (a *App) roomKnockRequestCount(roomID id.RoomID) int {
	a.observeRoomList()
	a.observeService()
	if roomID == "" || a.isReadOnlyRoom(roomID) {
		return 0
	}
	caps := a.knockModerationCaps(roomID)
	if !caps.CanInvite && !caps.CanKick {
		return 0
	}
	if h := a.knockHooks; h != nil && h.requests != nil {
		return len(h.requests(roomID))
	}
	if a.matrix == nil {
		return 0
	}
	return a.matrix.RoomState().KnockCount(roomID)
}

func (a *App) answerKnock(ctx context.Context, svc backend.Service, roomID id.RoomID, userID id.UserID, approve bool) (mxmodel.InviteHistoryNotice, error) {
	if h := a.knockHooks; h != nil {
		if approve && h.approve != nil {
			return "", h.approve(ctx, roomID, userID)
		}
		if !approve && h.deny != nil {
			return "", h.deny(ctx, roomID, userID)
		}
	}
	if svc == nil {
		return "", mxerr.ErrClientUnavailable
	}
	if approve {
		return svc.AcceptKnock(ctx, roomID, userID)
	}
	return "", svc.DenyKnock(ctx, roomID, userID)
}

// knockRequestsBanner tells moderators of the selected room that people are
// asking to join, and opens the requests.
func (a *App) knockRequestsBanner(cx *core.Scope) core.Node {
	count := func() int { return a.roomKnockRequestCount(a.selectedRoom.Get()) }
	review := func() { a.openKnockRequestsDialog(a.selectedRoom.Get()) }
	return core.Show{
		When: func() bool { return count() > 0 },
		Then: func(cx *core.Scope) core.Node {
			return core.View{
				TestID:    "knock-requests-banner",
				LabelFunc: func() string { return locales.ChatKnockRequests(cx, count()) },
				OnPress:   func(core.PressEvent) { review() },
				Style: core.Style{
					FlexShrink:  core.NoShrink,
					Direction:   core.Row,
					AlignItems:  core.AlignCenter,
					Padding:     core.Edges{Left: kit.Pt(cx, 18), Top: kit.Pt(cx, 6), Right: kit.Pt(cx, 10), Bottom: kit.Pt(cx, 6)},
					Gap:         kit.Pt(cx, 10),
					Background:  theme.ColorFill,
					Borders:     core.Edges{Bottom: 1},
					BorderColor: theme.ColorHairline,
					Cursor:      core.CursorPointer,
				},
				Children: []core.Node{
					core.Icon{
						SVG:   lucide.UserPlus(),
						Style: core.Style{FontSize: kit.Pt(cx, 16), FlexShrink: core.NoShrink, Color: theme.ColorTextSecondary},
					},
					core.Text{
						ContentFunc: func() string { return locales.ChatKnockRequests(cx, count()) },
						MaxLines:    1,
						Style:       core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontSize: kit.Pt(cx, 13), FontWeight: core.FontWeightSemibold, Color: theme.ColorText},
					},
					kit.CompactButton(cx, func() string { return locales.ChatReviewKnockRequests(cx) }, kit.ButtonRegular, review),
				},
			}
		},
	}
}

// buildKnockRequestsPopup lists the pending requests to join a room, each with
// the buttons the user's power level allows.
func (a *App) buildKnockRequestsPopup(cx *core.Scope, currentRoom func() id.RoomID) adwPopupSpec {
	// answering holds the user whose request is being answered.
	answering := core.NewSignal[id.UserID](cx, "")

	answer := func(rid id.RoomID, req mxmodel.KnockRequest, approve bool) {
		if answering.Get() != "" {
			return
		}
		answering.Set(req.UserID)
		svc := a.matrix
		go func() {
			notice, err := a.answerKnock(context.Background(), svc, rid, req.UserID, approve)
			cx.Post(func() {
				answering.Set("")
				switch {
				case err != nil && approve:
					a.showErrorToast(err, locales.ModApproveKnockFailed(cx, format.MatrixError(locales.For(cx), err)))
				case err != nil:
					a.showErrorToast(err, locales.ModDenyKnockFailed(cx, format.MatrixError(locales.For(cx), err)))
				case approve:
					a.showToast(format.InviteFeedback(locales.For(cx), req.DisplayName, notice, locales.ModKnockApproved(cx, req.DisplayName)))
				default:
					a.showToast(locales.ModKnockDenied(cx, req.DisplayName))
				}
			})
		}()
	}

	return adwPopupSpec{
		TitleFunc:        func() string { return locales.ModKnockRequestsTitle(cx) },
		Width:            kit.Pt(cx, 460),
		Height:           kit.Pt(cx, 460),
		MobileFullScreen: true,
		Body: []core.Node{
			core.Scroll{
				Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0)},
				Children: []core.Node{
					core.Dynamic(func(cx *core.Scope) core.Node {
						rid := currentRoom()
						if rid == "" {
							return core.View{}
						}
						requests := a.roomKnockRequests(rid)
						if len(requests) == 0 {
							return core.View{
								Style: core.Style{Padding: core.All(kit.Pt(cx, 32)), AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 8)},
								Children: []core.Node{
									core.Icon{
										SVG:   lucide.UserCheck(),
										Style: core.Style{FontSize: kit.Pt(cx, 28), Color: theme.ColorTextSubtle},
									},
									core.Text{
										ContentFunc: func() string { return locales.ModNoKnockRequests(cx) },
										Style:       core.Style{FontSize: kit.Pt(cx, 13.5), Color: theme.ColorTextMuted},
									},
								},
							}
						}
						caps := a.knockModerationCaps(rid)

						rows := make([]core.Node, 0, len(requests))
						for _, r := range requests {
							req := r
							sub := string(req.UserID)
							if req.Reason != "" {
								sub = fmt.Sprintf("%s  |  %s", req.UserID, req.Reason)
							}
							buttons := []core.Node{}
							if caps.CanKickUser(a.memberPowerLevel(rid, req.UserID)) {
								buttons = append(buttons, kit.CompactButtonBusy(cx, func() string { return locales.ModDenyKnock(cx) }, kit.ButtonRegular, nil, func() bool { return answering.Get() == req.UserID }, func() { answer(rid, req, false) }))
							}
							if caps.CanInvite {
								buttons = append(buttons, kit.CompactButtonBusy(cx, func() string { return locales.ModApproveKnock(cx) }, kit.ButtonRegular, nil, func() bool { return answering.Get() == req.UserID }, func() { answer(rid, req, true) }))
							}
							rows = append(rows, core.View{
								TestID: "knock-request-" + req.UserID.Localpart(),
								Style: core.Style{
									Direction:  core.Row,
									AlignItems: core.AlignCenter,
									Gap:        kit.Pt(cx, 10),
									Padding:    kit.EdgesXY(kit.Pt(cx, 14), kit.Pt(cx, 10)),
								},
								Children: append([]core.Node{
									core.View{
										Role:    core.RoleButton,
										OnPress: func(core.PressEvent) { a.openUserDetails(cx, req.UserID, rid) },
										Style: core.Style{
											FlexGrow:     1,
											MinWidth:     core.Pt(0),
											Direction:    core.Row,
											AlignItems:   core.AlignCenter,
											Gap:          kit.Pt(cx, 10),
											Margin:       core.Edges{Left: kit.Pt(cx, -6)},
											Padding:      kit.EdgesXY(kit.Pt(cx, 6), kit.Pt(cx, 4)),
											CornerRadius: kit.Pt(cx, 8),
											Cursor:       core.CursorPointer,
											Hover:        &core.Style{Background: theme.ColorHover},
										},
										Children: []core.Node{
											a.adwAvatar(
												cx,
												func() id.ContentURIString { return req.AvatarMXC },
												func() string { return req.Abbr },
												func() int { return req.ColorIndex },
												kit.Pt(cx, 34), kit.Pt(cx, 999), kit.Pt(cx, 13),
											),
											core.View{
												Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: kit.Pt(cx, 2)},
												Children: []core.Node{
													core.Text{
														Content:  req.DisplayName,
														MaxLines: 1,
														Style:    core.Style{FontSize: kit.Pt(cx, 13.5), FontWeight: core.FontWeightSemibold, Color: theme.ColorText},
													},
													core.Text{
														Content:  sub,
														MaxLines: 1,
														Style:    core.Style{FontSize: kit.Pt(cx, 12), Color: theme.ColorTextMuted},
													},
												},
											},
										},
									},
								}, buttons...),
							})
						}

						children := []core.Node{kit.BoxedList(cx, rows...)}
						if caps.CanInvite {
							children = append(children, a.inviteHistoryHint(func() id.RoomID { return rid }, func() string { return locales.ModKnockHistoryShared(cx) }))
						}
						return core.View{
							Style:    core.Style{Padding: core.All(kit.Pt(cx, 16)), Gap: kit.Pt(cx, 12)},
							Children: children,
						}
					}),
				},
			},
		},
	}
}
