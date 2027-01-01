// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/state"

	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

type memberListItem struct {
	isHeader bool
	accent   bool
	roleTier int
	member   state.Member
}

func (a *App) memberListChildren(cx *core.Scope, inPopup bool) []core.Node {
	type memberSnapshot struct {
		roomID id.RoomID
		rev    uint64
		query  string
		items  []memberListItem
	}

	itemsMemo := core.NewMemoFunc(cx, func() memberSnapshot {
		rid := a.selectedRoom.Get()
		q := strings.ToLower(strings.TrimSpace(a.memberQuery.Get()))

		snap := memberSnapshot{roomID: rid, query: q}
		withMembersStore(a, func(st *state.Store) {
			snap.rev = st.MembersRev[rid]
			members := st.Members[rid]
			if q == "" && len(members) > 0 {
				const maxRoleHeaders = 3
				snap.items = make([]memberListItem, 0, len(members)+maxRoleHeaders)
			}
			lastTier := -1
			for _, m := range members {
				if q != "" && !strings.Contains(strings.ToLower(m.DisplayName), q) && !strings.Contains(strings.ToLower(string(m.UserID)), q) {
					continue
				}
				tier := memberRoleTier(m.PowerLevel)
				if tier != lastTier {
					lastTier = tier
					snap.items = append(snap.items, memberListItem{
						isHeader: true,
						accent:   m.PowerLevel >= 50,
						roleTier: tier,
					})
				}
				snap.items = append(snap.items, memberListItem{member: m})
			}
		})
		return snap
	}, func(x, y memberSnapshot) bool {
		return x.roomID == y.roomID && x.rev == y.rev && x.query == y.query
	})

	itemsFn := func() []memberListItem {
		return itemsMemo.Get().items
	}

	memberCountLabel := func() string {
		a.observeRoomList()
		rid := a.selectedRoom.Get()
		count := readMembers(a, func(st *state.Store) int {
			if r := st.TimelineRoomLocked(rid); r != nil && r.MemberCount > 0 {
				return r.MemberCount
			}
			return len(st.Members[rid])
		})
		return locales.MembersCount(cx, count)
	}

	memberSearchRef := new(core.Ref)
	searchBox := core.View{
		NoFocus: true,
		OnPress: func(core.PressEvent) { memberSearchRef.Focus() },
		Style: core.Style{
			FlexGrow:     1,
			Direction:    core.Row,
			AlignItems:   core.AlignCenter,
			Gap:          kit.Pt(cx, 7),
			Padding:      kit.EdgesXY(kit.Pt(cx, 10), 0),
			CornerRadius: kit.Pt(cx, 8),
			Background:   theme.ColorField,
			BorderWidth:  1,
			BorderColor:  theme.ColorHairline,
		},
		Children: []core.Node{
			core.Icon{
				SVG:   lucide.Search(),
				Style: core.Style{FontSize: kit.Pt(cx, 13.5), Color: theme.ColorTextFaint},
			},
			a.adwTextInputMenu(cx, textInputMenuOptions{
				Ref:   memberSearchRef,
				Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0)},
			}, core.Input{
				Ref:             memberSearchRef,
				Value:           a.memberQuery.Get,
				PlaceholderFunc: func() string { return locales.MembersSearchPlaceholder(cx) },
				OnChange:        func(s string) { a.memberQuery.Set(s) },
				Style:           core.Style{MinWidth: core.Pt(0), FontSize: kit.Pt(cx, 13), Color: theme.ColorText},
			}),
		},
	}

	if kit.TouchInput(cx) {
		searchBox.Style.MinHeight = core.Pt(kit.Pt(cx, 32))
	} else {
		searchBox.Style.Height = core.Pt(kit.Pt(cx, 32))
	}

	inviteBtn := core.Show{
		When: func() bool {
			rid := a.selectedRoom.Get()
			return rid != "" && a.roomModerationCaps(rid).CanInvite
		},
		Then: func(cx *core.Scope) core.Node {
			return a.adwIconButtonFunc(cx, lucide.UserPlus, func() string { return locales.MembersInviteUser(cx) }, nil, func() {
				a.openInviteDialog(a.selectedRoom.Get())
			})
		},
	}

	var topNodes []core.Node
	if inPopup {
		topNodes = append(topNodes,
			// Search strip inside popup
			core.View{
				Style: core.Style{
					FlexShrink: core.NoShrink,
					Direction:  core.Row,
					AlignItems: core.AlignCenter,
					Gap:        kit.Pt(cx, 6),
					Padding:    core.Edges{Left: kit.Pt(cx, 12), Top: kit.Pt(cx, 10), Right: kit.Pt(cx, 12), Bottom: kit.Pt(cx, 4)},
				},
				Children: []core.Node{searchBox, inviteBtn},
			},
		)
	} else {
		topNodes = append(topNodes,
			// Top search bar (AdwSearchEntry) aligned with header bar height
			core.View{
				Style: core.Style{
					MinHeight:   core.Pt(kit.Pt(cx, 48)),
					Direction:   core.Row,
					AlignItems:  core.AlignCenter,
					Gap:         kit.Pt(cx, 6),
					Padding:     kit.EdgesXY(kit.Pt(cx, 10), 0),
					Borders:     core.Edges{Bottom: 1},
					BorderColor: theme.ColorHairline,
				},
				Children: []core.Node{searchBox, inviteBtn},
			},
		)
	}

	listNode := core.List{
		TestID:        "member-list",
		Behavior:      listDismissScrollBehavior(),
		Style:         core.Style{FlexGrow: 1, MinHeight: core.Pt(0), Padding: kit.EdgesXY(kit.Pt(cx, 10), kit.Pt(cx, 8))},
		EstimatedSize: kit.Pt(cx, 40),
		Count:         func() int { return len(itemsFn()) },
		Key: func(i int) any {
			list := itemsFn()
			if i < 0 || i >= len(list) {
				return i
			}
			it := list[i]
			if it.isHeader {
				return memberRoleKey(it.roleTier)
			}
			return string(it.member.UserID)
		},
		RowType: func(i int) any {
			list := itemsFn()
			return i >= 0 && i < len(list) && list[i].isHeader
		},
		Row: func(cx *core.Scope, row core.ListRow) core.Node {
			item := func() memberListItem {
				list, i := itemsFn(), row.Index()
				if i < 0 || i >= len(list) {
					return memberListItem{}
				}
				return list[i]
			}
			if isHeader, _ := row.Type().(bool); isHeader {
				return core.View{
					Style: core.Style{Padding: core.Edges{Left: kit.Pt(cx, 8), Top: kit.Pt(cx, 10), Right: kit.Pt(cx, 8), Bottom: kit.Pt(cx, 4)}},
					Children: []core.Node{
						core.Text{
							ContentFunc: func() string { return formatMemberRoleHeader(locales.For(cx), item().roleTier) },
							StyleFunc: func() core.Style {
								color := theme.ColorTextSubtle
								if item().accent {
									color = theme.ColorAccent
								}
								return core.Style{FontSize: kit.Pt(cx, 12), FontWeight: core.FontWeightBold, Color: color}
							},
						},
					},
				}
			}
			member := func() state.Member { return item().member }
			userID := func() id.UserID { return member().UserID }
			memberStatus := func() string {
				if uid := userID(); uid != "" {
					return a.userStatusMessage(uid)
				}
				return ""
			}
			return a.adwUserContextMenu(
				cx,
				core.Style{},
				userID,
				a.selectedRoom.Get,
				core.View{
					OnPress: func(core.PressEvent) {
						if uid := userID(); uid != "" {
							a.openUserDetails(cx, uid, a.selectedRoom.Get())
						}
					},
					Style: core.Style{
						Direction:    core.Row,
						AlignItems:   core.AlignCenter,
						Gap:          kit.Pt(cx, 10),
						Padding:      kit.EdgesXY(kit.Pt(cx, 8), kit.Pt(cx, 5)),
						CornerRadius: kit.Pt(cx, 8),
						Hover:        &core.Style{Background: theme.ColorHover},
					},
					Children: []core.Node{
						a.adwAvatarWithPresence(
							cx,
							userID,
							func() id.ContentURIString { return member().AvatarMXC },
							func() string { return member().Abbr },
							func() int { return member().ColorIndex },
							kit.Pt(cx, 30), kit.Pt(cx, 12),
							func() core.Color { return a.roles().Sidebar },
						),
						core.View{
							Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
							Children: []core.Node{
								core.View{
									Style: core.Style{
										Direction:  core.Row,
										AlignItems: core.AlignCenter,
										Gap:        kit.Pt(cx, 5),
										MinWidth:   core.Pt(0),
									},
									Children: []core.Node{
										core.Text{
											ContentFunc:   func() string { return member().DisplayName },
											MaxLines:      1,
											EllipsizeMode: core.EllipsizeTail,
											StyleFunc: func() core.Style {
												c := theme.ColorTextSecondary
												if m := member(); m.PowerLevel >= 50 {
													c = a.roles().IdentityColor(m.ColorIndex)
												}
												return core.Style{
													FlexShrink: core.Shrink(1),
													MinWidth:   core.Pt(0),
													FontSize:   kit.Pt(cx, 13.5),
													LineHeight: kit.Pt(cx, 17),
													FontWeight: core.FontWeightMedium,
													Color:      c,
												}
											},
										},
										a.adwRoleShieldBadge(cx, func() int {
											level := member().PowerLevel
											if level < 50 {
												return 0
											}
											rid := a.selectedRoom.Get()
											if readTimelineRoom(a, rid, func(r *state.Room) bool { return r.DMUserID != "" }) {
												return 0
											}
											return level
										}),
										a.adwMutedBadge(cx, func() bool {
											if !member().IsMuted {
												return false
											}
											rid := a.selectedRoom.Get()
											return !readRoom(a, rid, func(r *state.Room) bool { return r.DMUserID != "" })
										}),
									},
								},
								core.Text{
									ContentFunc:   memberStatus,
									MaxLines:      1,
									EllipsizeMode: core.EllipsizeTail,
									StyleFunc: func() core.Style {
										st := core.Style{FontSize: kit.Pt(cx, 11.5), LineHeight: kit.Pt(cx, 13), Color: theme.ColorTextSubtle}
										if memberStatus() == "" {
											st.Display = core.DisplayNone
										}
										return st
									},
								},
							},
						},
					},
				},
			)
		},
	}

	count := core.Text{
		ContentFunc:           memberCountLabel,
		MaxFontSizeMultiplier: flexibleChromeMaxFontScale(cx),
		Style:                 core.Style{FlexGrow: 1, FontSize: kit.Pt(cx, 12), Color: theme.ColorTextSubtle},
	}
	actionStyle := core.Style{
		Padding:      kit.EdgesXY(kit.Pt(cx, 8), kit.Pt(cx, 3)),
		CornerRadius: kit.Pt(cx, 6),
		Cursor:       core.CursorPointer,
		Hover:        &core.Style{Background: theme.ColorHover},
	}
	if kit.TouchInput(cx) {
		count.MaxLines, count.EllipsizeMode = 1, core.EllipsizeTail
		actionStyle.MaxWidth = core.Pct(100)
		actionStyle.JustifyContent = core.JustifyCenter
	}
	footerNode := core.View{
		TestID: "member-list-footer",
		Style: core.Style{
			MinHeight:      core.Pt(kit.Pt(cx, 38)),
			Direction:      core.Row,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifySpaceBetween,
			Padding:        kit.EdgesXY(kit.Pt(cx, 14), kit.Pt(cx, 6)),
			Borders:        core.Edges{Top: 1},
			BorderColor:    theme.ColorHairline,
		},
		Children: []core.Node{
			count,
			core.Show{
				When: func() bool { return a.roomPendingThirdPartyInviteCount(a.selectedRoom.Get()) > 0 },
				Then: func(cx *core.Scope) core.Node {
					return core.View{
						TestID:  "members-pending-invites",
						Role:    core.RoleButton,
						OnPress: func(core.PressEvent) { a.openPendingInvitesDialog(a.selectedRoom.Get()) },
						Style:   actionStyle,
						Children: []core.Node{
							core.Text{
								ContentFunc: func() string {
									return locales.MembersPendingInvitesCount(cx, a.roomPendingThirdPartyInviteCount(a.selectedRoom.Get()))
								},
								Style: core.Style{FontSize: kit.Pt(cx, 12), FontWeight: core.FontWeightMedium, Color: theme.ColorTextMuted},
							},
						},
					}
				},
			},
			core.Show{
				When: func() bool { return a.roomKnockRequestCount(a.selectedRoom.Get()) > 0 },
				Then: func(cx *core.Scope) core.Node {
					return core.View{
						TestID:  "members-knock-requests",
						Role:    core.RoleButton,
						OnPress: func(core.PressEvent) { a.openKnockRequestsDialog(a.selectedRoom.Get()) },
						Style:   actionStyle,
						Children: []core.Node{
							core.Text{
								ContentFunc: func() string {
									return locales.MembersKnockCount(cx, a.roomKnockRequestCount(a.selectedRoom.Get()))
								},
								Style: core.Style{FontSize: kit.Pt(cx, 12), FontWeight: core.FontWeightMedium, Color: theme.ColorTextMuted},
							},
						},
					}
				},
			},
			core.Show{
				When: func() bool {
					rid := a.selectedRoom.Get()
					if rid == "" || a.matrix == nil || !a.roomModerationCaps(rid).CanBan {
						return false
					}
					return len(a.matrix.GetBannedMembers(context.Background(), rid)) > 0
				},
				Then: func(cx *core.Scope) core.Node {
					return core.View{
						OnPress: func(core.PressEvent) {
							a.openBannedMembersDialog(a.selectedRoom.Get())
						},
						Style: actionStyle,
						Children: []core.Node{
							core.Text{
								ContentFunc: func() string {
									a.observeService()
									rid := a.selectedRoom.Get()
									if rid == "" || a.matrix == nil {
										return ""
									}
									return locales.MembersBannedCount(cx, strconv.Itoa(len(a.matrix.GetBannedMembers(context.Background(), rid))))
								},
								Style: core.Style{FontSize: kit.Pt(cx, 12), FontWeight: core.FontWeightMedium, Color: theme.ColorTextMuted},
							},
						},
					}
				},
			},
		},
	}

	if kit.TouchInput(cx) {
		footerNode.Style.Wrap = core.Wrap
	}
	return append(topNodes, listNode, footerNode)
}

func memberRoleTier(powerLevel int) int {
	switch {
	case powerLevel >= 100:
		return 2
	case powerLevel >= 50:
		return 1
	default:
		return 0
	}
}

func memberRoleKey(tier int) string {
	switch tier {
	case 2:
		return "hdr:admin"
	case 1:
		return "hdr:mod"
	default:
		return "hdr:member"
	}
}

func formatMemberRoleHeader(msgs locales.Messages, tier int) string {
	switch tier {
	case 2:
		return msgs.MemberRoleAdmins()
	case 1:
		return msgs.MemberRoleModerators()
	default:
		return msgs.MemberRoleMembers()
	}
}
