// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"strings"

	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"maunium.net/go/mautrix/id"

	"crychic/internal/config"
	"crychic/internal/locales"
	"crychic/internal/matrix/mxmedia"
	"crychic/internal/state"
	"crychic/internal/theme"
	"crychic/internal/translation"
	"crychic/internal/ui/format"
	"crychic/internal/ui/kit"
)

func (a *App) bindMessageBodyTranslation(cx *core.Scope, row *messageRowContent) {
	msgAt := row.message
	row.translation = a.bindRowTranslation(cx, msgAt)
	row.replacement = func() (messageTranslation, bool) {
		if a.translationPrefs == nil || !a.translationPrefs.Get().Enabled || a.translationDisplayMode() != config.TranslationDisplayReplace {
			return messageTranslation{}, false
		}
		m := msgAt()
		if m == nil || m.IsIgnored || m.IsRedacted || m.DecryptionError != "" || m.IsPending || !showMessageBodyText(m) {
			return messageTranslation{}, false
		}
		cur := row.translation()
		if cur.Loading || cur.Err != nil || cur.Text == "" || !translationMatches(cur, m, a.translationLanguages(cx, m)) {
			return messageTranslation{}, false
		}
		return cur, true
	}
}

func (row *messageRowContent) activeReplacement() (messageTranslation, bool) {
	if row.replacement != nil {
		if cur, ok := row.replacement(); ok && !cur.Hidden {
			return cur, true
		}
	}
	return messageTranslation{}, false
}

func (row *messageRowContent) usesRichBody(m *state.Message) bool {
	if cur, ok := row.activeReplacement(); ok {
		return isEmoteMessage(m) || cur.Format == translation.TextHTML || plainTextHasLink(cur.Text)
	}
	switch row.pool.kind {
	case chatRowPoolPlainText:
		return false
	case chatRowPoolRichText:
		return true
	default:
		return m != nil && !m.IsIgnored && usesRichMessageBody(m)
	}
}

func (a *App) messageBody(cx *core.Scope, row *messageRowContent, mediaWidth func() core.Points) core.Node {
	msgAt := row.message
	var body core.Node
	switch row.pool.kind {
	case chatRowPoolVisualMedia:
		body = a.timelinePicture(cx, msgAt, mediaWidth)
	case chatRowPoolGallery:
		if row.displayOnly {
			body = a.displayGallery(cx, row)
		} else {
			body = a.inlineGallery(msgAt, row.inThread, row.availableWidth)
		}
	case chatRowPoolFile:
		body = a.spoilerGuard(func() attachment { return attachment{parent: msgAt()} }, func(cx *core.Scope) core.Node { return a.timelineFileCard(cx, msgAt) })
	case chatRowPoolVoiceAudio:
		body = a.spoilerGuard(func() attachment { return attachment{parent: msgAt()} }, func(cx *core.Scope) core.Node {
			if row.displayOnly {
				m := msgAt()
				return core.View{
					Style: core.Style{Direction: core.Row, Gap: kit.Pt(cx, 8), AlignItems: core.AlignCenter, Padding: kit.EdgesXY(kit.Pt(cx, 12), kit.Pt(cx, 10)), Background: theme.ColorCard, CornerRadius: kit.Pt(cx, 10)},
					Children: []core.Node{
						core.Icon{SVG: lucide.Play(), Style: core.Style{FontSize: kit.Pt(cx, 18), Color: theme.ColorAccent}},
						core.Text{Content: m.MediaFilename, MaxLines: 1, Style: core.Style{Color: theme.ColorText}},
						core.Text{Content: formatMediaDuration(m.MediaDuration), Style: core.Style{Color: theme.ColorTextMuted}},
					},
				}
			}
			return core.Show{
				When: func() bool { return isVoiceMessage(msgAt()) },
				Then: func(cx *core.Scope) core.Node {
					value := a.bindRowTranscription(cx, msgAt)
					return core.Group{
						a.voiceMessageCard(cx, msgAt, value),
						a.messageTranscriptionStatusRow(cx, msgAt, value),
					}
				},
				Else: func(cx *core.Scope) core.Node { return a.audioMessageCard(cx, msgAt) },
			}
		})
	case chatRowPoolLocation:
		body = a.messageLocation(cx, row, mediaWidth)
	case chatRowPoolPoll:
		if row.displayOnly {
			poll := msgAt().Poll
			lines := []core.Node{core.Text{TestID: "poll-question", Content: poll.Question, Style: core.Style{FontSize: a.chatTextPt(kit.Pt(cx, 14.5)), FontWeight: core.FontWeightSemibold, Color: theme.ColorText}}}
			for _, ans := range poll.Answers {
				lines = append(lines, core.Text{Content: ans.Text, Style: core.Style{FontSize: a.chatTextPt(kit.Pt(cx, 14.5)), Color: theme.ColorText}})
			}
			body = core.View{TestID: "poll-card", Style: core.Style{Gap: kit.Pt(cx, 8), Padding: kit.EdgesXY(kit.Pt(cx, 12), kit.Pt(cx, 12)), Background: theme.ColorCard, CornerRadius: kit.Pt(cx, 10)}, Children: lines}
		} else {
			body = a.pollCard(msgAt)
		}
	case chatRowPoolNotice:
		body = a.messageNotice(cx, row)
	}
	if body == nil || row.displayOnly {
		return body
	}
	return core.View{
		StyleFunc: func() core.Style { return core.Style{PointerEvents: row.pointerEvents()} },
		Children:  []core.Node{body},
	}
}

func (a *App) displayGallery(cx *core.Scope, row *messageRowContent) core.Node {
	m := row.message()
	metrics := galleryLayoutMetrics(kit.Scale(cx), a.chatImageScaleFactor(), a.chatTextScaleFactor(), row.availableWidth())
	out := core.View{Style: core.Style{Gap: kit.Pt(cx, galleryGap), Width: core.Pt(metrics.width)}}
	for start, count := range galleryRows(m.Gallery) {
		line := core.View{Style: core.Style{Gap: kit.Pt(cx, galleryGap), Direction: core.Row}}
		for i := range max(1, count) {
			item := attachment{parent: m, index: start + i}
			if count == 0 {
				line.Children = append(line.Children, a.spoilerGuard(func() attachment { return item }, func(cx *core.Scope) core.Node {
					return a.attachmentFileContent(cx, item.message, a.chatTextScaleFactor, true, false)
				}))
				continue
			}
			line.Children = append(line.Children, a.attachmentPictureTile(cx, func() attachment { return item }, func() core.Points { return metrics.tileH }, true, false, true))
		}
		out.Children = append(out.Children, line)
	}
	return out
}

type richDocKey struct {
	present   bool
	formatted bool
	spacing   bool
	src       string
	emote     string
	actor     emoteActor
	bg, text  core.Color
}

type richDocValue struct {
	doc             textview.Document
	endsInParagraph bool
}

func (a *App) memoizedRichBodyDoc(cx *core.Scope, row *messageRowContent) func() richDocValue {
	msgAt := row.message
	key := core.NewMemo(cx, func() richDocKey {
		m := msgAt()
		if m == nil || !row.usesRichBody(m) {
			return richDocKey{}
		}
		formatted := isFormattedMessage(m)
		src := PMPMessageBody(m)
		if formatted {
			src = PMPMessageFormattedBody(m)
		}
		if cur, ok := row.activeReplacement(); ok {
			formatted = cur.Format == translation.TextHTML
			src = cur.Text
		}
		emote := ""
		var actor emoteActor
		if isEmoteMessage(m) {
			emote = locales.MsgEmote(cx, format.PillTokenA, emoteActionToken)
			actor = messageEmoteActor(locales.For(cx), m)
		}
		p := a.roles()
		return richDocKey{
			present:   true,
			formatted: formatted,
			spacing:   a.autoSpacing.Get(),
			src:       src,
			emote:     emote,
			actor:     actor,
			bg:        p.View,
			text:      p.Text,
		}
	})
	return core.NewMemoFunc(cx, func() richDocValue {
		k := key.Get()
		if !k.present {
			return richDocValue{}
		}
		doc := messageBodyDocument(k.src, k.formatted, k.spacing, k.bg, k.text)
		if k.emote != "" {
			doc = emoteDocument(k.emote, k.actor, doc)
		}
		return richDocValue{doc: doc, endsInParagraph: documentEndsInParagraph(doc)}
	}, nil).Get
}

func (a *App) messageText(cx *core.Scope, row *messageRowContent, metaMode func() trailingMetaMode, richDoc func() richDocValue, trailingSpacer *core.View) core.Node {
	msgAt := row.message
	var updateTextSelection func(core.TextSelection)
	selectable := core.SelectableOff
	if !row.displayOnly {
		selectable = core.SelectableOn
		updateTextSelection = row.onSelection(row.bodyRef)
	}
	plain := func(bodyCx *core.Scope) core.Node {
		var onTouch func(core.TouchEvent)
		if !row.displayOnly {
			onTouch = a.markSelectableTextTouch
		}
		return core.View{
			Ref:             row.bodyRef,
			Selectable:      !row.displayOnly,
			TouchPassive:    onTouch != nil,
			OnTouch:         onTouch,
			OnTextSelection: updateTextSelection,
			Style: core.Style{
				FlexGrow: 1,
				MinWidth: core.Pt(0),
			},
			Children: []core.Node{
				core.Text{
					TestID: "message-body",
					SpansFunc: func() []core.Span {
						text := timelineMessageBodyText(locales.For(bodyCx), msgAt())
						if cur, ok := row.activeReplacement(); ok {
							text = cur.Text
						}
						runs := []string{text}
						if a.autoSpacing.Get() {
							runs = messageSpacingRuns(text)
						}
						last := len(runs) - 1
						spans := make([]core.Span, len(runs), len(runs)+1)
						for i, run := range runs[:last] {
							spans[i] = a.spacedMessageSpan(run)
						}
						spans[last].Content = runs[last]
						if metaMode() == trailingMetaInline {
							spans = append(spans, core.Span{Attachment: trailingSpacer, Selectable: core.SelectableOff})
						}
						return spans
					},
					Selectable: selectable,
					StyleFunc: func() core.Style {
						p := a.roles()
						m := msgAt()
						color := p.Text
						if m != nil && (m.DecryptionError != "" || m.UnsupportedType != "" || m.Unrenderable) {
							color = p.TextSubtle
						}
						return messageBodyStyle(kit.Scale(bodyCx), m, a.chatTextScaleFactor(), color, p.Selection)
					},
				},
			},
		}
	}
	rich := func(cx *core.Scope) core.Node {
		document := func() textview.Document {
			cur := richDoc()
			if cur.endsInParagraph && metaMode() == trailingMetaInline {
				return appendTrailingSpacer(cur.doc)
			}
			return cur.doc
		}
		var body core.Node
		if row.displayOnly {
			body = textview.TextView{
				TestID:            "message-body",
				DocumentFunc:      document,
				Highlighter:       row.highlighter,
				CodeBlockMaxLines: messageCodeBlockMaxLines,
				StyleOf: func(part textview.Part) core.Style {
					return a.messageTextViewStyle(part, msgAt(), a.chatTextScaleFactor())
				},
				CustomSpan: func(c textview.Custom) core.Span {
					switch c.Name {
					case trailingSpacerCustomName:
						return core.Span{Attachment: trailingSpacer, Selectable: core.SelectableOff}
					case "mx_image", "mx_emoticon":
						return a.inlineImageSpan(cx, c, msgAt, a.chatTextScaleFactor)
					case "spaced_text":
						return a.spacedMessageSpan(c.Text)
					case "link":
						label := c.Text
						if label == "" {
							label = c.Attributes["url"]
						}
						return core.Span{Content: label, Style: core.Style{Color: theme.ColorAccent, TextDecoration: core.TextDecorationUnderline}}
					default:
						return a.previewCustomSpan(c, kit.Pt(cx, 16), nil)
					}
				},
			}
		} else {
			body = a.richTextView(cx, richTextViewOptions{
				TestID:       "message-body",
				DocumentFunc: document,
				MsgAt:        msgAt,
				HoveredLink:  row.hoveredLink,
				CustomSpan: func(c textview.Custom) (core.Span, bool) {
					if c.Name == trailingSpacerCustomName {
						return core.Span{Attachment: trailingSpacer, Selectable: core.SelectableOff}, true
					}
					return core.Span{}, false
				},
				OnTextSelection: updateTextSelection,
				OnLinkPress: func(ev textview.LinkPressEvent) {
					if a.hasSelectedMessagesUntracked() {
						return
					}
					if core.CheckLinkURL(ev.URL) == nil {
						cx.OpenURL(ev.URL, nil)
					}
				},
				Highlighter: row.highlighter,
				TextScale:   a.chatTextScaleFactor,
			})
		}
		var onTouch func(core.TouchEvent)
		if !row.displayOnly {
			onTouch = a.markSelectableTextTouch
		}
		return core.View{
			Ref:          row.bodyRef,
			TouchPassive: onTouch != nil,
			OnTouch:      onTouch,
			Style:        core.Style{FlexGrow: 1, MinWidth: core.Pt(0)},
			Children:     []core.Node{body},
		}
	}
	switch row.pool.kind {
	case chatRowPoolRichText:
		return rich(cx)
	case chatRowPoolPlainText:
		if row.displayOnly {
			return plain(cx)
		}
		// A translated replacement can introduce markup without changing the source row's pool.
		return core.Show{When: func() bool { return row.usesRichBody(msgAt()) }, Then: rich, Else: plain}
	case chatRowPoolLocation, chatRowPoolPoll:
		return nil
	case chatRowPoolVisualMedia, chatRowPoolGallery, chatRowPoolFile, chatRowPoolVoiceAudio:
		return core.Show{
			When: func() bool { return showMessageBodyText(msgAt()) },
			Then: func(*core.Scope) core.Node {
				return core.Show{When: func() bool { return row.usesRichBody(msgAt()) }, Then: rich, Else: plain}
			},
		}
	}
	return core.Show{
		When: func() bool { return showMessageBodyText(msgAt()) },
		Then: func(*core.Scope) core.Node {
			return core.Show{
				When: func() bool { return row.usesRichBody(msgAt()) },
				Then: rich,
				Else: func(*core.Scope) core.Node {
					return core.Show{
						When: func() bool {
							m := msgAt()
							return m != nil && (m.IsIgnored || m.IsRedacted)
						},
						Then: func(redCx *core.Scope) core.Node {
							senderIDFn := func() id.UserID {
								if m := msgAt(); m != nil {
									return m.Sender
								}
								return ""
							}
							msgRoomIDFn := func() id.RoomID {
								if m := msgAt(); m != nil {
									return m.RoomID
								}
								return ""
							}
							var redactorPill, senderPill core.Node
							if !row.displayOnly {
								redactorPill = a.adwUserPill(redCx, adwUserPillOptions{
									TextScale: a.chatTextScaleFactor,
									UserID: func() id.UserID {
										if m := msgAt(); m != nil {
											return m.RedactedBySender
										}
										return ""
									},
									RoomID: msgRoomIDFn,
									FallbackName: func() string {
										if m := msgAt(); m != nil {
											return m.RedactedByName
										}
										return ""
									},
								})
								senderPill = a.adwUserPill(redCx, adwUserPillOptions{
									TextScale: a.chatTextScaleFactor,
									UserID:    senderIDFn,
									RoomID:    msgRoomIDFn,
									FallbackName: func() string {
										if m := msgAt(); m != nil {
											return m.DisplayAccount().DisplayName()
										}
										return ""
									},
								})
							}
							return core.View{
								Style: core.Style{
									FlexGrow:   1,
									MinWidth:   core.Pt(0),
									Direction:  core.Row,
									AlignItems: core.AlignCenter,
									Gap:        kit.Pt(redCx, 6),
								},
								Children: []core.Node{
									core.Icon{
										SVGFunc: func() *core.SVG {
											if m := msgAt(); m != nil && m.IsIgnored {
												return lucide.EyeOff()
											}
											return lucide.Trash()
										},
										StyleFunc: func() core.Style {
											return core.Style{
												FontSize:   a.chatTextPt(kit.Pt(redCx, 13)),
												Color:      a.roles().TextSubtle,
												FlexShrink: core.NoShrink,
											}
										},
									},
									core.Text{
										SpansFunc: func() []core.Span {
											m := msgAt()
											if m != nil && m.IsIgnored {
												return []core.Span{{Content: locales.MsgIgnored(redCx)}}
											}
											if m != nil && m.RedactedBySender != "" && a.isUserIgnored(m.RedactedBySender) {
												return []core.Span{{Content: locales.MsgDeletedGeneric(redCx)}}
											}
											return format.RedactedSpans(locales.For(redCx), m, redactorPill, senderPill)
										},
										StyleFunc: func() core.Style {
											return core.Style{
												FlexGrow:   1,
												MinWidth:   core.Pt(0),
												FontSize:   a.chatTextPt(kit.Pt(redCx, 13.5)),
												LineHeight: a.chatTextPt(kit.Pt(redCx, 20)),
												FontStyle:  core.FontStyleItalic,
												Color:      a.roles().TextSubtle,
											}
										},
									},
								},
							}
						},
						Else: plain,
					}
				},
			}
		},
	}
}

func (a *App) messageLinkPreview(cx *core.Scope, row *messageRowContent) (core.Node, func() bool) {
	msgAt := row.message
	if !row.displayOnly {
		return a.linkPreviewCard(cx, row)
	}
	previewAt := func() *state.LinkPreview { return linkPreviewOf(msgAt()) }
	visible := func() bool { return previewAt() != nil && !hidesLinkPreview(msgAt()) }
	if !visible() {
		return nil, visible
	}
	return core.View{
		Style:    core.Style{Direction: core.Row, Gap: kit.Pt(cx, 10), Padding: kit.EdgesXY(kit.Pt(cx, 8), a.chatTextPt(kit.Pt(cx, 7))), Background: theme.ColorCard, CornerRadius: kit.Pt(cx, 10)},
		Children: a.linkPreviewSummary(previewAt, func() bool { return a.mediaShown(msgAt()) }, a.chatTextPt),
	}, visible
}

func (a *App) messageLocation(cx *core.Scope, row *messageRowContent, mediaWidth func() core.Points) core.Node {
	msgAt := row.message
	senderIDFn := func() id.UserID {
		if m := msgAt(); m != nil {
			return m.Sender
		}
		return ""
	}
	msgRoomIDFn := func() id.RoomID {
		if m := msgAt(); m != nil {
			return m.RoomID
		}
		return ""
	}
	openMap := func() {
		if m := msgAt(); isLocationMessage(m) {
			cx.OpenURL(locationMapURL(m.Location), nil)
		}
	}
	isSelf := func() bool {
		m := msgAt()
		return isLocationMessage(m) && m.Location.Self
	}
	var senderPill core.Node
	if !row.displayOnly {
		senderPill = a.adwUserPill(cx, adwUserPillOptions{
			TextScale: a.chatTextScaleFactor,
			UserID:    senderIDFn,
			RoomID:    msgRoomIDFn,
			FallbackName: func() string {
				if m := msgAt(); m != nil {
					return m.DisplayAccount().DisplayName()
				}
				return ""
			},
			TestID: "location-sender-pill",
		})
	}
	title := func() string {
		m := msgAt()
		if !isLocationMessage(m) {
			return ""
		}
		if m.Location.Self {
			name := m.DisplayAccount().DisplayName()
			if name == "" {
				name = string(m.Sender)
			}
			return locales.MsgLocationOfUser(cx, name)
		}
		if m.Location.Description != "" {
			return m.Location.Description
		}
		return locales.MsgLocation(cx)
	}
	thumbNode := core.Show{
		When: func() bool {
			m := msgAt()
			return isLocationMessage(m) && m.Location.ThumbMXC != ""
		},
		Then: func(cx *core.Scope) core.Node {
			picture := a.mediaSource().trackMedia(cx, func() mxmedia.Ref {
				m := msgAt()
				if !isLocationMessage(m) || m.Location.ThumbMXC == "" || !a.mediaShown(m) {
					return mxmedia.Ref{}
				}
				loc := m.Location
				return mxmedia.Ref{MXC: loc.ThumbMXC, File: loc.ThumbFile, MIME: loc.ThumbMime, Use: mxmedia.Inline, Size: inlineImageMaxEdge}
			}, nil)
			view := a.attachmentPicture(cx, msgAt, picture, openMap, func() string {
				return locales.MsgLocationOpenMapLabel(cx, title())
			}, nil)
			view.StyleFunc = func() core.Style {
				w, h := kit.Pt(cx, core.Points(240)), kit.Pt(cx, core.Points(160))
				if m := msgAt(); isLocationMessage(m) {
					w, h = inlineImageBoxSizeScaled(kit.Scale(cx), m.Location.ThumbWidth, m.Location.ThumbHeight, false, a.chatImageScaleFactor(), mediaWidth())
				}
				p := a.roles()
				return core.Style{
					Width:          core.Pt(w),
					Height:         core.Pt(h),
					Margin:         core.Edges{Top: kit.Pt(cx, 4), Bottom: kit.Pt(cx, 2)},
					CornerRadius:   kit.Pt(cx, 10),
					Overflow:       core.Hidden,
					Background:     p.Card,
					BorderWidth:    1,
					BorderColor:    p.Border,
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifyCenter,
				}
			}
			return view
		},
	}
	subtitle := func() string {
		m := msgAt()
		if !isLocationMessage(m) {
			return ""
		}
		if m.Location.Self && m.Location.Description != "" {
			return locales.MsgLocationDescriptionCoordinates(cx, m.Location.Description, formatCoordinates(m.Location))
		}
		return formatCoordinates(m.Location)
	}
	card := core.View{
		LabelFunc: func() string { return locales.MsgLocationOpenMapLabel(cx, title()) },
		Tooltip:   kit.Tooltip(func() string { return locales.MsgLocationOpenMap(cx) }),
		OnPress:   func(core.PressEvent) { openMap() },
		StyleFunc: func() core.Style {
			return core.Style{
				MaxWidth:     core.Pt(kit.Pt(cx, 360)),
				Direction:    core.Row,
				AlignItems:   core.AlignCenter,
				Gap:          kit.Pt(cx, 10),
				Padding:      kit.EdgesXY(kit.Pt(cx, 11), kit.Pt(cx, 9)),
				Margin:       core.Edges{Top: kit.Pt(cx, 4), Bottom: kit.Pt(cx, 2)},
				CornerRadius: kit.Pt(cx, 10),
				Background:   theme.ColorCard,
				BorderWidth:  1,
				BorderColor:  theme.ColorBorder,
				Hover:        &core.Style{Background: theme.ColorHover},
			}
		},
		Children: []core.Node{
			core.Show{
				When: isSelf,
				Then: func(cx *core.Scope) core.Node {
					return a.adwAvatar(
						cx,
						func() id.ContentURIString {
							if m := msgAt(); m != nil {
								return m.DisplayAccount().Avatar()
							}
							return ""
						},
						func() string {
							if m := msgAt(); m != nil {
								return m.DisplayAccount().Abbr()
							}
							return ""
						},
						func() int {
							if m := msgAt(); m != nil {
								return m.DisplayAccount().ColorIndex()
							}
							return 0
						},
						kit.Pt(cx, 36), kit.Pt(cx, 999), kit.Pt(cx, 14),
					)
				},
				Else: func(cx *core.Scope) core.Node {
					return core.View{
						Style: core.Style{
							Width:          core.Pt(kit.Pt(cx, 36)),
							Height:         core.Pt(kit.Pt(cx, 36)),
							CornerRadius:   kit.Pt(cx, 8),
							Background:     theme.ColorHover,
							AlignItems:     core.AlignCenter,
							JustifyContent: core.JustifyCenter,
						},
						Children: []core.Node{
							core.Icon{
								SVG:   lucide.MapPin(),
								Style: core.Style{FontSize: kit.Pt(cx, 17), Color: theme.ColorTextSecondary},
							},
						},
					}
				},
			},
			core.View{
				Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: kit.Pt(cx, 2)},
				Children: []core.Node{
					core.Text{
						SpansFunc: func() []core.Span {
							if isSelf() && senderPill != nil {
								return format.TemplateSpans(locales.MsgLocationOfUser(cx, format.PillTokenA), format.PillSlot{Token: format.PillTokenA, Text: title(), Pill: senderPill})
							}
							return []core.Span{{Content: title()}}
						},
						MaxLines: 1,
						StyleFunc: func() core.Style {
							return core.Style{
								FontSize:   a.chatTextPt(kit.Pt(cx, 13.5)),
								LineHeight: a.chatTextPt(kit.Pt(cx, 20)),
								FontWeight: core.FontWeightSemibold,
								Color:      a.roles().Text,
							}
						},
					},
					core.Text{
						ContentFunc: subtitle,
						MaxLines:    1,
						StyleFunc: func() core.Style {
							return core.Style{FontSize: a.chatTextPt(kit.Pt(cx, 11.5)), Color: a.roles().TextMuted}
						},
					},
				},
			},
			core.View{
				Style: core.Style{
					Width:          core.Pt(kit.Pt(cx, 28)),
					Height:         core.Pt(kit.Pt(cx, 28)),
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifyCenter,
				},
				Children: []core.Node{
					core.Icon{
						SVG:   lucide.FolderOpen(),
						Style: core.Style{FontSize: kit.Pt(cx, 15), Color: theme.ColorTextSecondary},
					},
				},
			},
		},
	}
	return core.View{
		Style:    core.Style{AlignSelf: core.AlignStart},
		Children: []core.Node{thumbNode, card},
	}
}

func (a *App) messageNotice(cx *core.Scope, row *messageRowContent) core.Node {
	msgAt := row.message
	serverNoticeAt := func() *state.ServerNotice {
		m := msgAt()
		if m == nil || m.IsRedacted || m.ServerNotice == nil || !a.isServerNoticeRoom(m.RoomID) {
			return nil
		}
		return m.ServerNotice
	}
	serverNoticeLimit := func() string {
		limit, _ := serverNoticeCard(locales.For(cx), serverNoticeAt())
		return limit
	}
	serverNoticeContact := func() string {
		_, contact := serverNoticeCard(locales.For(cx), serverNoticeAt())
		return contact
	}
	return core.Show{
		When: func() bool { return serverNoticeLimit() != "" || serverNoticeContact() != "" },
		Then: func(cx *core.Scope) core.Node {
			return core.View{
				TestID: "server-notice-card",
				Style: core.Style{
					MaxWidth:     core.Pt(kit.Pt(cx, 360)),
					Padding:      kit.EdgesXY(kit.Pt(cx, 4), kit.Pt(cx, 4)),
					Margin:       core.Edges{Top: kit.Pt(cx, 4), Bottom: kit.Pt(cx, 2)},
					CornerRadius: kit.Pt(cx, 10),
					Background:   theme.ColorCard,
					BorderWidth:  1,
					BorderColor:  theme.ColorBorder,
				},
				Children: []core.Node{
					core.Show{
						When: func() bool { return serverNoticeLimit() != "" },
						Then: func(cx *core.Scope) core.Node {
							return core.View{
								Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 10), Padding: kit.EdgesXY(kit.Pt(cx, 7), kit.Pt(cx, 7))},
								Children: []core.Node{
									core.Icon{
										SVG:   lucide.TriangleAlert(),
										Style: core.Style{FontSize: kit.Pt(cx, 16), Color: theme.ColorTextSecondary},
									},
									core.Text{
										ContentFunc: serverNoticeLimit,
										StyleFunc: func() core.Style {
											return core.Style{FlexShrink: core.Shrink(1), FontSize: a.chatTextPt(kit.Pt(cx, 13.5)), FontWeight: core.FontWeightSemibold, Color: a.roles().Text}
										},
									},
								},
							}
						},
					},
					core.Show{
						When: func() bool { return serverNoticeContact() != "" },
						Then: func(cx *core.Scope) core.Node {
							return core.View{
								TestID:    "server-notice-contact",
								LabelFunc: func() string { return locales.MsgServerNoticeContactAdmin(cx) },
								Tooltip:   kit.Tooltip(func() string { return formatLinkHoverTooltip(locales.For(cx), serverNoticeContact()) }),
								OnPress: func(core.PressEvent) {
									if u := serverNoticeContact(); u != "" {
										cx.OpenURL(u, nil)
									}
								},
								Style: core.Style{
									Direction:    core.Row,
									AlignItems:   core.AlignCenter,
									Gap:          kit.Pt(cx, 10),
									Padding:      kit.EdgesXY(kit.Pt(cx, 7), kit.Pt(cx, 7)),
									CornerRadius: kit.Pt(cx, 7),
									Cursor:       core.CursorPointer,
									Hover:        &core.Style{Background: theme.ColorHover},
								},
								Children: []core.Node{
									core.Icon{
										SVGFunc: func() *core.SVG {
											if strings.HasPrefix(strings.ToLower(serverNoticeContact()), "mailto:") {
												return lucide.Mail()
											}
											return lucide.ExternalLink()
										},
										Style: core.Style{FontSize: kit.Pt(cx, 16), Color: theme.ColorTextSecondary},
									},
									core.Text{
										ContentFunc: func() string { return locales.MsgServerNoticeContactAdmin(cx) },
										StyleFunc: func() core.Style {
											return core.Style{FlexShrink: core.Shrink(1), FontSize: a.chatTextPt(kit.Pt(cx, 13.5)), Color: a.roles().Accent}
										},
									},
								},
							}
						},
					},
				},
			}
		},
	}
}
