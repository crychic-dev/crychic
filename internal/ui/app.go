// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"crychic/internal/backend"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/rs/zerolog"
	"maunium.net/go/mautrix/id"

	"crychic/assets"
	"crychic/internal/config"
	"crychic/internal/localsecurity"
	"crychic/internal/matrix/mxerr"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/netfault"
	"crychic/internal/secretstore"
	"crychic/internal/state"
	"crychic/internal/theme"
	"crychic/internal/uiprof"
)

// App coordinates Crychic's UI with the Matrix backend.
type App struct {
	*AppCore
	appPrefs
	accountPreferenceState
	ChatPane

	dirs       config.Dirs
	prefsStore *config.PrefsStore
	// overrides reads settings.json, which sets settings the app cannot change.
	overrides *config.OverridesWatcher

	accountPrefsStore *config.AccountPrefsStore
	*accountWorkspace
	workspaces map[string]*accountWorkspace
	prof       *uiprof.Recorder

	rootCx *core.Scope

	startupState        *core.Signal[string]
	startupMode         string
	startupMigration    localsecurity.DatabaseMode
	startupMigrationSig *core.Signal[localsecurity.DatabaseMode]
	startupRetry        func()
	startupDowngrade    DowngradeInfo
	// loggingOut is true while a logout runs.
	loggingOut        *core.Signal[bool]
	addingAccount     *core.Signal[bool]
	loginSessionErr   *core.Signal[error] // why nobody can sign in, or nil
	accountRev        *core.Signal[uint64]
	pendingCommitBusy bool

	trayStatus  *core.Signal[assets.TrayState]
	trayWatched bool

	// Navigation hooks wired by App shell so lower UI modules never depend on shell methods.
	onSelectSpace  func(id.RoomID)
	onSelectRoom   func(id.RoomID)
	onSelectInvite func(id.RoomID)

	schemes              *core.Signal[theme.Registry]
	schemeImports        *core.Signal[map[id.ContentURIString]bool]
	proxyApplied         config.ProxyPrefs // proxy the network last switched to
	proxyRouteRev        *core.Signal[uint64]
	proxySaving          *core.Signal[bool]
	proxySecrets         secretstore.Store
	historyStatsRev      *core.Signal[uint64]
	notifyPermission     *core.Signal[core.NotificationPermission]
	netFault             *core.Signal[netfault.Config]
	logLevel             *core.Signal[zerolog.Level]
	rawWidth             windowWidth
	rootViewRef          core.Ref // root view ref used as the uncovered layer for fullscreen mobile predictive back
	leftRoomWidth        *core.Signal[core.Points]
	spaceRailCollapsed   *core.Signal[bool]
	composerMarkdownMode *core.Signal[bool]
	rightSidebarWidth    *core.Signal[core.Points]
	resizingPane         bool
	inviteCollapsed      *core.Signal[bool]
	// headerActions mirrors prefs.RoomHeaderActions.
	headerActions        *core.Signal[[]headerAction]
	exportJob            *core.Signal[*messageExportJob]
	pendingIncomingShare *core.Signal[*incomingShareRequest]
	userDeck             *core.Signal[userDeckMode]

	// videoVolume and videoMuted preserve video audio settings across clips in one session.
	videoVolume    float64
	videoVolumeSet bool
	videoMuted     bool

	loginProxyOpen   *core.Signal[bool]
	loginProxyTarget *core.Signal[string]
	downloadsOpen    *core.Signal[bool]
	imagePackUploads *core.Signal[map[imagePackUploadKey]*imagePackUpload]

	imagePackSubscriptionsPending *keyedValues[imagePackPendingKey, bool]

	modalState
	modalRev *core.Signal[uint64]
	diagState
	translationState
	transcriptionState
	mediaState

	roomTestHooks
	peopleTestHooks
	messageTestHooks
	runtimeTestHooks
	accountTestHooks
	trustTestHooks
}

func (a *App) now() time.Time {
	if a.nowFn != nil {
		return a.nowFn()
	}
	return time.Now()
}

func (a *App) detectSystemTimeZone() string {
	if a.detectSystemTimeZoneFn != nil {
		return a.detectSystemTimeZoneFn()
	}
	return mxmodel.DetectSystemTimeZone()
}

func (a *App) serverCapabilities() mxmodel.ServerCapabilities {
	if a.serverCapsFn != nil {
		return a.serverCapsFn()
	}
	if a.matrix == nil {
		return mxmodel.ServerCapabilities{}
	}
	return a.matrix.ServerCapabilities()
}

func (a *App) getUserProperties(ctx context.Context, svc backend.Service, userID id.UserID) (string, error) {
	if a.getUserPropertiesFn != nil {
		return a.getUserPropertiesFn(ctx, userID)
	}
	if svc == nil {
		return "", mxerr.ErrClientUnavailable
	}
	return svc.GetUserProperties(ctx, userID)
}

// NewApp constructs the UI controller. prefsStore is the single owner of
// live preferences: the caller creates it once and shares it with matrix.
func NewApp(dirs config.Dirs, prefsStore *config.PrefsStore, store *state.Store) *App {
	var initAccPrefs config.AccountPreferences
	if prefsStore != nil {
		initAccPrefs = config.ExtractAccountPreferences(prefsStore.Get())
	} else {
		initAccPrefs = config.DefaultAccountPreferences()
	}
	a := &App{
		AppCore:           &AppCore{},
		ChatPane:          ChatPane{WindowController: &WindowController{}, store: store},
		dirs:              dirs,
		prefsStore:        prefsStore,
		accountPrefsStore: config.NewAccountPrefsStore(nil, "", initAccPrefs),
		workspaces:        make(map[string]*accountWorkspace),
		accountWorkspace:  newAccountWorkspace(),
		startupMode:       "ready",
	}
	a.mainUI = a
	a.onSelectSpace = a.selectSpace
	a.onSelectRoom = a.selectRoom
	a.onSelectInvite = a.selectInvite
	a.bindChatPane(mxmodel.MainPaneID)
	return a
}

// localBackend returns a service that only writes to its store.
var localBackend func(*state.Store) backend.Service

// UseLocalBackend sets how the interface gets a service for a store that has no
// account bound yet. Call it once, before NewApp.
func UseLocalBackend(f func(*state.Store) backend.Service) { localBackend = f }

// messageLink returns a matrix.to link to a message, or "" when it has none.
// Without a service it names no servers to join through.
func (a *ChatPane) messageLink(roomID id.RoomID, eventID id.EventID, sender id.UserID) string {
	if svc := a.localMatrix(); svc != nil {
		return svc.MessageLink(roomID, eventID, sender)
	}
	if roomID == "" || eventID == "" || strings.HasPrefix(string(eventID), "~") {
		return ""
	}
	return roomID.EventURI(eventID).MatrixToURL()
}

// roomLink returns a matrix.to link to a room, or "" when it has none.
func (a *ChatPane) roomLink(roomID id.RoomID) string {
	if svc := a.localMatrix(); svc != nil {
		return svc.RoomLink(roomID)
	}
	if roomID == "" {
		return ""
	}
	return roomID.URI().MatrixToURL()
}

// localMatrix returns the bound Matrix service, or a service sharing this
// App's store for local-only writes when none is bound.
func (a *ChatPane) localMatrix() backend.Service {
	if a.matrix != nil {
		return a.matrix
	}
	if a.store == nil || localBackend == nil {
		return nil
	}
	return localBackend(a.store)
}
