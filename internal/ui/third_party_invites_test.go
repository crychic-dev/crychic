// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
	"crychic/internal/ui/kit"
)

func newPendingInvitesTestApp(t *testing.T, caps mxmodel.RoomModerationCaps, revokeErr error) (*App, *nsgotest.App, func() []string) {
	t.Helper()
	a, app := newMutualRoomsUITestApp(t, "en-US")
	var mu sync.Mutex
	pending := []mxmodel.ThirdPartyInvite{
		{Token: "tok1", DisplayName: "b...@example.org", Sender: "@alice:example.org", SenderName: "Alice"},
		{Token: "tok2", DisplayName: "c...@example.org", Sender: "@alice:example.org", SenderName: "Alice"},
	}
	var calls []string
	(&thirdPartyInviteFake{
		invites: func(roomID id.RoomID) []mxmodel.ThirdPartyInvite {
			if roomID != "!r1:example.org" {
				return nil
			}
			mu.Lock()
			defer mu.Unlock()
			return slices.Clone(pending)
		},
		caps: func(id.RoomID) mxmodel.RoomModerationCaps { return caps },
		revoke: func(_ context.Context, roomID id.RoomID, token string) error {
			mu.Lock()
			defer mu.Unlock()
			calls = append(calls, string(roomID)+" "+token)
			if revokeErr != nil {
				return revokeErr
			}
			pending = slices.DeleteFunc(pending, func(inv mxmodel.ThirdPartyInvite) bool { return inv.Token == token })
			return nil
		},
	}).install(a)
	a.NotifyStateChanged()
	a.openRightPane("members")
	app.Advance(0)
	return a, app, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(calls)
	}
}

func TestPendingThirdPartyInvitesDialogAndRevoke(t *testing.T) {
	t.Parallel()
	a, app, calls := newPendingInvitesTestApp(t, mxmodel.RoomModerationCaps{CanInvite: true}, nil)

	requireTexts(t, app, "2 pending invitations")
	app.Press("id:members-pending-invites")
	app.Settle()

	if got, _ := modalPayload[id.RoomID](a, "pending-invites"); got != "!r1:example.org" {
		t.Fatalf("pending-invites room = %q, want !r1:example.org", got)
	}
	requireTexts(t, app, "Pending Invitations", "b...@example.org", "c...@example.org", "Invited by Alice", "Revoke")

	app.Press("id:pending-invite-tok1 >> text:Revoke")
	waitUntil(t, app, "revoked tok1", func() bool {
		return len(calls()) == 1 && !slices.Contains(app.Texts(), "b...@example.org")
	})
	requireTexts(t, app, "c...@example.org", "Revoked invitation for b...@example.org")

	app.SetEnvironment(core.Environment{Locale: "zh-Hans"})
	app.Settle()
	requireTexts(t, app, "待处理邀请", "撤回", "由 Alice 邀请")
}

func TestPendingThirdPartyInvitesHidesRevokeWithoutPermission(t *testing.T) {
	t.Parallel()
	_, app, _ := newPendingInvitesTestApp(t, mxmodel.RoomModerationCaps{CanInvite: false}, nil)

	app.Press("id:members-pending-invites")
	app.Settle()
	requireTexts(t, app, "Pending Invitations", "b...@example.org")
	if slices.Contains(app.Texts(), "Revoke") {
		t.Fatalf("Revoke button should be hidden when CanInvite is false: %q", app.Texts())
	}
}

func TestPendingThirdPartyInvitesRevokeFailureKeepsRow(t *testing.T) {
	t.Parallel()
	_, app, calls := newPendingInvitesTestApp(t, mxmodel.RoomModerationCaps{CanInvite: true}, errors.New("forbidden"))

	app.Press("id:members-pending-invites")
	app.Settle()
	app.Press("id:pending-invite-tok1 >> text:Revoke")
	waitUntil(t, app, "revoke error toast", func() bool {
		return len(calls()) == 1 && slices.Contains(app.Texts(), "Could not revoke invitation: forbidden")
	})
	requireTexts(t, app, "b...@example.org")
}

func TestInviteDialogMatrixIDAndEmailRouting(t *testing.T) {
	t.Parallel()
	api := &fakeIdentityServerAPI{
		cfg: state.IdentityServerState{
			Mode:    state.IdentityServerConfigured,
			BaseURL: "https://vector.im",
		},
		requireTerms: false,
	}
	a, app := newMutualRoomsUITestApp(t, "en-US")
	fakeIdentityServer(a, api)

	var mu sync.Mutex
	var calls []string
	var nextErr error
	fakeInvite(a, func(_ context.Context, roomID id.RoomID, target, locale string) error {
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, string(roomID)+"|"+target+"|"+locale)
		err := nextErr
		nextErr = nil
		return err
	})

	// 1. Matrix ID submission works unchanged.
	a.openInviteDialog("!r1:example.org")
	app.Advance(kit.MotionNormal)
	requireTexts(t, app, "Invite to Room", "Matrix ID or Email Address")
	app.Type("id:invite-target-entry >> role:textbox >> nth=0", "@bob:example.org")
	app.Settle()
	app.Press("id:invite-submit")
	waitUntil(t, app, "matrix id invited", func() bool {
		return !a.hasModal("invite-user") && a.toastText.Get() == "Invited @bob:example.org"
	})
	app.Settle()

	// 2. Reopen during exit with a fresh target. A failed invite keeps the email for retry.
	mu.Lock()
	nextErr = errors.New("not allowed")
	mu.Unlock()
	a.openInviteDialog("!r1:example.org")
	app.Settle()
	app.Type("id:invite-target-entry >> role:textbox >> nth=0", "bob@example.org")
	app.Settle()
	app.Press("id:invite-submit")
	waitUntil(t, app, "error shown", func() bool {
		return slices.Contains(app.Texts(), "not allowed")
	})
	if got, _ := modalPayload[id.RoomID](a, "invite-user"); got != "!r1:example.org" {
		t.Fatal("invite dialog should stay open on error")
	}

	// 3. Terms error opens terms dialog and retries invite upon agreement.
	mu.Lock()
	nextErr = &mxmodel.IdentityTermsRequiredError{
		ServerURL: "https://vector.im",
		Policies:  []mxmodel.IdentityPolicy{{ID: "privacy", Version: "1", Name: "Privacy Policy", URL: "https://vector.im/privacy"}},
	}
	mu.Unlock()
	app.Press("id:invite-submit")
	waitUntil(t, app, "terms prompt opens", func() bool {
		return slices.Contains(app.Texts(), "Identity Server Terms")
	})
	app.Press("id:identity-terms-agree")
	waitUntil(t, app, "invite retried after terms", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(calls) == 4 && !a.hasModal("invite-user")
	})

	mu.Lock()
	gotCalls := slices.Clone(calls)
	mu.Unlock()
	const emailInvite = "!r1:example.org|bob@example.org|en"
	want := []string{"!r1:example.org|@bob:example.org|en", emailInvite, emailInvite, emailInvite}
	if !slices.Equal(gotCalls, want) {
		t.Fatalf("calls = %q, want %q", gotCalls, want)
	}
}

func TestInviteDialogEmailMissingIdentityServerGuidance(t *testing.T) {
	t.Parallel()
	api := &fakeIdentityServerAPI{
		cfg: state.IdentityServerState{Mode: state.IdentityServerUnset},
	}
	a, app := newMutualRoomsUITestApp(t, "en-US")
	fakeIdentityServer(a, api)

	a.openInviteDialog("!r1:example.org")
	app.Settle()
	app.Type("id:invite-target-entry >> role:textbox >> nth=0", "bob@example.org")
	app.Settle()

	requireTexts(t, app, "Connect an identity server in Account settings to invite by email.", "Account Settings")

	// Opening Account settings switches to the account tab without clearing invite dialog or input.
	app.Press("id:invite-open-account")
	app.Settle()
	if !a.settingsOpen.Get() || a.settingsTab.Get() != "account" {
		t.Fatalf("settingsOpen=%v tab=%q, want open account", a.settingsOpen.Get(), a.settingsTab.Get())
	}
	if got, _ := modalPayload[id.RoomID](a, "invite-user"); got != "!r1:example.org" {
		t.Fatal("invite dialog should remain ready underneath settings")
	}

	// Verify Chinese locale text as well.
	a.settingsOpen.Set(false)
	app.SetEnvironment(core.Environment{Locale: "zh-Hans"})
	app.Settle()
	requireTexts(t, app, "Matrix ID 或邮箱地址", "请在账号设置中连接身份服务器后再通过邮箱邀请。", "账号设置")
}
