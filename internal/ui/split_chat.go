// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"crychic/internal/theme"
)

func (a *App) splitPane() *ChatPane {
	if a.WindowController == nil || a.split == nil {
		return nil
	}
	return a.split.Get()
}

func (a *App) activeConversation() *App {
	if a.splitPane() != nil {
		if p := a.activeChat.Get(); p != nil {
			return p.ui
		}
	}
	return a
}

func (a *App) canSplitChat() bool {
	return a.WindowController != nil && a.split != nil && a.geometry().fitsSplit(a.uiPt(minChatPaneWidth))
}

func (a *App) dualChat() bool { return a.splitPane() != nil && a.canSplitChat() }

func (a *App) paneShown() bool {
	return a.splitPane() == nil || a.dualChat() || a.activeChat.Get() == &a.ChatPane
}

func (a *App) openSplitChat(room id.RoomID) {
	if !a.canSplitChat() {
		return
	}
	a = a.mainUI
	sess := a.chatSession(room)
	if sess == nil {
		return
	}
	a.cx.Run(func() {
		a.cx.Batch(func() {
			if a.selectedRoom.GetUntracked() == "" {
				a.selectRoom(room)
			}
			a.activePane.Set(paneChat)
			p := a.split.GetUntracked()
			if p == nil {
				// Own the session outside the menu and all transient placements.
				owner := a.cx.Child()
				a.splitSeq++
				owner.Run(func() {
					p = a.mountChatPane(owner, a.WindowController, fmt.Sprintf("split:%d:%d", a.windowID, a.splitSeq), sess, room)
					p.ui.dismissKeyboardOnNav(owner)
				})
				a.split.Set(p)
				p.ui.closeRoomNotification(room)
			} else {
				p.ui.selectRoom(room)
			}
			p.activate()
			p.ui.requestComposerFocus()
		})
	})
}

func (a *App) closeSplitChat() {
	if p := a.splitPane(); p != nil {
		a.mainUI.activate()
		a.split.Set(nil)
		p.ui.rootCx.Dispose()
	}
}

func (a *App) splitContent(cx *core.Scope) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		p := a.splitPane()
		if p == nil {
			return nil
		}
		return core.Untracked(cx, func() core.Node {
			b := p.ui
			return core.Group{b.catchBoundary("split pane", nil, b.mainPane), b.accountDialogs(cx)}
		})
	})
}

func (a *App) conversations(cx *core.Scope, primary, secondary *core.Holder) func(core.EnvEdges) core.Node {
	row := new(core.Ref)
	animateLayoutOnToggle(cx, row, a.dualChat, a.geometry, func() core.LayoutAnimation {
		p := a.splitPane()
		if a.resizingPane || a.chatView.IsMotionHeld() || p != nil && p.chatView.IsMotionHeld() || a.geometry().posture != flat {
			return core.LayoutAnimation{}
		}
		return motionPaneLayoutAnim()
	})
	slot := func(holder *core.Holder, name string, shown func() bool) core.Node {
		return core.Show{When: shown, Then: func(*core.Scope) core.Node {
			return core.View{
				TestID:   name,
				Style:    core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), MinWidth: core.Pt(0), Overflow: core.Hidden},
				Children: []core.Node{holder.Place()},
			}
		}}
	}
	return func(insets core.EnvEdges) core.Node {
		return core.View{
			Ref:   row,
			Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Direction: core.Row, PaddingEnv: insets, Background: theme.ColorView},
			Children: []core.Node{
				slot(primary, "chat-primary", a.paneShown),
				slot(secondary, "chat-secondary", func() bool {
					p := a.splitPane()
					return p != nil && p.ui.paneShown()
				}),
				core.Show{When: a.dualChat, Then: func(*core.Scope) core.Node {
					return core.View{
						PointerEvents: core.PointerEventsNone,
						Style:         core.Style{Position: core.Absolute, Left: core.Pct(50), Top: core.Pt(0), Bottom: core.Pt(0), Width: core.Pt(1), Background: theme.ColorHairline},
					}
				}},
			}}
	}
}

func (a *App) hasRoomStage() bool {
	return a.selectedInvite.Get() == "" && a.callStageVisible(a.selectedRoom.Get())
}

// The same room can be open twice. Keep one stage, preferring the primary
// whenever it is visible, even if focus moves between the two editors.
func (a *App) stagePane() *App {
	if a.detachedChat() {
		return nil
	}
	if a.splitPane() != nil {
		a = a.mainUI
	}
	if a.paneShown() && a.hasRoomStage() {
		return a
	}
	if p := a.splitPane(); p != nil && p.ui.paneShown() && p.ui.hasRoomStage() {
		return p.ui
	}
	return nil
}

func (a *App) tabletopStage() bool { return a.geometry().posture == tabletop && a.stagePane() != nil }
