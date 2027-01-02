// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"crychic/internal/backend"
	"crychic/internal/locales"
	"crychic/internal/matrix/mxerr"
	"crychic/internal/mxhtml"
	"crychic/internal/state"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/theme"
	"crychic/internal/ui/format"
	"crychic/internal/ui/kit"
)

func (a *App) detailsBio(cx *core.Scope, bio func() mxmodel.UserBio) core.Node {
	return a.richTextView(cx, richTextViewOptions{
		DocumentFunc: func() textview.Document {
			b := bio()
			if strings.TrimSpace(b.HTML) != "" {
				p := a.roles()
				return readableDocumentColors(displayDocument(mxhtml.Parse(b.HTML)), p.View, p.Text)
			}
			return displayDocument(textview.ParseWith(b.PlainText, textview.Options{NoHTML: true}))
		},
		LinkContextMenu: true,
	})
}

// isSelfUser reports whether uid matches the currently signed-in account.
func (a *App) isSelfUser(uid id.UserID) bool {
	return uid != "" && uid == a.ownUserID()
}

// mentionUser inserts a Matrix user ID mention into the active composer.
func (a *App) mentionUser(uid id.UserID) {
	if uid == "" || !a.composer.claim() {
		return
	}
	cur := a.composer.markdown()
	if cur != "" && !strings.HasSuffix(cur, " ") && !strings.HasSuffix(cur, "\n") {
		cur += " "
	}
	a.composer.setText(cur + string(uid) + " ")
}

type directChatAction struct {
	existing id.RoomID
	// lookUp finds existing first, for a caller that does not know it.
	lookUp   bool
	onStart  func()
	onFinish func(opened bool)
}

func (a *App) startDirectChat(uid id.UserID, action directChatAction) {
	if uid == "" || a.matrix == nil || a.isSelfUser(uid) {
		return
	}
	if action.lookUp {
		action.lookUp = false
		readThen(a, newScopedOp(a.chatRootScope()), func(ctx context.Context, svc backend.Service) id.RoomID {
			return svc.GetUserDetails(ctx, uid, "").ExistingDM
		}, func(existing id.RoomID) {
			action.existing = existing
			a.startDirectChat(uid, action)
		})
		return
	}
	if action.existing != "" {
		if action.onFinish != nil {
			action.onFinish(true)
		}
		a.openRoom(action.existing)
		return
	}
	cx := a.chatRootScope()
	started := runMatrixOpResult(a, cx, matrixOpResult[id.RoomID]{
		Work: func(ctx context.Context, svc backend.Service) (id.RoomID, error) {
			return svc.OpenOrCreateDM(ctx, uid)
		},
		OnDone: func(rid id.RoomID, err error) {
			if action.onFinish != nil {
				action.onFinish(err == nil && rid != "")
			}
			if err != nil {
				msg := format.MatrixError(locales.For(cx), err)
				if action.onStart != nil {
					msg = locales.DetailsStartDMFailed(cx, msg)
				}
				a.showErrorToast(err, msg)
			} else if rid != "" {
				a.navigateRoom(rid)
			}
		},
	})
	if started && action.onStart != nil {
		action.onStart()
	}
}

func (a *App) openUserDetails(cx *core.Scope, userID id.UserID, roomID id.RoomID) {
	if userID == "" || a.userDetailsID == nil {
		return
	}
	if a.rightPopup != nil && a.rightPopup.GetUntracked() != "" {
		a.closeMobilePopupInstant(func() { a.rightPopup.Set("") })
	}
	a.userDetailsRead.Cancel()
	show := func(d *mxmodel.UserDetails) {
		a.userDetailsID.Set(userID)
		a.userDetailsData.Set(d)
	}
	if a.matrix == nil {
		show(nil)
		return
	}
	a.readUserDetails(userID, roomID, show)
}

func (a *App) readUserDetails(uid id.UserID, rid id.RoomID, then func(*mxmodel.UserDetails)) {
	readThen(a, a.rootRead(&a.userDetailsRead), func(ctx context.Context, svc backend.Service) *mxmodel.UserDetails {
		return svc.GetUserDetails(ctx, uid, rid)
	}, then)
}

func (a *App) refreshUserDetails(uid id.UserID, rid id.RoomID) {
	if a.matrix == nil || a.userDetailsID == nil || a.userDetailsID.GetUntracked() != uid || a.userDetailsData == nil {
		return
	}
	if d := a.userDetailsData.GetUntracked(); d != nil && d.UserID == uid && d.RoomID == rid {
		a.readUserDetails(uid, rid, func(d *mxmodel.UserDetails) {
			if a.userDetailsID.GetUntracked() == uid {
				a.userDetailsData.Set(d)
			}
		})
	}
}

type userDetailsSecurity struct {
	info      *core.Signal[*mxmodel.UserEncryptionInfo]
	checking  func() bool
	verifying func() bool
	verify    func(id.UserID)
}

func (s userDetailsSecurity) current() mxmodel.UserEncryptionInfo {
	if info := s.info.Get(); info != nil {
		return *info
	}
	return mxmodel.UserEncryptionInfo{}
}

// Initial loads and verification refreshes share one request so a late device
// list cannot overwrite a newer trust decision.
func (a *App) watchUserEncryption(cx *core.Scope, animateCardUpdate func(id.UserID)) userDetailsSecurity {
	info := core.NewSignal[*mxmodel.UserEncryptionInfo](cx, nil)
	loading := core.NewSignal(cx, false)
	op := newScopedOp(cx)
	reload := func(uid id.UserID) {
		if uid == "" || a.userDetailsID.GetUntracked() != uid {
			return
		}
		svc, fetch := a.matrix, a.getUserEncryptionInfoFn
		if fetch == nil && svc != nil {
			fetch = svc.GetUserEncryptionInfo
		}
		if fetch == nil {
			return
		}
		loading.Set(info.GetUntracked() == nil)
		startScopedOp(op, 0, func(ctx context.Context) (*mxmodel.UserEncryptionInfo, error) {
			return fetch(ctx, uid)
		}, func(next *mxmodel.UserEncryptionInfo, err error) {
			if a.userDetailsID.GetUntracked() != uid {
				return
			}
			if a.matrix == svc && err == nil && next != nil {
				if loading.GetUntracked() {
					animateCardUpdate(uid)
				}
				info.Set(next)
			}
			loading.Set(false)
		})
	}
	core.Watch(cx, a.userDetailsID.Get, func(uid id.UserID) {
		op.Cancel()
		if uid != "" {
			info.Set(nil)
			loading.Set(false)
			reload(uid)
		}
	})
	verification := a.verificationMemo(cx)
	cx.Effect(func() {
		v := verification.Get()
		if v.Phase != state.VerificationVerified {
			return
		}
		reload(v.UserID)
	})
	cx.Effect(func() {
		if a.userEncRefresh == nil || a.userEncRefresh.Get() == 0 {
			return
		}
		reload(a.userDetailsID.GetUntracked())
	})
	verifyingUser := core.NewSignal(cx, false)
	verifyUser := func(uid id.UserID) {
		a.runMatrixOp(cx, matrixOp{
			Busy: verifyingUser,
			Work: func(ctx context.Context, svc backend.Service) error {
				return svc.VerifyUser(ctx, uid)
			},
			ErrToast: locales.DeviceVerifyFailed,
		})
	}
	return userDetailsSecurity{
		info:      info,
		checking:  kit.DelayedIndicator(cx, loading.Get),
		verifying: verifyingUser.Get,
		verify:    verifyUser,
	}
}

type userProfileSnapshot struct {
	mxmodel.UserProfile
	userID      id.UserID
	unavailable bool
}

func (a *App) detailsUserIsSelf(uid id.UserID) bool {
	if d := a.userDetailsData.GetUntracked(); d != nil && d.UserID == uid {
		return d.IsSelf
	}
	return a.isSelfUser(uid)
}

func (a *App) watchUserProfile(cx *core.Scope, animateCardUpdate func(id.UserID)) *core.Signal[userProfileSnapshot] {
	profile := core.NewSignal(cx, userProfileSnapshot{})
	mergeRemoteIdentity := func(uid id.UserID, displayName string, avatarMXC id.ContentURIString) {
		d := a.userDetailsData.GetUntracked()
		if d == nil || d.UserID != uid {
			return
		}
		next := *d
		changed := false
		if displayName != "" && (next.DisplayName == "" || next.DisplayName == string(uid)) && next.DisplayName != displayName {
			next.DisplayName = displayName
			next.Abbr = state.AbbrFor(displayName)
			changed = true
		}
		if avatarMXC != "" && next.AvatarMXC == "" {
			next.AvatarMXC = avatarMXC
			changed = true
		}
		if changed {
			a.userDetailsData.Set(&next)
		}
	}

	type target struct {
		userID id.UserID
		roomID id.RoomID
	}
	op := newScopedOp(cx)
	core.Watch(cx, func() target {
		uid := a.userDetailsID.Get()
		if d := a.userDetailsData.Get(); d != nil && d.UserID == uid {
			return target{userID: uid, roomID: d.RoomID}
		}
		return target{}
	}, func(t target) {
		op.Cancel()
		uid := t.userID
		if uid == "" {
			return
		}
		svc := a.matrix
		var cached mxmodel.UserProfile
		var fresh bool
		if svc != nil {
			cached, fresh = svc.CachedUserProfile(uid, t.roomID)
		}
		if _, ok := mxmodel.ParseTimeZone(cached.TimeZone); !ok {
			cached.TimeZone = ""
			if d := a.userDetailsData.GetUntracked(); d != nil && d.UserID == uid {
				if _, ok := mxmodel.ParseTimeZone(d.TimeZone); ok {
					cached.TimeZone = d.TimeZone
				}
			}
		}
		if a.detailsUserIsSelf(uid) {
			withAccountStore(a, func(st *state.Store) {
				if cached.BannerMXC == "" {
					cached.BannerMXC = st.Account.BannerMXC
				}
				if strings.TrimSpace(cached.Bio.HTML) == "" && strings.TrimSpace(cached.Bio.PlainText) == "" {
					cached.Bio = mxmodel.UserBio{HTML: st.Account.BioHTML, PlainText: st.Account.Bio, EditSource: st.Account.Bio}
				}
				if cached.Pronouns == "" {
					cached.Pronouns = st.Account.Pronouns
				}
			})
		}
		profile.Set(userProfileSnapshot{UserProfile: cached, userID: uid})
		mergeRemoteIdentity(uid, cached.DisplayName, cached.AvatarMXC)

		fetch := a.getUserProfileFn
		if fetch == nil && svc != nil {
			fetch = svc.GetUserProfile
		}
		if fresh || fetch == nil {
			return
		}
		startScopedOp(op, 3*time.Second, func(ctx context.Context) (mxmodel.UserProfile, error) {
			return fetch(ctx, uid, t.roomID)
		}, func(next mxmodel.UserProfile, err error) {
			if a.matrix != svc || a.userDetailsID.GetUntracked() != uid {
				return
			}
			prev := profile.GetUntracked()
			if err != nil {
				if !errors.Is(err, mxerr.ErrClientUnavailable) {
					animateCardUpdate(uid)
					prev.unavailable = true
					profile.Set(prev)
				}
				return
			}
			if _, ok := mxmodel.ParseTimeZone(next.TimeZone); !ok {
				next.TimeZone = ""
			}
			if prev.Bio.HTML != next.Bio.HTML || prev.Bio.PlainText != next.Bio.PlainText ||
				(prev.TimeZone == "") != (next.TimeZone == "") {
				animateCardUpdate(uid)
			}
			profile.Set(userProfileSnapshot{UserProfile: next, userID: uid})
			mergeRemoteIdentity(uid, next.DisplayName, next.AvatarMXC)
		})
	})
	return profile
}

func (a *App) userDetailsButtons(user func() mxmodel.UserDetails, actions userActions, startingDM *core.Signal[bool], closePopup func()) []core.Node {
	return []core.Node{
		core.Show{
			When: actions.mention.When,
			Then: func(cx *core.Scope) core.Node {
				return a.adwCompactButton(cx, func() string { return actions.mention.Label(cx) }, adwButtonRegular, func() {
					actions.mention.OnSelect(cx)
				})
			},
		},
		core.Show{
			When: actions.directChat.When,
			Then: func(cx *core.Scope) core.Node {
				return a.adwCompactButtonBusy(cx, func() string {
					if user().ExistingDM != "" {
						return locales.DetailsDirectMessage(cx)
					}
					return locales.DetailsStartDirectChat(cx)
				}, adwButtonSuggested, nil, startingDM.Get, func() {
					if !startingDM.Get() {
						actions.directChat.OnSelect(cx)
					}
				})
			},
		},
		core.Show{
			When: func() bool { return user().IsSelf },
			Then: func(cx *core.Scope) core.Node {
				return a.profileEditButton(cx, func() string { return locales.SidebarEditProfile(cx) }, func() {
					closePopup()
					a.openSettingsTab("profile")
				})
			},
		},
	}
}

type userDetailsRow struct {
	visible func() bool
	build   func(*core.Scope) core.Node
}

// FormSection divides its fixed slots. Keep changing rows in one slot so
// hiding a row also removes its divider without rebuilding its neighbours.
func (a *App) userDetailsListRow(index func() int, row core.Node) core.Node {
	return core.Group{
		core.Show{
			When: func() bool { return index() > 0 },
			Then: func(*core.Scope) core.Node { return kit.Hairline() },
		},
		row,
	}
}

func (a *App) userDetailsGroup(title func(*core.Scope) string, rows ...userDetailsRow) core.Node {
	visible := func() []int {
		indices := make([]int, 0, len(rows))
		for i, row := range rows {
			if row.visible() {
				indices = append(indices, i)
			}
		}
		return indices
	}
	return core.Show{
		When: func() bool {
			for _, row := range rows {
				if row.visible() {
					return true
				}
			}
			return false
		},
		Then: func(cx *core.Scope) core.Node {
			list := core.Each(visible, func(i int) int { return i }, func(cx *core.Scope, key, index func() int) core.Node {
				return a.userDetailsListRow(index, rows[key()].build(cx))
			})
			return kit.PreferencesGroup(cx, func() string { return title(cx) }, nil, core.View{Children: []core.Node{list}})
		},
	}
}

func (a *App) userRoleRow(cx *core.Scope, user func() mxmodel.UserDetails, permissions func() userModeration) core.Node {
	roleBusy := core.NewSignal(cx, false)
	applyLevel := func(newLevel int, roleLabel string) {
		d, mod := user(), permissions()
		caps := mod.caps
		if roleBusy.GetUntracked() || a.matrix == nil || !mod.canEditPL || newLevel == mod.level {
			return
		}
		if !caps.OwnIsCreator && newLevel == caps.OwnPowerLevel {
			a.openPowerLevelDialog(d.RoomID, d.UserID, d.DisplayName, mod.level, newLevel, false)
			return
		}
		rid, uid, name := d.RoomID, d.UserID, d.DisplayName
		a.runMatrixOp(cx, matrixOp{
			Busy: roleBusy,
			Work: func(ctx context.Context, svc backend.Service) error {
				return svc.SetMemberPowerLevel(ctx, rid, uid, newLevel)
			},
			ErrToast: locales.DetailsRoleUpdateFailed,
			OnOK: func() {
				if roleLabel != "" {
					a.showToast(locales.DetailsRoleUpdated(cx, name, roleLabel))
				} else {
					a.showToast(locales.DetailsPowerLevelUpdated(cx, name, strconv.Itoa(newLevel)))
				}
				a.refreshUserDetails(uid, rid)
			},
		})
	}

	type roleChoice struct {
		label func(*core.Scope) string
		level int
	}
	choices := []roleChoice{
		{label: locales.DetailsRoleMember, level: 0},
		{label: locales.DetailsRoleModerator, level: 50},
		{label: locales.DetailsRoleAdmin, level: 100},
	}
	available := core.NewMemo(cx, func() int {
		caps := permissions().caps
		for i, choice := range choices {
			if !caps.OwnIsCreator && choice.level > caps.OwnPowerLevel {
				return i
			}
		}
		return len(choices)
	})
	label := func() string { return locales.DetailsRoleLabel(cx) }
	// Only a change to the set of allowed levels replaces the toggle group.
	toggles := core.Dynamic(func(cx *core.Scope) core.Node {
		count := available.Get()
		opts := make([]adwToggleOption, 0, count)
		for _, choice := range choices[:count] {
			opts = append(opts, adwToggleOption{
				LabelFunc: func() string { return choice.label(cx) },
				Active:    func() bool { return permissions().level == choice.level },
				OnPress:   func() { applyLevel(choice.level, choice.label(cx)) },
			})
		}
		return a.adwInlineToggleGroup(cx, label, opts...)
	})
	return kit.ActionRow(cx, label, nil, toggles, nil)
}

func (a *App) userModerationGroup(cx *core.Scope, user func() mxmodel.UserDetails) core.Node {
	d := core.Untracked(cx, user)
	permissions := core.NewMemo(cx, func() userModeration {
		return a.userModeration(d.RoomID, d.UserID, d.IsSelf)
	})
	muteBusy := core.NewSignal(cx, false)
	actions := core.NewMemo(cx, func() *moderationActions {
		items := a.moderationActions(d.RoomID, d.UserID, permissions.Get(), func() string { return user().DisplayName }, func() { muteBusy.Set(false) })
		return &items
	}).Get
	// The operation and busy signal must outlive a temporarily hidden mute row.
	toggleMute := func() {
		action := actions().mute
		if muteBusy.GetUntracked() || !actionVisible(action) {
			return
		}
		muteBusy.Set(true)
		action.OnSelect(cx)
	}
	canEdit := func() bool { return actionVisible(actions().permissions) }
	removalRow := func(action func() menuAction, description func(*core.Scope) string) userDetailsRow {
		return userDetailsRow{
			visible: func() bool { return actionVisible(action()) },
			build: func(cx *core.Scope) core.Node {
				item := action()
				return kit.ActionRow(cx,
					func() string { return item.Label(cx) },
					func() string { return description(cx) },
					kit.RowTrailingIcon(cx, core.Icon{SVG: item.Icon(), Style: core.Style{FontSize: kit.Pt(cx, 16), Color: theme.ColorDanger}}),
					func() { item.OnSelect(cx) },
				)
			},
		}
	}
	return a.userDetailsGroup(locales.DetailsModeration,
		userDetailsRow{visible: canEdit, build: func(cx *core.Scope) core.Node {
			return a.userRoleRow(cx, user, permissions.Get)
		}},
		userDetailsRow{visible: canEdit, build: func(cx *core.Scope) core.Node {
			return kit.ActionRow(cx,
				func() string { return locales.DetailsPowerLevelLabel(cx) },
				func() string { return strconv.Itoa(permissions.Get().level) },
				kit.ChevronIcon(cx),
				func() { actions().permissions.OnSelect(cx) },
			)
		}},
		userDetailsRow{visible: func() bool { return actionVisible(actions().mute) }, build: func(cx *core.Scope) core.Node {
			return kit.ActionRow(cx,
				func() string { return actions().mute.Label(cx) },
				func() string {
					if permissions.Get().muted {
						return locales.DetailsUnmuteDesc(cx)
					}
					return locales.DetailsMuteDesc(cx)
				},
				core.View{
					Style: core.Style{Width: core.Pt(kit.Pt(cx, 24)), Height: core.Pt(kit.Pt(cx, 24)), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
					Children: []core.Node{core.Show{
						When: muteBusy.Get,
						Then: func(cx *core.Scope) core.Node {
							return nsui.Spinner{Size: kit.Pt(cx, 15), LineWidth: kit.Pt(cx, 2), Tint: func() core.Color { return a.roles().Accent }}
						},
						Else: func(cx *core.Scope) core.Node {
							return core.Icon{SVGFunc: func() *core.SVG { return actions().mute.Icon() }, Style: core.Style{FontSize: kit.Pt(cx, 16), Color: theme.ColorTextMuted}}
						},
					}},
				},
				toggleMute,
			)
		}},
		removalRow(func() menuAction { return actions().kick }, locales.DetailsKickDesc),
		removalRow(func() menuAction { return actions().ban }, locales.DetailsBanDesc),
	)
}

func (a *App) userDetailsCard(cx *core.Scope, ps profileScroll, user func() mxmodel.UserDetails, profile *core.Signal[userProfileSnapshot], actions userActions, trailing []core.Node) core.Node {
	uid := core.Untracked(cx, user).UserID
	name := core.NewMemo(cx, func() string { return state.NameBesideUserID(user().DisplayName, uid) })
	nameShown := func() bool { return name.Get() != "" && name.Get() != string(uid) }
	bio := core.NewMemo(cx, func() mxmodel.UserBio { return profile.Get().Bio })
	pronouns := core.NewMemo(cx, func() string {
		snapshot := profile.Get()
		if snapshot.userID != uid {
			return ""
		}
		return mxmodel.CleanPronounsSummary(snapshot.Pronouns)
	})
	heroMeta := []core.Node{
		core.Show{
			When: nameShown,
			Then: func(cx *core.Scope) core.Node {
				return core.View{
					Style: core.Style{
						Direction:  core.Row,
						Wrap:       core.Wrap,
						AlignItems: core.AlignCenter,
						ColumnGap:  kit.Pt(cx, 6),
						RowGap:     kit.Pt(cx, 2),
						MinWidth:   core.Pt(0),
					},
					Children: []core.Node{
						core.View{
							TestID:   "profile-name",
							Style:    core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
							Children: []core.Node{a.adwProfileName(name.Get)},
						},
						a.adwProfilePronouns(pronouns.Get),
					},
				}
			},
		},
		core.Show{
			When: func() bool { return !nameShown() && pronouns.Get() != "" },
			Then: func(cx *core.Scope) core.Node {
				return core.View{
					Style:    core.Style{MinWidth: core.Pt(0)},
					Children: []core.Node{a.adwProfilePronouns(pronouns.Get)},
				}
			},
		},
		a.adwProfileAddressLine(
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 2), MinWidth: core.Pt(0)},
				Children: []core.Node{
					a.adwMatrixIDHandle(string(uid)),
					a.shareQRButton(cx, func() *shareQR {
						d := user()
						return userShareQR(uid, name.Get(), shareQRAvatar{MXC: d.AvatarMXC, Abbr: d.Abbr, ColorIndex: d.ColorIndex})
					}),
					kit.IconButton(cx, actions.copyID.Icon, func() string { return locales.DetailsCopyUserID(cx) }, nil, func() {
						actions.copyID.OnSelect(cx)
					}),
				},
			},
			a.adwProfilePresence(a.userPresenceLabel(cx, uid), a.userPresenceDot(uid)),
		),
		core.Show{
			When: func() bool {
				d := user()
				return profile.Get().unavailable && !d.InRoom && d.DisplayName == string(d.UserID) && d.AvatarMXC == ""
			},
			Then: func(cx *core.Scope) core.Node {
				return core.Text{
					TestID:      "user-details-profile-unavailable",
					ContentFunc: func() string { return locales.DetailsProfileUnavailable(cx) },
					Style:       core.Style{FontSize: kit.Pt(cx, 12.5), Color: theme.ColorTextMuted},
				}
			},
		},
		core.Show{
			When: func() bool {
				b := bio.Get()
				return strings.TrimSpace(b.HTML) != "" || strings.TrimSpace(b.PlainText) != ""
			},
			Then: func(cx *core.Scope) core.Node {
				return a.profileAbout(cx, "user-details-bio", a.detailsBio(cx, bio.Get))
			},
		},
		a.adwProfileStatusLine(
			func() string { return a.userStatusMessage(uid) },
		),
	}
	cardSpec := profileCard{
		Banner: func() id.ContentURIString { return profile.Get().BannerMXC },
		Seed:   string(uid),
		Avatar: a.adwAvatar(
			cx,
			func() id.ContentURIString { return user().AvatarMXC },
			func() string { return user().Abbr },
			func() int { return user().ColorIndex },
			kit.Pt(cx, profileAvatarSize), kit.Pt(cx, 999), kit.Pt(cx, 28),
		),
		AvatarRadius: kit.Pt(cx, profileAvatarSize/2),
		Meta:         heroMeta,
		Inset:        kit.Pt(cx, 16),
		Trailing:     trailing,
		OnBanner: func(has bool) {
			if has {
				a.openBannerViewer(cx, profile.GetUntracked().BannerMXC, user().DisplayName)
			}
		},
	}
	cardSpec.AvatarEnabled = func() bool { return user().AvatarMXC != "" }
	cardSpec.OnAvatar = func(ref *core.Ref, inset, radius core.Points) {
		d := user()
		a.openAvatarViewer(cx, d.AvatarMXC, d.DisplayName, ref, inset, radius)
	}
	cardSpec.AvatarTooltip = func() string { return locales.DetailsViewAvatar(cx) }
	return a.adwProfileCard(cx, ps.card(cardSpec))
}

func (a *App) userProfileGroup(cx *core.Scope, user func() mxmodel.UserDetails, zone func() string, now func() time.Time, properties menuAction, closePopup func()) core.Node {
	hasZone := core.NewMemo(cx, func() bool {
		_, ok := mxmodel.ParseTimeZone(zone())
		return ok
	})
	return a.userDetailsGroup(locales.SettingsTabProfile,
		userDetailsRow{
			visible: func() bool { return user().HasRoomRole },
			build: func(cx *core.Scope) core.Node {
				return kit.ActionRow(cx, func() string { return locales.DetailsRoleInRoom(cx) }, func() string {
					d := user()
					return format.UserRoomRole(locales.For(cx), d.PowerLevel, d.IsCreator, d.IsMuted)
				}, nil, nil)
			},
		},
		userDetailsRow{
			visible: hasZone.Get,
			build: func(cx *core.Scope) core.Node {
				return kit.ActionRow(
					cx,
					func() string { return locales.DetailsLocalTime(cx) },
					func() string {
						_, zoneText, ok := format.UserLocalTime(locales.For(cx), zone(), now())
						if !ok {
							return ""
						}
						return zoneText
					},
					core.Text{
						TestID: "user-details-local-time",
						ContentFunc: func() string {
							clockText, _, ok := format.UserLocalTime(locales.For(cx), zone(), now())
							if !ok {
								return ""
							}
							return clockText
						},
						MaxLines: 1,
						Style: core.Style{
							FontSize:   kit.Pt(cx, 14),
							FontWeight: core.FontWeightSemibold,
							Color:      theme.ColorText,
							FlexShrink: core.NoShrink,
						},
					},
					nil,
				)
			},
		},
		userDetailsRow{
			visible: func() bool { return actionVisible(properties) },
			build: func(cx *core.Scope) core.Node {
				return kit.ActionRow(
					cx,
					func() string { return properties.Label(cx) },
					nil,
					kit.ChevronIcon(cx),
					func() {
						closePopup()
						properties.OnSelect(cx)
					},
				)
			},
		},
	)
}

const maxVisibleMutualRooms = 5

func (a *App) userMutualRoomsGroup(cx *core.Scope, result func() *mxmodel.MutualRoomsResult, failed, spinner func() bool, expanded *core.Signal[bool], closePopup func()) core.Node {
	rooms := func() []mxmodel.MutualRoom {
		if res := result(); res != nil {
			return res.Rooms
		}
		return nil
	}
	total := core.NewMemo(cx, func() int {
		if res := result(); res != nil && len(res.Rooms) > 0 {
			return max(res.TotalCount, len(res.Rooms))
		}
		return 0
	})
	title := func() string {
		if total.Get() > 0 {
			return locales.DetailsMutualRoomsCount(cx, strconv.Itoa(total.Get()))
		}
		return locales.DetailsMutualRooms(cx)
	}
	visible := func() []mxmodel.MutualRoom {
		items := rooms()
		if !expanded.Get() && len(items) > maxVisibleMutualRooms {
			return items[:maxVisibleMutualRooms]
		}
		return items
	}
	return kit.PreferencesGroup(cx, title, nil, core.View{Children: []core.Node{
		core.Show{
			When: func() bool { return len(rooms()) == 0 },
			Then: func(cx *core.Scope) core.Node {
				label := func() string {
					switch {
					case failed():
						return locales.DetailsMutualRoomsLoadFailed(cx)
					case result() == nil:
						return locales.DetailsMutualRoomsLoading(cx)
					default:
						return locales.DetailsMutualRoomsEmpty(cx)
					}
				}
				// Reserve one row throughout loading, empty and error states.
				return core.View{
					Style: core.Style{
						Direction:      core.Row,
						AlignItems:     core.AlignCenter,
						JustifyContent: core.JustifySpaceBetween,
						MinHeight:      core.Pt(kit.Pt(cx, 52)),
						Padding:        kit.EdgesXY(kit.Pt(cx, 14), kit.Pt(cx, 10)),
						Gap:            kit.Pt(cx, 12),
					},
					Children: []core.Node{
						core.Text{
							ContentFunc: label,
							MaxLines:    1,
							Style: core.Style{
								FlexGrow:   1,
								FlexShrink: core.Shrink(1),
								FlexBasis:  core.Pt(0),
								MinWidth:   core.Pt(0),
								FontSize:   kit.Pt(cx, 13),
								Color:      theme.ColorTextMuted,
							},
						},
						core.Show{
							When: spinner,
							Then: func(cx *core.Scope) core.Node {
								return kit.RowTrailingIcon(cx, nsui.Spinner{
									Size:      kit.Pt(cx, 15),
									LineWidth: kit.Pt(cx, 2),
									Tint:      func() core.Color { return a.roles().Accent },
								})
							},
						},
					},
				}
			},
		},
		core.Each(visible, func(room mxmodel.MutualRoom) id.RoomID { return room.RoomID }, func(cx *core.Scope, room func() mxmodel.MutualRoom, index func() int) core.Node {
			return a.userDetailsListRow(index, a.userMutualRoomRow(cx, room, closePopup))
		}),
		core.Show{
			When: func() bool { return len(rooms()) > maxVisibleMutualRooms },
			Then: func(cx *core.Scope) core.Node {
				toggleTitle := func() string {
					if expanded.Get() {
						return locales.DetailsMutualRoomsShowFewer(cx)
					}
					return locales.DetailsMutualRoomsShowAll(cx, strconv.Itoa(total.Get()-maxVisibleMutualRooms))
				}
				return core.Group{kit.Hairline(), core.View{
					TestID: "mutual-rooms-toggle",
					Role:   core.RoleButton,
					OnPress: func(core.PressEvent) {
						expanded.Set(!expanded.GetUntracked())
					},
					Style: core.Style{
						Direction:      core.Row,
						AlignItems:     core.AlignCenter,
						JustifyContent: core.JustifySpaceBetween,
						Height:         core.Pt(kit.Pt(cx, 40)),
						Padding:        kit.EdgesXY(kit.Pt(cx, 14), 0),
						Cursor:         core.CursorPointer,
						Hover:          &core.Style{Background: theme.ColorHover},
					},
					Children: []core.Node{
						core.Text{
							ContentFunc: toggleTitle,
							Style:       core.Style{FontSize: kit.Pt(cx, 12.5), FontWeight: core.FontWeightMedium, Color: theme.ColorTextMuted},
						},
						userDetailsChevron(cx, expanded.Get, kit.Pt(cx, 15)),
					},
				}}
			},
		},
	}})
}

func userDetailsChevron(cx *core.Scope, expanded func() bool, size core.Points) core.Node {
	return kit.RowTrailingIcon(cx, core.Icon{
		SVGFunc: func() *core.SVG {
			if expanded() {
				return lucide.ChevronUp()
			}
			return lucide.ChevronDown()
		},
		Style: core.Style{FontSize: size, Color: theme.ColorTextMuted},
	})
}

func (a *App) userMutualRoomRow(cx *core.Scope, room func() mxmodel.MutualRoom, closePopup func()) core.Node {
	rid := core.Untracked(cx, room).RoomID
	return core.View{
		TestID: "mutual-room-row-" + string(rid),
		Role:   core.RoleButton,
		OnPress: func(core.PressEvent) {
			closePopup()
			a.openRoom(rid)
		},
		Style: core.Style{
			Direction:      core.Row,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifySpaceBetween,
			MinHeight:      core.Pt(kit.Pt(cx, 52)),
			Padding:        kit.EdgesXY(kit.Pt(cx, 14), kit.Pt(cx, 10)),
			Gap:            kit.Pt(cx, 12),
			Cursor:         core.CursorPointer,
			Hover:          &core.Style{Background: theme.ColorHover},
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{FlexShrink: core.NoShrink},
				Children: []core.Node{
					a.adwAvatar(
						cx,
						func() id.ContentURIString { return room().AvatarMXC },
						func() string { return room().Abbr },
						func() int { return room().ColorIndex },
						kit.Pt(cx, 32), kit.Pt(cx, 999), kit.Pt(cx, 12),
					),
				},
			},
			core.Text{
				ContentFunc: func() string { return room().Name },
				MaxLines:    1,
				Style: core.Style{
					FlexGrow:   1,
					FlexShrink: core.Shrink(1),
					FlexBasis:  core.Pt(0),
					MinWidth:   core.Pt(0),
					FontSize:   kit.Pt(cx, 14),
					FontWeight: core.FontWeightMedium,
					Color:      theme.ColorText,
				},
			},
			kit.RowTrailingIcon(cx, core.Icon{
				SVG:   lucide.ChevronRight(),
				Style: core.Style{FontSize: kit.Pt(cx, 15), Color: theme.ColorTextMuted},
			}),
		},
	}
}

func (a *App) userKeyChangedBanner(uid id.UserID, name func() string, security userDetailsSecurity) core.Node {
	return core.Show{
		When: func() bool { return security.current().KeyChanged },
		Then: func(cx *core.Scope) core.Node {
			actions := make([]core.Node, 0, 2)
			if !a.isSelfUser(uid) && a.matrix != nil {
				actions = append(actions, a.adwCompactButtonBusy(cx, func() string { return locales.DetailsVerifyUser(cx) }, adwButtonRegular, nil, security.verifying, func() {
					security.verify(uid)
				}))
			}
			actions = append(actions, withTestID(
				a.adwCompactButton(cx, func() string { return locales.DetailsTrustNewKey(cx) }, adwButtonDestructive, func() {
					enc := security.info.GetUntracked()
					if enc == nil {
						return
					}
					a.openTrustNewKey(&trustNewKeyRequest{
						userID:      uid,
						displayName: name(),
						masterKey:   enc.MasterKey,
						onUpdated: func(updated *mxmodel.UserEncryptionInfo) {
							if a.userDetailsID.GetUntracked() == uid {
								security.info.Set(updated)
							}
						},
					})
				}),
				"user-details-trust-new-key",
			))
			return core.View{
				TestID: "user-details-key-changed-banner",
				Style: core.Style{
					Padding:      kit.EdgesXY(kit.Pt(cx, 12), kit.Pt(cx, 10)),
					CornerRadius: kit.Pt(cx, 10),
					Background:   theme.ColorCard,
					BorderWidth:  1,
					BorderColor:  theme.ColorDanger,
					Gap:          kit.Pt(cx, 8),
				},
				Children: []core.Node{
					core.View{
						Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 8)},
						Children: []core.Node{
							core.Icon{
								SVG:   lucide.ShieldAlert(),
								Style: core.Style{FontSize: kit.Pt(cx, 16), Color: theme.ColorDanger, FlexShrink: core.NoShrink},
							},
							core.Text{
								ContentFunc: func() string { return locales.DetailsIdentityKeyChangedTitle(cx) },
								Style:       core.Style{FontSize: kit.Pt(cx, 13.5), FontWeight: core.FontWeightSemibold, Color: theme.ColorText},
							},
						},
					},
					core.Text{
						ContentFunc: func() string { return locales.DetailsIdentityKeyChangedDesc(cx) },
						Style:       core.Style{FontSize: kit.Pt(cx, 12.5), LineHeight: kit.Pt(cx, 18), Color: theme.ColorTextSecondary},
					},
					core.View{
						Style:    core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 8)},
						Children: actions,
					},
				},
			}
		},
	}
}

func (a *App) userEncryptionGroup(cx *core.Scope, uid id.UserID, security userDetailsSecurity, masterKeyExpanded *core.Signal[bool], openDevices func()) core.Node {
	masterKey := core.NewMemo(cx, func() string { return security.current().MasterKey })
	return a.userDetailsGroup(locales.DetailsEncryptionSecurity,
		userDetailsRow{
			visible: func() bool { return security.info.Get() == nil && security.checking() },
			build: func(cx *core.Scope) core.Node {
				return kit.ActionRow(cx, func() string { return locales.DetailsVerificationStatus(cx) }, func() string { return locales.DetailsCheckingDevices(cx) },
					kit.RowTrailingIcon(cx, nsui.Spinner{Size: kit.Pt(cx, 15), LineWidth: kit.Pt(cx, 2), Tint: func() core.Color { return a.roles().Accent }}), nil)
			},
		},
		userDetailsRow{
			visible: func() bool { return security.info.Get() != nil },
			build:   func(cx *core.Scope) core.Node { return a.userIdentityRow(cx, security.current) },
		},
		userDetailsRow{
			visible: func() bool {
				info := security.info.Get()
				return info != nil && !info.UserTrusted && !a.isSelfUser(uid)
			},
			build: func(cx *core.Scope) core.Node {
				return kit.ActionRow(
					cx,
					func() string { return locales.DetailsVerifyUser(cx) },
					func() string { return locales.DetailsVerifyUserDesc(cx) },
					a.adwCompactButtonBusy(cx, func() string { return locales.VerifyAction(cx) }, adwButtonRegular, nil, security.verifying, func() { security.verify(uid) }),
					nil,
				)
			},
		},
		userDetailsRow{
			visible: func() bool { return masterKey.Get() != "" },
			build: func(cx *core.Scope) core.Node {
				return kit.ActionRow(cx, func() string { return locales.DetailsMasterKey(cx) }, nil,
					userDetailsChevron(cx, masterKeyExpanded.Get, kit.Pt(cx, 16)), func() { masterKeyExpanded.Set(!masterKeyExpanded.GetUntracked()) })
			},
		},
		userDetailsRow{
			visible: func() bool { return masterKeyExpanded.Get() && masterKey.Get() != "" },
			build:   func(cx *core.Scope) core.Node { return a.userMasterKeyRow(cx, masterKey.Get) },
		},
		userDetailsRow{
			visible: func() bool { return len(security.current().Devices) > 0 },
			build: func(cx *core.Scope) core.Node {
				return kit.ActionRow(cx, func() string { return locales.SettingsTabDevices(cx) }, func() string {
					devices := security.current().Devices
					verified := 0
					for _, dev := range devices {
						if dev.Verified {
							verified++
						}
					}
					return locales.DetailsDevicesVerifiedSummary(cx, len(devices), strconv.Itoa(verified))
				}, kit.ChevronIcon(cx), openDevices)
			},
		},
	)
}

func (a *App) userIdentityRow(cx *core.Scope, current func() mxmodel.UserEncryptionInfo) core.Node {
	type identityStatus struct {
		label string
		icon  *core.SVG
		color core.Color
	}
	status := core.NewMemo(cx, func() identityStatus {
		enc := current()
		switch {
		case enc.KeyChanged:
			return identityStatus{locales.DetailsIdentityKeyChanged(cx), lucide.ShieldAlert(), theme.ColorDanger}
		case enc.UserTrusted:
			return identityStatus{locales.TrustVerified(cx), lucide.ShieldCheck(), theme.ColorSuccess}
		case enc.MasterKey != "":
			return identityStatus{locales.TrustTOFU(cx), lucide.Shield(), theme.ColorTextSecondary}
		default:
			return identityStatus{locales.TrustUnverified(cx), lucide.Shield(), theme.ColorTextMuted}
		}
	})
	return kit.ActionRow(cx,
		func() string { return locales.DetailsIdentityStatus(cx) },
		func() string { return status.Get().label },
		kit.RowTrailingIcon(cx, core.Icon{
			TestID:    "user-details-identity-icon",
			SVGFunc:   func() *core.SVG { return status.Get().icon },
			Style:     core.Style{FontSize: kit.Pt(cx, 16)},
			StyleFunc: func() core.Style { return core.Style{Color: status.Get().color} },
		}), nil)
}

func (a *App) userMasterKeyRow(cx *core.Scope, key func() string) core.Node {
	return core.View{
		Style: core.Style{
			Direction:      core.Row,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifySpaceBetween,
			Padding:        kit.EdgesXY(kit.Pt(cx, 14), kit.Pt(cx, 10)),
			Gap:            kit.Pt(cx, 8),
		},
		Children: []core.Node{
			core.Text{
				ContentFunc: key,
				Selectable:  core.SelectableOn,
				Style: core.Style{
					FlexGrow:   1,
					FlexShrink: core.Shrink(1),
					FlexBasis:  core.Pt(0),
					MinWidth:   core.Pt(0),
					FontSize:   kit.Pt(cx, 12),
					Color:      theme.ColorTextMuted,
				},
				StyleFunc: func() core.Style { return core.Style{FontFamily: a.effectiveMonoFontFamily()} },
			},
			kit.CopyButton(cx, func() string { return locales.DetailsCopyMasterKey(cx) }, func() {
				cx.SetClipboard(key())
				a.showToast(locales.DetailsCopiedMasterKey(cx))
			}),
		},
	}
}

func (a *App) userDevicesPage(cx *core.Scope, security userDetailsSecurity, nav *dialogNav[userDetailsPage], nativeHeader bool, closePopup func()) base.NavPage {
	title := func() string { return locales.SettingsTabDevices(cx) }
	devices := func() []mxmodel.UserDeviceInfo { return security.current().Devices }
	rows := core.Each(devices, func(d mxmodel.UserDeviceInfo) id.DeviceID { return d.DeviceID }, func(cx *core.Scope, device func() mxmodel.UserDeviceInfo, index func() int) core.Node {
		row := kit.MonoActionRow(cx, func() string { return device().Name }, func() string {
			d := device()
			return locales.DetailsDeviceSub(cx, string(d.DeviceID), format.TrustStateLabel(locales.For(cx), d.TrustState))
		}, kit.RowTrailingIcon(cx, core.Show{
			When: func() bool { return device().Verified },
			Then: func(*core.Scope) core.Node {
				return core.Icon{SVG: lucide.ShieldCheck(), Style: core.Style{FontSize: kit.Pt(cx, 15), Color: theme.ColorSuccess}}
			},
			Else: func(*core.Scope) core.Node {
				return core.Icon{SVG: lucide.ShieldAlert(), Style: core.Style{FontSize: kit.Pt(cx, 15), Color: theme.ColorTextSubtle}}
			},
		}), nil)
		return a.userDetailsListRow(index, row)
	})
	sections := []core.Node{kit.BoxedList(cx, core.View{Children: []core.Node{rows}})}
	screen := base.NavPage{
		TestID:       "user-details-page-devices",
		TitleFunc:    title,
		HeaderHidden: true,
		StyleFunc: func() core.Style {
			if a.isMobileLayout() {
				return core.Style{Background: theme.ColorView}
			}
			return core.Style{Background: theme.ColorSidebar}
		},
	}
	if nativeHeader {
		a.useNativeDialogHeader(&screen, closePopup)
		screen.Children = []core.Node{detailsScroll(cx, sections)}
	} else {
		screen.Children = []core.Node{a.detailsList(cx, title, func() { nav.Pop() }, sections, nil)}
	}
	return screen
}

type userDetailsPage uint8

const (
	userDetailsProfile userDetailsPage = iota
	userDetailsDevices
)

func (a *App) userDetailsDialog(cx *core.Scope, onClosed func()) core.Node {
	nav := newDialogNav(cx, userDetailsProfile)
	nativeHeaders := a.nativeDialogHeaders(cx)
	startingDM := core.NewSignal(cx, false)
	mutualRooms := core.NewSignal[*mxmodel.MutualRoomsResult](cx, nil)
	mutualLoading := core.NewSignal(cx, false)
	mutualErr := core.NewSignal(cx, false)
	mutualExpanded := core.NewSignal(cx, false)
	masterKeyExpanded := core.NewSignal(cx, false)
	clockNow := core.NewSignal(cx, a.now())
	ps := newProfileScroll(cx)
	mutualSpinnerVisible := kit.DelayedIndicator(cx, mutualLoading.Get)
	var scrollRef core.Ref
	mutualFetch := newScopedOp(cx)
	presenceFetch := newScopedOp(cx)
	animateCardUpdate := func(uid id.UserID) {
		if a.userDetailsID.GetUntracked() != uid || ps.offset.GetUntracked() > 0 || cx.Env().ReduceMotion() {
			return
		}
		scrollRef.AnimateLayout(motionSurfaceLayoutAnim())
	}
	security := a.watchUserEncryption(cx, animateCardUpdate)
	core.Watch(cx, func() bool { return len(security.current().Devices) > 0 }, func(hasDevices bool) {
		if !hasDevices {
			nav.Reset(userDetailsProfile)
		}
	})
	profile := a.watchUserProfile(cx, animateCardUpdate)
	userBanner := func() id.ContentURIString { return profile.Get().BannerMXC }

	getUser := a.userDetailsData.Get
	manageDMRoom := core.NewMemo(cx, func() id.RoomID {
		d := getUser()
		if d == nil || d.RoomID == "" || d.IsSelf {
			return ""
		}
		return readTimelineRoom(a, d.RoomID, func(room *state.Room) id.RoomID {
			if room.IsDirect() && room.DMUserID == d.UserID {
				return room.ID
			}
			return ""
		})
	})

	hasMutualRoomsSource := func() bool {
		return a.mutualRoomsFn != nil || a.matrix != nil
	}

	mutualRowsShown := func(res *mxmodel.MutualRoomsResult) int {
		if res == nil {
			return 1
		}
		return min(max(len(res.Rooms), 1), maxVisibleMutualRooms)
	}

	effectiveUserTZ := core.NewMemo(cx, func() string {
		snapshot := profile.Get()
		if d := getUser(); d != nil && snapshot.userID != d.UserID {
			return d.TimeZone
		}
		return snapshot.TimeZone
	})

	core.Watch(cx, a.userDetailsID.Get, func(uid id.UserID) {
		mutualFetch.Cancel()
		presenceFetch.Cancel()
		if uid == "" {
			// Keep the scrolled card intact during the close transition.
			return
		}
		startingDM.Set(false)
		mutualExpanded.Set(false)
		masterKeyExpanded.Set(false)
		ps.reset()
		nav.Reset(userDetailsProfile)
		mutualErr.Set(false)

		svc := a.matrix
		if svc != nil {
			if presence := svc.Presence(); presence != nil {
				presenceFetch.Start(0, func(ctx context.Context) error {
					presence.FetchUser(ctx, uid)
					return nil
				}, nil)
			}
		}

		if !hasMutualRoomsSource() || a.detailsUserIsSelf(uid) {
			mutualRooms.Set(nil)
			mutualLoading.Set(false)
			return
		}
		fetch := a.mutualRoomsFn
		var cached *mxmodel.MutualRoomsResult
		var fresh bool
		if fetch == nil && svc != nil {
			cached, fresh = svc.CachedMutualRooms(uid)
			fetch = svc.GetMutualRooms
		}
		mutualRooms.Set(cached)
		if fresh || fetch == nil {
			mutualLoading.Set(false)
			return
		}
		mutualLoading.Set(cached == nil)
		startScopedOp(mutualFetch, 15*time.Second, func(ctx context.Context) (*mxmodel.MutualRoomsResult, error) {
			return fetch(ctx, uid)
		}, func(res *mxmodel.MutualRoomsResult, err error) {
			if a.userDetailsID.GetUntracked() != uid {
				return
			}
			mutualLoading.Set(false)
			if a.matrix != svc {
				return
			}
			if err != nil {
				mutualErr.Set(cached == nil)
				return
			}
			if res == nil {
				res = &mxmodel.MutualRoomsResult{}
			}
			if mutualRowsShown(cached) != mutualRowsShown(res) {
				animateCardUpdate(uid)
			}
			mutualRooms.Set(res)
		})
	})

	clockTimer := kit.NewScopeTimer(cx)
	cx.Effect(func() {
		clockTimer.Cancel()
		if a.userDetailsID.Get() == "" {
			return
		}
		if _, ok := mxmodel.ParseTimeZone(effectiveUserTZ.Get()); !ok {
			return
		}
		var tick func()
		tick = func() {
			now := a.now()
			clockNow.Set(now)
			rem := time.Minute - time.Duration(now.Second())*time.Second - time.Duration(now.Nanosecond())
			if rem < time.Second {
				rem = time.Minute
			}
			clockTimer.After(rem, tick)
		}
		tick()
	})

	closePopup := func() {
		mutualFetch.Cancel()
		a.userDetailsID.Set("")
	}

	// A refreshed snapshot updates the mounted item. Only switching targets
	// replaces user-scoped actions, moderation requests and the profile card.
	type userTarget struct {
		uid  id.UserID
		rid  id.RoomID
		self bool
	}
	users := func() []mxmodel.UserDetails {
		if d := getUser(); d != nil {
			return []mxmodel.UserDetails{*d}
		}
		return nil
	}
	key := func(d mxmodel.UserDetails) userTarget {
		return userTarget{uid: d.UserID, rid: d.RoomID, self: d.IsSelf}
	}
	content := func(cx *core.Scope, user func() mxmodel.UserDetails, _ func() int) core.Node {
		d := core.Untracked(cx, user)
		uid := d.UserID
		actions := a.userActions(uid, d.IsSelf, func() directChatAction {
			return directChatAction{
				existing: user().ExistingDM,
				onStart:  func() { startingDM.Set(true) },
				onFinish: func(opened bool) {
					startingDM.Set(false)
					if opened && a.userDetailsID.GetUntracked() == uid {
						closePopup()
					}
				},
			}
		}, closePopup)
		trailing := a.userDetailsButtons(user, actions, startingDM, closePopup)
		card := a.userDetailsCard(cx, ps, user, profile, actions, trailing)
		name := func() string { return user().DisplayName }
		groups := []core.Node{
			a.userKeyChangedBanner(uid, name, security),
			core.Show{
				When: func() bool { return manageDMRoom.Get() != "" },
				Then: func(cx *core.Scope) core.Node {
					manageRow := withTestID(
						kit.ActionRow(cx,
							func() string { return locales.DetailsManageRoomWith(cx, name()) },
							nil,
							kit.ChevronIcon(cx),
							func() {
								details := a.roomDetailsAction(manageDMRoom.Get(), false)
								closePopup()
								details.OnSelect(cx)
							},
						),
						"user-details-manage-dm-room",
					)
					return kit.PreferencesGroup(cx, nil, nil, manageRow)
				},
			},
			a.userProfileGroup(cx, user, effectiveUserTZ.Get, clockNow.Get, actions.properties, closePopup),
		}
		if !d.IsSelf && hasMutualRoomsSource() {
			groups = append(groups, a.userMutualRoomsGroup(cx, mutualRooms.Get, mutualErr.Get, mutualSpinnerVisible, mutualExpanded, closePopup))
		}
		groups = append(groups,
			a.userModerationGroup(cx, user),
			a.userEncryptionGroup(cx, uid, security, masterKeyExpanded, func() { nav.Push(userDetailsDevices) }),
		)
		if !d.IsSelf {
			if group := a.adminSessionsGroup(cx, d.UserID); group != nil {
				groups = append(groups, group)
			}
		}
		userServer := d.UserID.Homeserver()
		groups = append(groups, core.Show{
			When: a.developerMode.Get,
			Then: func(cx *core.Scope) core.Node {
				return kit.PreferencesGroup(cx, nil, nil, a.serverRow(cx, userServer))
			},
		})
		if actionVisible(actions.report) {
			groups = append(groups, kit.PreferencesGroup(cx, nil, nil,
				a.ignoreActionRow(cx, uid),
				kit.ActionRow(
					cx,
					func() string { return actions.report.Label(cx) },
					nil,
					kit.RowTrailingIcon(cx, core.Icon{
						SVG:   actions.report.Icon(),
						Style: core.Style{FontSize: kit.Pt(cx, 16), Color: theme.ColorTextMuted},
					}),
					func() { actions.report.OnSelect(cx) },
				),
			))
		}
		if !d.IsSelf {
			if group := a.accountModerationGroup(cx, d.UserID); group != nil {
				groups = append(groups, group)
			}
		}

		return core.View{
			Children: []core.Node{
				card,
				detailsPageContent(cx, groups, kit.Pt(cx, 16)),
			},
		}
	}

	return a.adwPopup(cx, adwPopupSpec{
		Open:             func() bool { return a.userDetailsID.Get() != "" },
		CanPop:           nav.CanPop,
		NativeHeader:     func() bool { return nativeHeaders && nav.Current() == userDetailsDevices },
		OnOpenChange:     nav.OnOpenChange(closePopup),
		OnClosed:         onClosed,
		LabelFunc:        func() string { return locales.UserDetails(cx) },
		Width:            kit.Pt(cx, 420),
		Height:           kit.Pt(cx, 520),
		Immersive:        true,
		MobileFullScreen: true,
		Body: []core.Node{nav.viewWithHeaders(func(cx *core.Scope, page userDetailsPage) base.NavPage {
			if page == userDetailsDevices {
				return a.userDevicesPage(cx, security, nav, nativeHeaders, closePopup)
			}
			return base.NavPage{
				TestID:       "user-details-page-profile",
				HeaderHidden: true,
				TitleFunc:    func() string { return locales.UserDetails(cx) },
				Children: []core.Node{
					core.Scroll{
						TestID:   "user-details-scroll",
						Ref:      &scrollRef,
						Style:    core.Style{FlexGrow: 1, MinHeight: core.Pt(0)},
						OnScroll: ps.onScroll,
						Bar:      appScrollbarMaker(cx, kit.Pt(cx, profileBarHeight)),
						Children: []core.Node{
							core.Show{
								When: func() bool { return getUser() == nil },
								Then: func(cx *core.Scope) core.Node {
									return core.View{
										Style: core.Style{Padding: core.All(kit.Pt(cx, 24)), AlignItems: core.AlignCenter},
										Children: []core.Node{
											core.Text{
												ContentFunc: func() string { return locales.DetailsUserUnavailable(cx) },
												Style:       core.Style{FontSize: kit.Pt(cx, 13.5), Color: theme.ColorTextMuted},
											},
										},
									}
								},
							},
							core.Each(users, key, content),
						},
					},
					core.Each(users, func(d mxmodel.UserDetails) id.UserID { return d.UserID }, func(cx *core.Scope, user func() mxmodel.UserDetails, _ func() int) core.Node {
						uid := core.Untracked(cx, user).UserID
						return a.adwProfileBar(cx, ps.card(profileCard{Banner: userBanner, Seed: string(uid)}),
							a.adwAvatar(cx, func() id.ContentURIString { return user().AvatarMXC }, func() string { return user().Abbr }, func() int { return user().ColorIndex }, kit.Pt(cx, 28), kit.Pt(cx, 999), kit.Pt(cx, 11)),
							func() string { return user().DisplayName },
							func() { scrollRef.ScrollTo(core.Point{Y: 0}, true) })
					}),
				},
			}
		})},
	})
}

type trustNewKeyRequest struct {
	userID      id.UserID
	displayName string
	masterKey   string
	onUpdated   func(*mxmodel.UserEncryptionInfo)
}

// openTrustNewKey confirms accepting a user's changed identity key (TOFU reset).
func (a *App) openTrustNewKey(initial *trustNewKeyRequest) {
	if initial == nil || initial.userID == "" {
		return
	}
	presentActionPopup(a, "trust-new-key", initial, func(ctl *actionPopupCtl[*trustNewKeyRequest]) actionPopupSpec {
		cx := ctl.Cx
		return actionPopupSpec{
			Title: func() string { return locales.DetailsTrustNewKeyTitle(cx) },
			Width: kit.Pt(cx, 420),
			Body: []core.Node{
				a.adwDialogNotice(
					"trust-new-key-warning",
					lucide.ShieldAlert,
					func() bool { return true },
					func() string {
						req := ctl.Target()
						name := req.displayName
						if name == "" {
							name = string(req.userID)
						}
						return locales.DetailsTrustNewKeyConfirm(cx, name)
					},
				),
				core.Show{
					When: func() bool { return ctl.Target().masterKey != "" },
					Then: func(cx *core.Scope) core.Node {
						return core.View{
							Style: core.Style{
								Padding:      kit.EdgesXY(kit.Pt(cx, 12), kit.Pt(cx, 8)),
								CornerRadius: kit.Pt(cx, 8),
								Background:   theme.ColorFill,
								Gap:          kit.Pt(cx, 2),
							},
							Children: []core.Node{
								core.Text{
									ContentFunc: func() string { return locales.DetailsMasterKey(cx) },
									Style:       core.Style{FontSize: kit.Pt(cx, 11.5), FontWeight: core.FontWeightMedium, Color: theme.ColorTextMuted},
								},
								core.Text{
									ContentFunc: func() string { return ctl.Target().masterKey },
									Selectable:  core.SelectableOn,
									StyleFunc: func() core.Style {
										return core.Style{
											FontFamily: a.effectiveMonoFontFamily(),
											FontSize:   kit.Pt(cx, 12),
											Color:      theme.ColorText,
										}
									},
								},
							},
						}
					},
				},
			},
			CancelTestID:  "trust-new-key-cancel",
			ConfirmLabel:  func() string { return locales.DetailsTrustNewKey(cx) },
			ConfirmStyle:  adwButtonDestructive,
			ConfirmTestID: "trust-new-key-confirm",
			Prepare: func() (func(context.Context) error, func()) {
				req := ctl.Target()
				var run func(context.Context, id.UserID, string) (*mxmodel.UserEncryptionInfo, error)
				switch {
				case a.resetUserMasterKeyTOFUFn != nil:
					run = a.resetUserMasterKeyTOFUFn
				case a.matrix != nil:
					run = a.matrix.ResetUserMasterKeyTOFU
				default:
					ctl.Dismiss()
					return nil, nil
				}
				var updated *mxmodel.UserEncryptionInfo
				return func(ctx context.Context) error {
						var err error
						updated, err = run(ctx, req.userID, req.masterKey)
						return err
					}, func() {
						if req.onUpdated != nil {
							req.onUpdated(updated)
						}
						a.showToast(locales.DetailsTrustedUpdatedKey(cx))
					}
			},
		}
	})
}
