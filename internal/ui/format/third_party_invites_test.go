// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/locales"
	"crychic/internal/matrix"
	"crychic/internal/matrix/identity"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
)

func TestThirdPartyInviteStatusSpansAndLocale(t *testing.T) {
	actorPill := core.Text{Content: "ACTOR_PILL"}

	cases := []struct {
		name   string
		msg    *state.Message
		enText string
		zhText string
	}{
		{
			name: "active with display name",
			msg: &state.Message{
				IsStatus:    true,
				StatusKind:  state.StatusThirdPartyInvite,
				Sender:      "@alice:example.org",
				SenderName:  "Alice",
				StatusValue: "b...@example.org",
			},
			enText: "Alice sent an invitation to b...@example.org",
			zhText: "Alice 向 b...@example.org 发送了邀请",
		},
		{
			name: "active generic",
			msg: &state.Message{
				IsStatus:   true,
				StatusKind: state.StatusThirdPartyInvite,
				Sender:     "@alice:example.org",
				SenderName: "Alice",
			},
			enText: "Alice sent an invitation",
			zhText: "Alice 发送了一份邀请",
		},
		{
			name: "revoked with display name",
			msg: &state.Message{
				IsStatus:    true,
				StatusKind:  state.StatusThirdPartyInviteRevoked,
				Sender:      "@alice:example.org",
				SenderName:  "Alice",
				StatusValue: "b...@example.org",
			},
			enText: "Alice revoked the invitation for b...@example.org",
			zhText: "Alice 撤回了对 b...@example.org 的邀请",
		},
		{
			name: "revoked generic",
			msg: &state.Message{
				IsStatus:   true,
				StatusKind: state.StatusThirdPartyInviteRevoked,
				Sender:     "@alice:example.org",
				SenderName: "Alice",
			},
			enText: "Alice revoked an invitation",
			zhText: "Alice 撤回了一份邀请",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			enMsgs := locales.In("en")
			if got := StatusPlainText(enMsgs, tc.msg); got != tc.enText {
				t.Fatalf("en plain = %q, want %q", got, tc.enText)
			}
			zhMsgs := locales.In("zh-Hans")
			if got := StatusPlainText(zhMsgs, tc.msg); got != tc.zhText {
				t.Fatalf("zh plain = %q, want %q", got, tc.zhText)
			}
			spans := StatusSpans(enMsgs, tc.msg, actorPill, nil)
			inlineCount := 0
			var textParts []string
			for _, sp := range spans {
				if sp.Attachment != nil {
					inlineCount++
				} else {
					textParts = append(textParts, sp.Content)
				}
			}
			if inlineCount != 1 {
				t.Fatalf("inline pill count = %d, want 1 (sender only)", inlineCount)
			}
			if tc.msg.StatusValue != "" && !strings.Contains(strings.Join(textParts, ""), tc.msg.StatusValue) {
				t.Fatalf("plain text parts %q missing %q", textParts, tc.msg.StatusValue)
			}
		})
	}
}

func TestFormatInviteErrorsAndSlashUsage(t *testing.T) {
	en := locales.In("en")
	zh := locales.In("zh-Hans")

	if got := MatrixError(en, identity.ErrInvalidEmail); got != en.ErrInvalidEmail() {
		t.Fatalf("en ErrInvalidEmail = %q", got)
	}
	if got := MatrixError(zh, identity.ErrInvalidEmail); got != zh.ErrInvalidEmail() {
		t.Fatalf("zh ErrInvalidEmail = %q", got)
	}
	enUsage, enDesc := SlashCommandMeta(en, "invite")
	if enUsage != en.CmdUsageInvite() || enDesc != en.CmdDescInvite() {
		t.Fatalf("en invite meta = %q %q", enUsage, enDesc)
	}
	zhUsage, zhDesc := SlashCommandMeta(zh, "invite")
	if zhUsage != zh.CmdUsageInvite() || zhDesc != zh.CmdDescInvite() {
		t.Fatalf("zh invite meta = %q %q", zhUsage, zhDesc)
	}
}

func TestInviteHistoryFeedback(t *testing.T) {
	res := matrix.CommandResult{FeedbackKind: mxmodel.CmdFeedbackInvited, FeedbackTarget: "Alice", InviteHistory: matrix.HistoryNoEligibleDevices}
	if got := CommandFeedback(locales.In("zh-Hans"), res); got != "已邀请 Alice，但对方没有可接收历史消息的已验证设备" {
		t.Fatal(got)
	}
	res.InviteHistory = matrix.HistoryShareFailed
	if got := CommandFeedback(locales.In("en"), res); got != "Invited Alice, but couldn’t share earlier messages" {
		t.Fatal(got)
	}
}
