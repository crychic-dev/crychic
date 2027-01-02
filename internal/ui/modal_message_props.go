// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/backend"
	"crychic/internal/locales"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/msc"
	"crychic/internal/state"
	"crychic/internal/theme"
	"crychic/internal/ui/format"
	"crychic/internal/ui/kit"
)

func fallbackStatusEventType(kind state.StatusKind) string {
	switch kind {
	case state.StatusCallVoiceInvite, state.StatusCallVideoInvite:
		return "m.call.invite"
	case state.StatusCallStarted:
		return msc.RTCInvite.Unstable
	case state.StatusCallAnswered:
		return "m.call.answer"
	case state.StatusVerificationRequest:
		return event.EventMessage.Type
	case state.StatusCallRejected:
		return "m.call.reject"
	case state.StatusCallEnded,
		state.StatusCallMissed,
		state.StatusCallConnectionFailed,
		state.StatusCallBusy,
		state.StatusCallFailed:
		return "m.call.hangup"
	default:
		return ""
	}
}

func (a *App) openMessageProperties(m *state.Message) {
	if m == nil || m.IsIgnored {
		return
	}
	if a.matrix == nil || m.EventID == "" || m.RoomID == "" {
		a.showMessageProperties(m, nil)
		return
	}
	readThen(a, a.rootRead(&a.sourceRead), func(ctx context.Context, svc backend.Service) *mxmodel.MessageSource {
		return svc.GetMessageSource(ctx, m.RoomID, m.EventID)
	}, func(src *mxmodel.MessageSource) { a.showMessageProperties(m, src) })
}

// showMessageProperties shows src, or without one what the timeline knows of m.
func (a *App) showMessageProperties(m *state.Message, src *mxmodel.MessageSource) {
	if src == nil {
		evtType := "m.room.message"
		var content map[string]any
		if m.IsRedacted {
			content = map[string]any{}
		} else {
			content = map[string]any{
				"msgtype": m.MsgType,
				"body":    m.Body,
			}
			if m.IsStatus {
				evtType = fallbackStatusEventType(m.StatusKind)
				content = map[string]any{}
			} else if m.UnsupportedType != "" {
				if m.MsgType != "" {
					content = map[string]any{"msgtype": m.MsgType}
				} else {
					evtType = m.UnsupportedType
					content = map[string]any{}
				}
			} else if m.FormattedBody != "" {
				content["formatted_body"] = m.FormattedBody
			}
		}
		fallback := map[string]any{
			"event_id": m.EventID,
			"room_id":  m.RoomID,
			"sender":   m.Sender,
			"type":     evtType,
			"content":  content,
		}
		b, _ := json.Marshal(fallback, jsontext.WithIndent("  "), json.Deterministic(true))
		src = &mxmodel.MessageSource{
			EventID:      m.EventID,
			RoomID:       m.RoomID,
			Sender:       m.Sender,
			SenderName:   m.SenderName,
			EventType:    evtType,
			Timestamp:    m.Timestamp,
			OriginalJSON: string(b),
			MatrixToLink: a.messageLink(m.RoomID, m.EventID, m.Sender),
		}
	}
	src.KeySharedBy = m.KeySharedBy
	a.openMessageSource(src)
}

func (a *App) openMessageSource(src *mxmodel.MessageSource) {
	if src == nil {
		return
	}
	presentPopup(a, "message-props", src, func(cx *core.Scope, data func() *mxmodel.MessageSource, dismiss func()) kit.PopupSpec {
		sourceTab := core.NewSignal(cx, "decrypted") // "decrypted" or "original"
		core.Watch(cx, data, func(*mxmodel.MessageSource) {
			sourceTab.Set("decrypted")
		})

		activeJSON := func() string {
			s := data()
			if s == nil {
				return ""
			}
			if s.DecryptedJSON != "" && sourceTab.Get() == "decrypted" {
				return s.DecryptedJSON
			}
			return s.OriginalJSON
		}

		tabBtn := func(tabID string, label func() string) core.Node {
			return core.View{
				LabelFunc: label,
				Role:      core.RoleTab,
				OnPress: func(core.PressEvent) {
					sourceTab.Set(tabID)
				},
				StyleFunc: func() core.Style {
					p := a.roles()
					bg := core.Transparent
					if sourceTab.Get() == tabID {
						bg = p.Active
					}
					return core.Style{
						Padding:      kit.EdgesXY(kit.Pt(cx, 10), kit.Pt(cx, 4)),
						CornerRadius: kit.Pt(cx, 6),
						Background:   bg,
						Cursor:       core.CursorPointer,
						Hover:        &core.Style{Background: p.Hover},
					}
				},
				Children: []core.Node{
					core.Text{
						ContentFunc: label,
						StyleFunc: func() core.Style {
							p := a.roles()
							c := p.TextSecondary
							w := core.FontWeightMedium
							if sourceTab.Get() == tabID {
								c = p.Text
								w = core.FontWeightSemibold
							}
							return core.Style{FontSize: kit.Pt(cx, 12), FontWeight: w, Color: c}
						},
					},
				},
			}
		}

		return kit.PopupSpec{
			TitleFunc:        func() string { return locales.ModalMsgPropsTitle(cx) },
			Width:            kit.Pt(cx, 580),
			Height:           kit.Pt(cx, 560),
			MobileFullScreen: true,
			Body: []core.Node{
				core.Scroll{
					Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0)},
					Children: []core.Node{
						core.View{
							Style: core.Style{
								Direction: core.Column,
								Padding:   core.Edges{Left: kit.Pt(cx, 16), Top: kit.Pt(cx, 14), Right: kit.Pt(cx, 16), Bottom: kit.Pt(cx, 16)},
								Gap:       kit.Pt(cx, 14),
							},
							Children: []core.Node{
								kit.PreferencesGroup(cx, func() string { return locales.DetailsTitle(cx) }, nil,
									kit.ActionRow(cx, func() string { return locales.ModalEventID(cx) }, func() string {
										if s := data(); s != nil {
											return string(s.EventID)
										}
										return ""
									}, core.Icon{
										SVG:   lucide.Copy(),
										Style: core.Style{FontSize: kit.Pt(cx, 14), Color: theme.ColorTextMuted},
									}, func() {
										if s := data(); s != nil && s.EventID != "" {
											cx.SetClipboard(string(s.EventID))
											a.showToast(locales.ModalCopiedEventID(cx))
										}
									}),
									kit.ActionRow(cx, func() string { return locales.DetailsRoomID(cx) }, func() string {
										if s := data(); s != nil {
											return string(s.RoomID)
										}
										return ""
									}, core.Icon{
										SVG:   lucide.Copy(),
										Style: core.Style{FontSize: kit.Pt(cx, 14), Color: theme.ColorTextMuted},
									}, func() {
										if s := data(); s != nil && s.RoomID != "" {
											cx.SetClipboard(string(s.RoomID))
											a.showToast(locales.RoomCopiedID(cx))
										}
									}),
									kit.ActionRow(cx, func() string { return locales.ModalSender(cx) }, nil, core.Show{
										When: func() bool {
											s := data()
											return s != nil && s.Sender != ""
										},
										Then: func(cx *core.Scope) core.Node {
											return a.adwUserPill(cx, adwUserPillOptions{
												UserID: func() id.UserID {
													if s := data(); s != nil {
														return s.Sender
													}
													return ""
												},
												RoomID: func() id.RoomID {
													if s := data(); s != nil {
														return s.RoomID
													}
													return a.selectedRoom.Get()
												},
												FallbackName: func() string {
													if s := data(); s != nil {
														return s.SenderName
													}
													return ""
												},
												LabelFormat: func(name string) string { return locales.ModalSenderLabel(cx, name) },
												TestID:      "msg-props-sender-pill",
											})
										},
									}, nil),
									kit.ActionRow(cx, func() string { return locales.ModalTimestamp(cx) }, func() string {
										if s := data(); s != nil && !s.Timestamp.IsZero() {
											return locales.DateTimeSeconds(cx, s.Timestamp.Local())
										}
										return ""
									}, nil, nil),
									kit.ActionRow(cx, func() string { return locales.ModalType(cx) }, func() string {
										if s := data(); s != nil {
											if s.Encrypted {
												return locales.ModalTypeEncrypted(cx, s.EventType)
											}
											return s.EventType
										}
										return ""
									}, nil, nil),
								),
								core.Show{
									When: func() bool {
										s := data()
										return s != nil && s.PrevSender != ""
									},
									Then: func(cx *core.Scope) core.Node {
										pill := a.adwUserPill(cx, adwUserPillOptions{
											UserID: func() id.UserID {
												if s := data(); s != nil {
													return s.PrevSender
												}
												return ""
											},
											RoomID: func() id.RoomID {
												if s := data(); s != nil {
													return s.RoomID
												}
												return ""
											},
											FallbackName: func() string {
												if s := data(); s != nil {
													return s.PrevSenderName
												}
												return ""
											},
											TestID: "msg-props-prev-sender-pill",
										})
										return core.Text{
											SpansFunc: func() []core.Span {
												s := data()
												if s == nil || s.PrevSender == "" {
													return nil
												}
												msgs := locales.For(cx)
												return format.UserWithIDSpans(msgs, msgs.ModalPreviousSender, s.PrevSender, s.PrevSenderName, pill)
											},
											Style: core.Style{FontSize: kit.Pt(cx, 13.5), LineHeight: kit.Pt(cx, 20), Color: theme.ColorTextSecondary},
										}
									},
								},
								core.Show{
									When: func() bool {
										s := data()
										return s != nil && s.KeySharedBy != ""
									},
									Then: func(cx *core.Scope) core.Node {
										user := func() id.UserID {
											if s := data(); s != nil {
												return s.KeySharedBy
											}
											return ""
										}
										pill := a.adwUserPill(cx, adwUserPillOptions{
											UserID: user,
											RoomID: func() id.RoomID {
												if s := data(); s != nil {
													return s.RoomID
												}
												return ""
											},
											TestID: "msg-props-key-sharer-pill",
										})
										return core.Text{
											SpansFunc: func() []core.Span {
												msgs := locales.For(cx)
												return format.UserWithIDSpans(msgs, msgs.MsgKeysSharedBy, user(), "", pill)
											},
											Style: core.Style{FontSize: kit.Pt(cx, 13.5), LineHeight: kit.Pt(cx, 20), Color: theme.ColorTextSecondary},
										}
									},
								},
								// Event Source JSON section
								core.View{
									Style: core.Style{Direction: core.Column, Gap: kit.Pt(cx, 8)},
									Children: []core.Node{
										core.View{
											Style: core.Style{
												Direction:      core.Row,
												AlignItems:     core.AlignCenter,
												JustifyContent: core.JustifySpaceBetween,
												Gap:            kit.Pt(cx, 8),
											},
											Children: []core.Node{
												core.Text{
													ContentFunc: func() string { return locales.ModalEventSource(cx) },
													Style: core.Style{
														FontSize:   kit.Pt(cx, 13),
														FontWeight: core.FontWeightBold,
														Color:      theme.ColorText,
													},
												},
												core.Show{
													When: func() bool {
														s := data()
														return s != nil && s.DecryptedJSON != ""
													},
													Then: func(*core.Scope) core.Node {
														return core.View{
															Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 4)},
															Children: []core.Node{
																tabBtn("decrypted", func() string { return locales.ModalTabDecrypted(cx) }),
																tabBtn("original", func() string { return locales.ModalTabOriginal(cx) }),
															},
														}
													},
												},
											},
										},
										a.jsonSourceBlock(activeJSON),
									},
								},
							},
						},
					},
				},
			},
			Footer: []core.Node{
				core.Show{
					When: func() bool {
						s := data()
						return s != nil && s.MatrixToLink != ""
					},
					Then: func(*core.Scope) core.Node {
						return kit.CompactButton(cx, func() string { return locales.MsgCopyLink(cx) }, kit.ButtonRegular, func() {
							if s := data(); s != nil && s.MatrixToLink != "" {
								cx.SetClipboard(s.MatrixToLink)
								a.showToast(locales.MsgCopiedMessageLink(cx))
							}
						})
					},
				},
				kit.CompactButton(cx, func() string { return locales.ModalCopySource(cx) }, kit.ButtonRegular, func() {
					if j := activeJSON(); j != "" {
						cx.SetClipboard(j)
						a.showToast(locales.ModalCopiedSource(cx))
					}
				}),
				kit.CompactButton(cx, func() string { return locales.CommonClose(cx) }, kit.ButtonSuggested, dismiss),
			},
		}
	})
}
