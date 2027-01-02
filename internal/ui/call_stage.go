// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/rtc"
	"crychic/internal/state"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

const (
	callGridGap        core.Points = 10
	callStagePadX      core.Points = 16
	callStagePadY      core.Points = 6
	callMinTileW       core.Points = 132
	callMinTileH       core.Points = 96
	callSpotlightPadY  core.Points = 4
	callFilmstripGap   core.Points = 8
	callFilmstripH     core.Points = 84
	callFilmstripTileW core.Points = 132
	callFilmstripTileH core.Points = 76
)

type callTileKind uint8

const (
	callTileParticipant callTileKind = iota
	callTileCamera
	callTileScreen
)

// callTile is one visual cell on the call stage.
// A member with both camera and screen share produces one camera tile and one
// screen tile so either can be pinned or spotlighted independently.
type callTile struct {
	ID         string
	Kind       callTileKind
	MemberID   string
	UserID     id.UserID
	Name       string
	AvatarMXC  id.ContentURIString
	ColorIdx   int
	Own        bool
	AudioMuted bool
	Stream     state.CallStream
}

// buildCallTiles turns room call members and active media streams into stable stage tiles.
func buildCallTiles(
	rc state.RoomCall,
	st state.ActiveCall,
	selfUser id.UserID,
	selfName string,
	selfAvatar id.ContentURIString,
) []callTile {
	camByMember := make(map[string]state.CallStream)
	var screenStreams []state.CallStream
	for _, s := range st.Streams {
		if s.Muted {
			continue
		}
		switch s.Kind {
		case state.CallStreamCamera:
			if _, exists := camByMember[s.MemberID]; !exists {
				camByMember[s.MemberID] = s
			}
		case state.CallStreamScreen:
			screenStreams = append(screenStreams, s)
		}
	}

	tiles := make([]callTile, 0, len(rc.Participants)+len(screenStreams)+1)
	byMember := make(map[string]state.CallParticipant, len(rc.Participants))
	hasLocal := false

	for _, p := range rc.Participants {
		byMember[p.MemberID] = p
		isLocal := (st.LocalMemberID != "" && p.MemberID == st.LocalMemberID) || (st.LocalMemberID == "" && p.Own)
		if isLocal {
			hasLocal = true
		}
		muted := p.AudioMuted
		if isLocal {
			muted = st.Muted
		}
		t := callTile{
			ID:         "member:" + p.MemberID,
			Kind:       callTileParticipant,
			MemberID:   p.MemberID,
			UserID:     p.UserID,
			Name:       p.Name,
			AvatarMXC:  p.AvatarMXC,
			ColorIdx:   p.ColorIdx,
			Own:        isLocal || p.Own,
			AudioMuted: muted,
		}
		if cam, ok := camByMember[p.MemberID]; ok {
			t.Kind = callTileCamera
			t.Stream = cam
		}
		tiles = append(tiles, t)
	}

	// While connecting before room state sync arrives, keep the local user visible.
	if st.Active() && !hasLocal {
		localID := st.LocalMemberID
		if localID == "" {
			localID = "local"
		}
		name := selfName
		if name == "" && selfUser != "" {
			name = string(selfUser)
		}
		t := callTile{
			ID:         "member:" + localID,
			Kind:       callTileParticipant,
			MemberID:   localID,
			UserID:     selfUser,
			Name:       name,
			AvatarMXC:  selfAvatar,
			ColorIdx:   state.ColorIndexFor(string(selfUser)),
			Own:        true,
			AudioMuted: st.Muted,
		}
		if cam, ok := camByMember[localID]; ok {
			t.Kind = callTileCamera
			t.Stream = cam
		}
		tiles = append(tiles, t)
	}

	for _, s := range screenStreams {
		p, ok := byMember[s.MemberID]
		name := p.Name
		if !ok {
			if s.MemberID == st.LocalMemberID {
				name = selfName
			}
			if name == "" {
				name = s.MemberID
			}
		}
		tiles = append(tiles, callTile{
			ID:        "stream:" + s.ID,
			Kind:      callTileScreen,
			MemberID:  s.MemberID,
			UserID:    p.UserID,
			Name:      name,
			AvatarMXC: p.AvatarMXC,
			ColorIdx:  p.ColorIdx,
			Own:       p.Own || (st.LocalMemberID != "" && s.MemberID == st.LocalMemberID),
			Stream:    s,
		})
	}
	return tiles
}

// The stage also allows pinning a local or audio-only tile. Auto layout
// otherwise stays in the grid until someone shares a screen.
func (a *App) resolveCallSpotlight(tiles []callTile) *callTile {
	if pin := a.callPinnedTile.Get(); pin != "" {
		for i := range tiles {
			if tiles[i].ID == pin {
				return &tiles[i]
			}
		}
	}
	layout := a.callLayout.Get()
	if layout == callLayoutGrid || len(tiles) == 0 {
		return nil
	}
	primary := a.callPrimaryStream.Get()
	if primary.ID != "" && (primary.Kind == state.CallStreamScreen || layout == callLayoutSpotlight) {
		for i := range tiles {
			if tiles[i].Stream.ID == primary.ID {
				return &tiles[i]
			}
		}
	}
	for i := range tiles {
		if tiles[i].Kind == callTileScreen {
			return &tiles[i]
		}
	}
	if layout == callLayoutSpotlight {
		return &tiles[0]
	}
	return nil
}

// computeCallGrid returns optimal column count and tile dimensions for video or
// mixed-media tiles inside a container of size (width, height).
func computeCallGrid(factor float32, count int, width, height core.Points, hasVideo bool) (cols int, tileW, tileH core.Points) {
	if count <= 0 {
		return 1, kit.ScalePt(callMinTileW, factor), kit.ScalePt(callMinTileH, factor)
	}
	availW := width - kit.ScalePt(2*callStagePadX, factor)
	if availW < kit.ScalePt(callMinTileW, factor) {
		availW = kit.ScalePt(callMinTileW, factor)
	}
	availH := height - kit.ScalePt(2*callStagePadY, factor)
	if availH < kit.ScalePt(callMinTileH, factor) {
		availH = kit.ScalePt(callMinTileH, factor)
	}

	maxCols := int((availW + kit.ScalePt(callGridGap, factor)) / kit.ScalePt(callMinTileW+callGridGap, factor))
	if maxCols < 1 {
		maxCols = 1
	}
	if maxCols > count {
		maxCols = count
	}

	bestCols := 1
	bestW, bestH := kit.ScalePt(callMinTileW, factor), kit.ScalePt(callMinTileH, factor)
	bestScore := -1.0

	maxRatio := 1.65
	if hasVideo {
		maxRatio = 16.0 / 9.0
	}

	for c := 1; c <= maxCols; c++ {
		rows := (count + c - 1) / c
		w := core.Points(math.Floor(float64(availW-core.Points(c-1)*kit.ScalePt(callGridGap, factor)) / float64(c)))
		h := core.Points(math.Floor(float64(availH-core.Points(rows-1)*kit.ScalePt(callGridGap, factor)) / float64(rows)))
		fitsVertically := h >= kit.ScalePt(callMinTileH, factor)
		if h < kit.ScalePt(callMinTileH, factor) {
			h = kit.ScalePt(callMinTileH, factor)
		}
		if maxH := core.Points(math.Floor(float64(w) * 0.78)); h > maxH && maxH >= kit.ScalePt(callMinTileH, factor) {
			h = maxH
		}
		if maxW := core.Points(math.Floor(float64(h) * maxRatio)); w > maxW && maxW >= kit.ScalePt(callMinTileW, factor) {
			w = maxW
		}
		if count == 1 && !hasVideo && w > kit.ScalePt(340, factor) {
			w = kit.ScalePt(340, factor)
			if h > kit.ScalePt(220, factor) {
				h = kit.ScalePt(220, factor)
			}
		}
		score := float64(w * h)
		if fitsVertically {
			score += 1e9
		}
		if score > bestScore {
			bestScore = score
			bestCols = c
			bestW = w
			bestH = h
		}
	}
	return bestCols, bestW, bestH
}

func (a *App) activeRoomCallTiles(roomID id.RoomID) []callTile {
	a.observeAccountState()
	var rc state.RoomCall
	var selfUser id.UserID
	var selfName string
	var selfAvatar id.ContentURIString
	withCallsStore(a, func(s *state.Store) {
		rc = s.Calls[roomID]
		selfUser = s.Account.UserID
		selfName = s.Account.DisplayName
		selfAvatar = s.Account.AvatarMXC
	})
	st := a.activeCall.Get()
	return buildCallTiles(rc, st, selfUser, selfName, selfAvatar)
}

func (a *App) renderCallStreamSurface(cx *core.Scope, stream callStreamKey, target callVideoTarget, demand rtc.VideoDemand) core.Node {
	if a.presentation.target.Get() != target || (target != systemPiP && cx.Env().Lifecycle() == core.LifecycleBackground) {
		return nil
	}
	if frame := a.presentation.bindVideo(cx, stream, target, demand); frame != nil {
		img := core.Image{
			TestID:     "call-stream-surface-" + stream.ID,
			SourceFunc: func() core.ImageSource { return core.ImageSource{Pixels: frame.Get(), Frozen: true} },
			ResizeMode: core.Contain,
			Style:      core.Style{Width: core.Pct(100), Height: core.Pct(100)},
		}
		if kit.IsMobilePlatform(cx) && target != systemPiP && stream.ID == a.callPrimaryStream.GetUntracked().ID {
			var ref core.Ref
			cx.WatchBounds(func() *core.Ref { return &ref }, func(e core.BoundsEvent) {
				a.presentation.sysPiPSourceRect.Set(e.Frame)
			})
			return core.View{
				Ref:      &ref,
				Style:    core.Style{Width: core.Pct(100), Height: core.Pct(100)},
				Children: []core.Node{img},
			}
		}
		return img
	}
	if target == floatingPiP || target == systemPiP {
		return nil
	}
	var width, height int
	for _, s := range a.activeCall.GetUntracked().Streams {
		if s.ID == stream.ID {
			width, height = s.Width, s.Height
			break
		}
	}
	icon := lucide.Video
	if stream.Kind == state.CallStreamScreen {
		icon = lucide.Monitor
	}
	return core.View{
		TestID: "call-stream-surface-" + stream.ID,
		Style: core.Style{
			Width:          core.Pct(100),
			Height:         core.Pct(100),
			Background:     theme.ColorRail,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			Gap:            kit.Pt(cx, 6),
		},
		Children: []core.Node{
			core.Icon{
				SVG:   icon(),
				Style: core.Style{FontSize: kit.Pt(cx, 26), Color: theme.ColorTextSecondary},
			},
			core.Show{
				When: func() bool { return width > 0 && height > 0 },
				Then: func(*core.Scope) core.Node {
					return core.Text{
						Content: fmt.Sprintf("%dx%d", width, height),
						Style:   core.Style{FontSize: kit.Pt(cx, 11.5), Color: theme.ColorTextMuted},
					}
				},
			},
		},
	}
}

func (a *App) callStageHeader(cx *core.Scope, roomID func() id.RoomID, tiles func() []callTile) core.Node {
	showLayoutToggle := func() bool {
		return len(tiles()) > 1 && (a.activeCall.Get().HasVideoStreams() || a.callPinnedTile.Get() != "" || a.callLayout.Get() == callLayoutSpotlight)
	}
	return core.View{
		Style: core.Style{
			Height:         core.Pt(kit.Pt(cx, 34)),
			FlexShrink:     core.NoShrink,
			Direction:      core.Row,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifySpaceBetween,
			Padding:        kit.EdgesXY(kit.Pt(cx, 14), 0),
			Gap:            kit.Pt(cx, 8),
		},
		Children: []core.Node{
			// Quiet status line: permanent signal button + duration + member count + optional notices.
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 8), FlexGrow: 1, MinWidth: core.Pt(0)},
				Children: []core.Node{
					a.callStatsHost().Button(cx, core.PlaceBottom, core.AlignStart, "call-stage-stats"),
					core.Text{
						TestID:      "call-stage-status",
						ContentFunc: func() string { return a.callStatusText(locales.For(cx)) },
						MaxLines:    1,
						Style:       core.Style{FontSize: kit.Pt(cx, 12.5), FontWeight: core.FontWeightMedium, Color: theme.ColorTextSecondary, FlexShrink: core.NoShrink},
					},
					core.Text{
						ContentFunc: func() string {
							n := len(a.roomCall(roomID()).Participants)
							if n == 0 {
								n = len(tiles())
							}
							return locales.CallMembers(cx, n)
						},
						MaxLines: 1,
						Style:    core.Style{FontSize: kit.Pt(cx, 12), Color: theme.ColorTextMuted, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
					},
					a.callNoticesButton(cx, "call-stage-notices"),
				},
			},
			// Right stage view controls: .flat 32x32 buttons matching the room header.
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 2), FlexShrink: core.NoShrink},
				Children: []core.Node{
					core.Show{
						When: showLayoutToggle,
						Then: func(cx *core.Scope) core.Node {
							isSpotlight := func() bool {
								return a.resolveCallSpotlight(tiles()) != nil
							}
							btn := kit.IconButton(cx,
								func() *core.SVG {
									if isSpotlight() {
										return lucide.LayoutGrid()
									}
									return lucide.LayoutPanelTop()
								},
								func() string {
									if isSpotlight() {
										return locales.CallLayoutGrid(cx)
									}
									return locales.CallLayoutSpotlight(cx)
								},
								nil,
								a.callAction(cx, func() { a.toggleCallLayout(tiles()) }),
							)
							btn.TestID = "call-stage-layout-toggle"
							return btn
						},
					},
					a.callWindowButtons(cx),
					core.Show{When: func() bool { return a.role != callWindow && !a.tabletopStage() }, Then: func(cx *core.Scope) core.Node {
						expanded := func() bool { return a.callStage.Get() == callStageExpanded }
						btn := kit.IconButton(cx,
							func() *core.SVG {
								if expanded() {
									return lucide.Minimize2()
								}
								return lucide.Maximize2()
							},
							func() string {
								if expanded() {
									return locales.CallRestoreStage(cx)
								}
								return locales.CallExpandStage(cx)
							},
							expanded,
							a.callAction(cx, a.toggleExpandCallStage),
						)
						btn.TestID = "call-stage-expand"
						return btn
					}},
					func() core.Node {
						if a.role == callWindow {
							return nil
						}
						btn := kit.IconButton(cx,
							lucide.ChevronUp,
							func() string { return locales.CallHideStage(cx) },
							nil,
							a.callAction(cx, func() { a.callStage.Set(callStageCollapsed) }),
						)
						btn.TestID = "call-stage-collapse"
						return btn
					}(),
				},
			},
		},
	}
}

func (a *App) callTileDisplayName(cx *core.Scope, t callTile) string {
	name := t.Name
	if t.Own && name != "" {
		name = name + " (" + locales.CallYou(cx) + ")"
	}
	if t.Kind == callTileScreen {
		if name == "" {
			return locales.CallScreenShareBadge(cx)
		}
		return locales.CallSharedScreen(cx, name)
	}
	return name
}

// callAudioParticipantView renders a borderless, card-free voice presence item:
// circular avatar with accent speaking ring, clean name underneath, and inline
// monochrome muted indicator.
func (a *App) callAudioParticipantView(cx *core.Scope, item func() callTile, dense func() bool) core.Node {
	level := speakingRing(cx, func() bool {
		return a.activeCall.Get().Speaking[item().MemberID]
	})
	instance := a.activeCall.GetUntracked().InstanceID
	tileLabel := func() string { return a.callTileDisplayName(cx, item()) }

	user := func() id.UserID { return item().UserID }
	return a.callPeerAudioMenu(cx, user, core.Untracked(cx, item).Own, nil, core.View{
		TestID:    "call-tile-" + core.Untracked(cx, item).ID,
		LabelFunc: tileLabel,
		OnPress: func(e core.PressEvent) {
			if !a.currentCall(instance) {
				return
			}
			t := item()
			if e.Clicks == 2 && a.role != callWindow {
				a.toggleExpandCallStage()
				return
			}
			a.togglePinCallTile(t.ID)
		},
		Style: core.Style{
			Direction:      core.Column,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			Gap:            kit.Pt(cx, 6),
			Padding:        kit.EdgesXY(kit.Pt(cx, 10), kit.Pt(cx, 6)),
			CornerRadius:   kit.Pt(cx, 10),
			Cursor:         core.CursorPointer,
			Hover:          &core.Style{Background: theme.ColorHover},
		},
		Children: []core.Node{
			core.View{
				StyleFunc: func() core.Style {
					ring := core.Interpolate(level, core.Interpolation{
						Input:  []float64{0, 1},
						Colors: []core.Color{core.Transparent, a.roles().Accent},
					})
					return core.Style{
						CornerRadius: kit.Pt(cx, 999),
						BorderWidth:  kit.Pt(cx, 2.5),
						Padding:      core.All(kit.Pt(cx, 2)),
						Animated:     &core.AnimatedStyle{BorderColor: ring},
					}
				},
				Children: []core.Node{
					core.Show{
						When: dense,
						Then: func(cx *core.Scope) core.Node {
							return a.adwAvatar(cx,
								func() id.ContentURIString { return item().AvatarMXC },
								func() string { return state.AbbrFor(item().Name) },
								func() int { return item().ColorIdx },
								kit.Pt(cx, 44), kit.Pt(cx, 999), kit.Pt(cx, 16))
						},
						Else: func(cx *core.Scope) core.Node {
							return a.adwAvatar(cx,
								func() id.ContentURIString { return item().AvatarMXC },
								func() string { return state.AbbrFor(item().Name) },
								func() int { return item().ColorIdx },
								kit.Pt(cx, 56), kit.Pt(cx, 999), kit.Pt(cx, 20))
						},
					},
				},
			},
			core.View{
				Style: core.Style{
					Direction:      core.Row,
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifyCenter,
					Gap:            kit.Pt(cx, 4),
					MaxWidth:       core.Pt(kit.Pt(cx, 124)),
				},
				Children: []core.Node{
					core.Text{
						ContentFunc: tileLabel,
						MaxLines:    1,
						Style: core.Style{
							FontSize:   kit.Pt(cx, 12.5),
							FontWeight: core.FontWeightMedium,
							Color:      theme.ColorText,
							FlexShrink: core.Shrink(1),
							MinWidth:   core.Pt(0),
						},
					},
					core.Show{
						When: func() bool { return item().AudioMuted },
						Then: func(*core.Scope) core.Node {
							return core.Icon{
								SVG:   lucide.MicOff(),
								Style: core.Style{FontSize: kit.Pt(cx, 12), Color: theme.ColorTextMuted, FlexShrink: core.NoShrink},
							}
						},
					},
					a.callPeerMutedIcon(cx, user, kit.Pt(cx, 12)),
					a.callReceiveHealthIcon(cx, func() string { return item().MemberID }, kit.Pt(cx, 12)),
				},
			},
		},
	})
}

// callMediaTileView renders a borderless rounded surface for video, screen share,
// spotlight, or filmstrip tiles.
func (a *App) callMediaTileView(cx *core.Scope, overlay *callStageOverlay, item func() callTile, style func() core.Style, filmstrip bool) core.Node {
	hovered := core.NewSignal(cx, false)
	level := speakingRing(cx, func() bool {
		t := item()
		return t.Kind != callTileScreen && a.activeCall.Get().Speaking[t.MemberID]
	})
	isPinned := func() bool {
		id := item().ID
		return id != "" && a.callPinnedTile.Get() == id
	}
	instance := a.activeCall.GetUntracked().InstanceID
	tileLabel := func() string { return a.callTileDisplayName(cx, item()) }
	stream := core.NewMemo(cx, func() callStreamKey {
		s := item().Stream
		return callStreamKey{instance: a.activeCall.Get().InstanceID, ID: s.ID, Kind: s.Kind}
	})

	avatarSize := kit.Pt(cx, core.Points(54))
	avatarFont := kit.Pt(cx, core.Points(20))
	if filmstrip {
		avatarSize = kit.Pt(cx, 34)
		avatarFont = kit.Pt(cx, 13)
	}

	user := func() id.UserID { return item().UserID }
	togglePin := a.callAction(cx, func() {
		overlay.show()
		a.togglePinCallTile(item().ID)
	})
	t0 := core.Untracked(cx, item)
	return a.callPeerAudioMenu(cx, user, t0.Own || t0.Kind == callTileScreen, style, core.View{
		TestID:    "call-tile-" + t0.ID,
		LabelFunc: tileLabel,
		OnMouseEnter: func(core.MouseEvent) {
			hovered.Set(true)
		},
		OnMouseLeave: func(core.MouseEvent) {
			hovered.Set(false)
		},
		OnPress: func(e core.PressEvent) {
			if !a.currentCall(instance) {
				return
			}
			switch {
			case e.Clicks == 2 && a.role != callWindow:
				overlay.show()
				a.toggleExpandCallStage()
			case filmstrip || !overlay.floating():
				togglePin()
			default:
				overlay.toggle()
			}
		},
		StyleFunc: func() core.Style {
			p := a.roles()
			st := style()
			st.Position = core.Relative
			st.Overflow = core.Hidden
			st.CornerRadius = kit.Pt(cx, 10)
			st.Background = p.Fill
			if item().Kind == callTileCamera || item().Kind == callTileScreen {
				st.Background = p.Rail
			}
			st.AlignItems = core.AlignCenter
			st.JustifyContent = core.JustifyCenter
			st.Cursor = core.CursorPointer
			return st
		},
		Children: []core.Node{
			// Rebuild when the tile's stream changes so the surface never
			// keeps watching the previous stream.
			core.Dynamic(func(cx *core.Scope) core.Node {
				if key := stream.Get(); key.ID != "" {
					target := embeddedStage
					if a.role == callWindow {
						target = detachedStage
					}
					if filmstrip {
						return a.renderCallStreamSurface(cx, key, target, rtc.VideoDemand{Kind: rtc.VideoPresentationThumbnail, MaxWidth: 320, MaxHeight: 180})
					}
					return a.renderCallStreamSurface(cx, key, target, rtc.VideoDemand{Kind: rtc.VideoPresentationStage, MaxWidth: 1920, MaxHeight: 1080})
				}
				return core.View{
					StyleFunc: func() core.Style {
						ring := core.Interpolate(level, core.Interpolation{
							Input:  []float64{0, 1},
							Colors: []core.Color{core.Transparent, a.roles().Accent},
						})
						return core.Style{
							CornerRadius: kit.Pt(cx, 999),
							BorderWidth:  kit.Pt(cx, 2.5),
							Padding:      core.All(kit.Pt(cx, 2)),
							Animated:     &core.AnimatedStyle{BorderColor: ring},
						}
					},
					Children: []core.Node{
						a.adwAvatar(cx,
							func() id.ContentURIString { return item().AvatarMXC },
							func() string { return state.AbbrFor(item().Name) },
							func() int { return item().ColorIdx },
							avatarSize, kit.Pt(cx, 999), avatarFont),
					},
				}
			}),
			// Subtle borderless label overlay at bottom of media tile.
			core.View{
				Style: core.Style{
					Position:       core.Absolute,
					Left:           core.Pt(kit.Pt(cx, 8)),
					Right:          core.Pt(kit.Pt(cx, 8)),
					Bottom:         core.Pt(kit.Pt(cx, 8)),
					Direction:      core.Row,
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifySpaceBetween,
					Gap:            kit.Pt(cx, 6),
				},
				Children: []core.Node{
					core.View{
						Style: core.Style{
							Direction:    core.Row,
							AlignItems:   core.AlignCenter,
							Gap:          kit.Pt(cx, 5),
							Padding:      kit.EdgesXY(kit.Pt(cx, 8), kit.Pt(cx, 3)),
							CornerRadius: kit.Pt(cx, 6),
							Background:   theme.ColorPopover,
							FlexShrink:   core.Shrink(1),
							MinWidth:     core.Pt(0),
						},
						Children: []core.Node{
							core.Show{
								When: func() bool { return item().Kind == callTileScreen },
								Then: func(*core.Scope) core.Node {
									return core.Icon{
										SVG:   lucide.Monitor(),
										Style: core.Style{FontSize: kit.Pt(cx, 12), Color: theme.ColorTextSecondary, FlexShrink: core.NoShrink},
									}
								},
							},
							core.Text{
								ContentFunc: tileLabel,
								MaxLines:    1,
								Style: core.Style{
									FontSize:   kit.Pt(cx, 12),
									FontWeight: core.FontWeightMedium,
									Color:      theme.ColorText,
									FlexShrink: core.Shrink(1),
									MinWidth:   core.Pt(0),
								},
							},
							core.Show{
								When: func() bool { return item().AudioMuted && item().Kind != callTileScreen },
								Then: func(*core.Scope) core.Node {
									return core.Icon{
										SVG:   lucide.MicOff(),
										Style: core.Style{FontSize: kit.Pt(cx, 12), Color: theme.ColorTextSecondary, FlexShrink: core.NoShrink},
									}
								},
							},
							a.callPeerMutedIcon(cx, user, kit.Pt(cx, 12)),
							a.callReceiveHealthIcon(cx, func() string {
								if t := item(); t.Kind != callTileScreen {
									return t.MemberID
								}
								return ""
							}, kit.Pt(cx, 12)),
						},
					},
					core.Show{
						When: func() bool {
							return hovered.Get() || isPinned() || (!filmstrip && kit.TouchInput(cx) && overlay.visible.Get())
						},
						Then: func(cx *core.Scope) core.Node {
							return core.View{
								LabelFunc: func() string {
									if isPinned() {
										return locales.CallUnpin(cx)
									}
									return locales.CallPin(cx)
								},
								Tooltip: kit.Tooltip(func() string {
									if isPinned() {
										return locales.CallUnpin(cx)
									}
									return locales.CallPin(cx)
								}),
								OnPress: func(core.PressEvent) { togglePin() },
								StyleFunc: func() core.Style {
									p := a.roles()
									bg := p.Popover
									if isPinned() {
										bg = p.Active
									}
									return core.Style{
										Width:          core.Pt(kit.Pt(cx, 24)),
										Height:         core.Pt(kit.Pt(cx, 24)),
										CornerRadius:   kit.Pt(cx, 6),
										Background:     bg,
										AlignItems:     core.AlignCenter,
										JustifyContent: core.JustifyCenter,
										FlexShrink:     core.NoShrink,
										Hover:          &core.Style{Background: p.Hover},
									}
								},
								Children: []core.Node{
									core.Icon{
										SVGFunc: func() *core.SVG {
											if isPinned() {
												return lucide.PinOff()
											}
											return lucide.Pin()
										},
										Style: core.Style{FontSize: kit.Pt(cx, 12), Color: theme.ColorTextSecondary},
									},
								},
							}
						},
					},
				},
			},
		},
	})
}

// roomCallStage renders the active call's interactive stage inside its room.
func (a *App) roomCallStage(cx *core.Scope) core.Node {
	roomID := func() id.RoomID { return a.activeCall.Get().RoomID }

	return core.Show{
		// Keep the stage mounted in its holder even while its conversation is folded away.
		When: func() bool {
			if a.role == callWindow {
				return a.activeCall.Get().Active()
			}
			p := a.splitPane()
			return a.hasRoomStage() || p != nil && p.ui.hasRoomStage()
		},
		Then: a.callContent(func(cx *core.Scope) core.Node {
			tilesMemo := core.NewMemoFunc(cx, func() []callTile {
				return a.activeRoomCallTiles(roomID())
			}, slices.Equal[[]callTile])

			spotlightID := core.NewMemo(cx, func() string {
				if sp := a.resolveCallSpotlight(tilesMemo.Get()); sp != nil {
					return sp.ID
				}
				return ""
			})

			spotlightTile := func() callTile {
				id := spotlightID.Get()
				for _, t := range tilesMemo.Get() {
					if t.ID == id {
						return t
					}
				}
				ts := tilesMemo.Get()
				if len(ts) > 0 {
					return ts[0]
				}
				return callTile{}
			}

			filmstripTiles := core.NewMemoFunc(cx, func() []callTile {
				spID := spotlightID.Get()
				if spID == "" {
					return nil
				}
				ts := tilesMemo.Get()
				out := make([]callTile, 0, len(ts))
				for _, t := range ts {
					if t.ID != spID {
						out = append(out, t)
					}
				}
				return out
			}, slices.Equal[[]callTile])

			hasVideo := core.NewMemo(cx, func() bool { return a.activeCall.Get().HasVideoStreams() }).Get
			overlay := newCallStageOverlay(cx, hasVideo)
			denseAudio := func() bool { return len(tilesMemo.Get()) > 4 }

			return core.View{
				TestID:     "call-stage",
				OnFocusIn:  func() { overlay.focused.Set(true) },
				OnFocusOut: func() { overlay.focused.Set(false) },
				StyleFunc: func() core.Style {
					p := a.roles()
					st := core.Style{
						Direction:   core.Column,
						Background:  p.Sidebar,
						Borders:     core.Edges{Bottom: 1},
						BorderColor: p.Hairline,
						Overflow:    core.Hidden,
					}
					if a.role == callWindow || a.tabletopStage() || a.callStage.Get() == callStageExpanded {
						st.FlexGrow = 1
						st.MinHeight = core.Pt(0)
						st.Borders = core.Edges{}
					} else {
						st.FlexShrink = core.NoShrink
						st.Height = core.Pt(a.clampedCallStageHeight(cx))
					}
					return st
				},
				Children: []core.Node{
					a.callStageHeader(cx, roomID, tilesMemo.Get),
					// Stage canvas: Spotlight+Filmstrip, Video Grid, or Light Audio Presence.
					core.LayoutBuilder{
						Style: core.Style{
							FlexGrow:  1,
							MinHeight: core.Pt(0),
							Direction: core.Column,
							Overflow:  core.Hidden,
						},
						Build: func(cx *core.Scope, box core.LayoutBox) core.Node {
							type callGridSize struct{ w, h core.Points }
							gridDims := core.NewMemo(cx, func() callGridSize {
								_, w, h := computeCallGrid(kit.Scale(cx), len(tilesMemo.Get()), box.Width(), box.Height(), hasVideo())
								return callGridSize{w: w, h: h}
							})

							showFilmstrip := core.NewMemo(cx, func() bool {
								const minHeight = callMinTileH + 2*callSpotlightPadY + callFilmstripGap + callFilmstripH
								return box.Height() >= kit.Pt(cx, minHeight) && len(filmstripTiles.Get()) > 0
							}).Get
							canvas := core.Show{
								When: func() bool { return spotlightID.Get() != "" },
								Then: func(cx *core.Scope) core.Node {
									return core.View{
										TestID: "call-stage-spotlight",
										Style: core.Style{
											FlexGrow:  1,
											MinHeight: core.Pt(0),
											Direction: core.Column,
											Padding:   kit.EdgesXY(kit.Pt(cx, callStagePadX), kit.Pt(cx, callSpotlightPadY)),
											Gap:       kit.Pt(cx, callFilmstripGap),
										},
										Children: []core.Node{
											core.View{
												Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0), Width: core.Pct(100)},
												Children: []core.Node{
													// Remount when the spotlight moves to another tile so
													// nothing from the previous tile carries over.
													core.Dynamic(func(cx *core.Scope) core.Node {
														spotlightID.Get()
														return a.callMediaTileView(cx, overlay, spotlightTile, func() core.Style {
															return core.Style{Width: core.Pct(100), Height: core.Pct(100)}
														}, false)
													}),
												},
											},
											core.Show{
												When: showFilmstrip,
												Then: func(cx *core.Scope) core.Node {
													return core.Scroll{
														TestID:        "call-stage-filmstrip",
														Horizontal:    true,
														HideIndicator: true,
														Style:         core.Style{Height: core.Pt(kit.Pt(cx, callFilmstripH)), FlexShrink: core.NoShrink, Width: core.Pct(100)},
														Children: []core.Node{
															core.View{
																Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 8), Height: core.Pt(kit.Pt(cx, callFilmstripH)), FlexShrink: core.NoShrink},
																Children: []core.Node{
																	core.Each(filmstripTiles.Get, func(t callTile) string { return t.ID },
																		func(cx *core.Scope, item func() callTile, _ func() int) core.Node {
																			return a.callMediaTileView(cx, overlay, item, func() core.Style {
																				return core.Style{
																					Width:      core.Pt(kit.Pt(cx, callFilmstripTileW)),
																					Height:     core.Pt(kit.Pt(cx, callFilmstripTileH)),
																					FlexShrink: core.NoShrink,
																				}
																			}, true)
																		}),
																},
															},
														},
													}
												},
											},
										},
									}
								},
								Else: func(cx *core.Scope) core.Node {
									return core.Show{
										When: hasVideo,
										Then: func(cx *core.Scope) core.Node {
											return core.Scroll{
												TestID: "call-stage-grid",
												Style:  core.Style{FlexGrow: 1, MinHeight: core.Pt(0), Width: core.Pct(100)},
												Children: []core.Node{
													core.View{
														Style: core.Style{
															Direction:      core.Row,
															Wrap:           core.Wrap,
															JustifyContent: core.JustifyCenter,
															AlignItems:     core.AlignCenter,
															AlignContent:   core.AlignCenter,
															Gap:            kit.Pt(cx, callGridGap),
															Padding:        kit.EdgesXY(kit.Pt(cx, callStagePadX), kit.Pt(cx, callStagePadY)),
															MinHeight:      core.Pct(100),
														},
														Children: []core.Node{
															core.Each(tilesMemo.Get, func(t callTile) string { return t.ID },
																func(cx *core.Scope, item func() callTile, _ func() int) core.Node {
																	return a.callMediaTileView(cx, overlay, item, func() core.Style {
																		d := gridDims.Get()
																		return core.Style{
																			Width:      core.Pt(d.w),
																			Height:     core.Pt(d.h),
																			FlexShrink: core.NoShrink,
																		}
																	}, false)
																}),
														},
													},
												},
											}
										},
										Else: func(cx *core.Scope) core.Node {
											return core.Scroll{
												TestID: "call-stage-grid",
												Style:  core.Style{FlexGrow: 1, MinHeight: core.Pt(0), Width: core.Pct(100)},
												Children: []core.Node{
													core.View{
														Style: core.Style{
															Direction:      core.Row,
															Wrap:           core.Wrap,
															JustifyContent: core.JustifyCenter,
															AlignItems:     core.AlignCenter,
															AlignContent:   core.AlignCenter,
															ColumnGap:      kit.Pt(cx, 20),
															RowGap:         kit.Pt(cx, 12),
															Padding:        kit.EdgesXY(kit.Pt(cx, callStagePadX), kit.Pt(cx, 4)),
															MinHeight:      core.Pct(100),
														},
														Children: []core.Node{
															core.Each(tilesMemo.Get, func(t callTile) string { return t.ID },
																func(cx *core.Scope, item func() callTile, _ func() int) core.Node {
																	return a.callAudioParticipantView(cx, item, denseAudio)
																}),
														},
													},
												},
											}
										},
									}
								},
							}
							return core.Group{canvas, core.Show{When: func() bool { return !a.tabletopStage() }, Then: func(cx *core.Scope) core.Node {
								return a.callStageControls(cx, overlay, showFilmstrip)
							}}}
						},
					},
				},
			}
		}),
	}
}

// callStageResizeHandle sits between the docked call stage and the chat timeline.
func (a *App) callStageResizeHandle(cx *core.Scope) core.Node {
	var start core.Points
	hovered := core.NewSignal(cx, base.HandleIdle)
	return core.Show{
		When: func() bool {
			return a.stagePane() == a && !a.tabletopStage() && a.callStage.Get() == callStageDocked
		},
		Then: a.callContent(func(cx *core.Scope) core.Node {
			instance := a.activeCall.GetUntracked().InstanceID
			resize := func(d core.Points) {
				if !cx.Disposed() && a.currentCall(instance) {
					a.setCallStageHeight(cx, start+d)
				}
			}
			return base.ResizeHandle{
				Axis:          base.Vertical,
				Thickness:     kit.Pt(cx, 6),
				Label:         locales.CallResizeStage(cx),
				TestID:        "call-stage-resize",
				OnStateChange: a.resizeHandleState(hovered),
				OnDragStart:   a.callAction(cx, func() { start = a.clampedCallStageHeight(cx) }),
				OnDragMove:    resize,
				OnDragEnd:     resize,
				OnDoublePress: a.callAction(cx, a.resetCallStageHeight),
				StyleFunc: func() core.Style {
					p := a.roles()
					h := core.Points(1)
					bg := p.Hairline
					if st := hovered.Get(); st == base.HandleHovered || st == base.HandleDragging {
						h = kit.Pt(cx, 2)
						bg = p.FillStronger
					}
					return core.Style{
						Width:      core.Pct(100),
						Height:     core.Pt(h),
						Background: bg,
					}
				},
			}
		}),
	}
}
