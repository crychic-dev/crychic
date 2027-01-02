// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"cmp"
	"crychic/internal/backend"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"maunium.net/go/mautrix/id"

	"crychic/internal/config"
	"crychic/internal/locales"
	"crychic/internal/matrix/mxmodel"
)

// pushFallbackRefreshInterval is the low-frequency periodic catch-up interval
// used while UnifiedPush is active, avoiding unnecessary 15-minute wakeups
// while keeping a safety net if the distributor is frozen by the OS.
const pushFallbackRefreshInterval = 3 * time.Hour

// keepNotifyingInBackground has Android start the app now and then while an
// account shows notifications, as none arrive once the system has ended it,
// and saves the language to show them in. The schedule covers all accounts,
// so it can slow down only when push reaches every account that notifies.
func (a *App) keepNotifyingInBackground(cx *core.Scope) {
	if cx.Env().OS() != core.OSAndroid || !cx.Env().CanBackgroundRefresh() {
		return
	}
	a.push.ensureSignals(cx)
	cx.Effect(func() {
		lang := i18n.Language(cx)
		if a.prefsStore.Get().ShownLanguage != lang {
			a.savePrefs(func(p *config.Preferences) { p.ShownLanguage = lang })
		}
	})
	var (
		known  bool
		wanted atomic.Int64
		asking sync.Mutex
	)
	cx.Effect(func() {
		a.observeService()
		if a.accountRev != nil {
			_ = a.accountRev.Get()
		}
		_ = a.notifyPrefs.Get()
		chosen := a.prefs.Get().PushDistributor
		_ = a.push.stateRev.Get()
		if a.accounts == nil {
			return
		}
		var interval time.Duration
		for _, s := range a.accounts.Sessions() {
			if !s.Prefs.Get().Notifications.Enabled {
				continue
			}
			if !a.push.activeFor(s.ID, chosen) {
				interval = core.MinBackgroundRefreshInterval
				break
			}
			interval = pushFallbackRefreshInterval
		}
		if known && interval == time.Duration(wanted.Load()) {
			return
		}
		known = true
		wanted.Store(int64(interval))
		// The call waits for the system's answer.
		go func() {
			asking.Lock()
			defer asking.Unlock()
			if err := setBackgroundRefreshInterval(time.Duration(wanted.Load())); err != nil {
				log.Warn().Err(err).Msg("Failed to change the background refresh schedule")
			}
		}()
	})
}

func setBackgroundRefreshInterval(interval time.Duration) error {
	if interval <= 0 {
		return core.CancelBackgroundRefresh()
	}
	return core.ScheduleBackgroundRefresh(interval)
}

// BackgroundNotifier shows what the accounts notify of while there is no
// window, in the language the last one showed.
type BackgroundNotifier struct {
	accounts backend.Accounts
	msgs     locales.Messages
	show     func(core.Notification) (bool, error)
	close    func(notificationID string) error
	log      zerolog.Logger

	showing sync.WaitGroup
	// mu guards tracker, and keeps the notifications in order as they show.
	mu      sync.Mutex
	tracker notificationTracker
}

// NewBackgroundNotifier returns a notifier for accounts that shows
// notifications with show and closes them by their ID with closeShown, such as
// core.BackgroundRefresh's Notify and CloseNotification.
func NewBackgroundNotifier(accounts backend.Accounts, prefs config.Preferences, show func(core.Notification) (bool, error), closeShown func(string) error, log zerolog.Logger) *BackgroundNotifier {
	return &BackgroundNotifier{
		accounts: accounts,
		msgs:     locales.In(cmp.Or(prefs.Language, prefs.ShownLanguage)),
		show:     show,
		close:    closeShown,
		log:      log,
		tracker:  newNotificationTracker(),
	}
}

// HandleEvent shows and closes notifications. Subscribe it to the accounts.
func (b *BackgroundNotifier) HandleEvent(e backend.Event) {
	switch e := e.(type) {
	case backend.Notified:
		b.notify(e.Notification)
	case backend.NotificationsDismissed:
		b.dismiss(e.AccountID, e.RoomID)
	}
}

func (b *BackgroundNotifier) notify(n mxmodel.Notification) {
	s := b.accounts.Session(n.AccountID)
	if s == nil {
		return
	}
	prefs := s.Prefs.Get().Notifications
	if !prefs.Enabled {
		return
	}
	notif := systemNotification(b.msgs, n, prefs, b.accounts.AccountCount() > 1)
	icon, picture := notificationImages(n, prefs, notif.Conversation != nil)
	b.mu.Lock()
	if n.ThreadRoot != "" {
		b.tracker.addThread(accountRoomKey{accountID: n.AccountID, roomID: n.RoomID}, n.ThreadRoot)
	}
	b.tracker.awaitImages(&notif)
	b.mu.Unlock()
	b.showing.Go(func() {
		addNotificationImages(&notif, s.Service, icon, picture)
		b.mu.Lock()
		defer b.mu.Unlock()
		if !b.tracker.finishImages(&notif) || b.accounts.Session(n.AccountID) != s {
			return
		}
		current := s.Prefs.Get().Notifications
		if !current.Enabled {
			return
		}
		if prefs.ShowContent && !current.ShowContent {
			notif = systemNotification(b.msgs, n, current, b.accounts.AccountCount() > 1)
		}
		if _, err := b.show(notif); err != nil {
			b.log.Warn().Err(err).Msg("Failed to show a notification in the background")
		}
	})
}

// dismiss closes the room's notification and, of its threads, those this run
// notified of.
func (b *BackgroundNotifier) dismiss(accountID string, roomID id.RoomID) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closeLocked(roomNotificationIDFor(accountID, roomID))
	for root := range b.tracker.takeThreads(accountRoomKey{accountID: accountID, roomID: roomID}) {
		b.closeLocked(threadNotificationIDFor(accountID, roomID, root))
	}
}

// closeLocked closes the notification with notificationID, also one still
// waiting for its image or left by an earlier run. b.mu must be held.
func (b *BackgroundNotifier) closeLocked(notificationID string) {
	b.tracker.dropPending(notificationID)
	if err := b.close(notificationID); err != nil {
		b.log.Warn().Err(err).Msg("Failed to close a notification in the background")
	}
}

// Wait returns once every notification so far is shown or dropped.
func (b *BackgroundNotifier) Wait() { b.showing.Wait() }
