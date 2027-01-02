// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"errors"
	"strings"
	"testing"

	"crychic/internal/matrix/uia"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/matrix/gomukscmd"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
)

func TestStructuredStatusSpansAndWordOrder(t *testing.T) {
	en := locales.In("en")
	zh := locales.In("zh-Hans")

	kick := &state.Message{
		Sender:           "@alice:example.org",
		SenderName:       "Alice",
		IsStatus:         true,
		StatusKind:       state.StatusMemberKicked,
		StatusTarget:     "@bob:example.org",
		StatusTargetName: "Bob",
		StatusReason:     "spam",
	}
	if got := StatusPlainText(en, kick); got != "Alice kicked Bob (spam)" {
		t.Fatalf("en kick = %q", got)
	}
	if got := StatusPlainText(zh, kick); got != "Alice 将 Bob 移出了房间（spam）" {
		t.Fatalf("zh kick = %q", got)
	}

	actorPill := core.View{TestID: "actor-pill"}
	targetPill := core.View{TestID: "target-pill"}
	zhSpans := StatusSpans(zh, kick, actorPill, targetPill)
	// Chinese puts target in the middle: [actor] " 将 " [target] " 移出了房间（spam）"
	if len(zhSpans) != 4 {
		t.Fatalf("expected 4 spans for zh kick, got %d: %+v", len(zhSpans), zhSpans)
	}
	if zhSpans[0].Attachment == nil || zhSpans[0].Content != "Alice" {
		t.Fatalf("span[0] should be actor pill, got %+v", zhSpans[0])
	}
	if zhSpans[1].Content != " 将 " {
		t.Fatalf("span[1] = %q, want %q", zhSpans[1].Content, " 将 ")
	}
	if zhSpans[2].Attachment == nil || zhSpans[2].Content != "Bob" {
		t.Fatalf("span[2] should be target pill, got %+v", zhSpans[2])
	}
	if zhSpans[3].Content != " 移出了房间（spam）" {
		t.Fatalf("span[3] = %q, want %q", zhSpans[3].Content, " 移出了房间（spam）")
	}

	// Verify en-XA pseudolocale preserves both pill attachments intact.
	pseudoSpans := StatusSpans(locales.In(i18n.PseudoAccents), kick, actorPill, targetPill)
	attachments := 0
	for _, sp := range pseudoSpans {
		if sp.Attachment != nil {
			attachments++
		}
	}
	if attachments != 2 {
		t.Fatalf("expected 2 pill attachments in en-XA, got %d: %+v", attachments, pseudoSpans)
	}
}

func TestLocalizedRedactionAndDecryptionAndPreviews(t *testing.T) {
	en := locales.In("en")
	zh := locales.In("zh-Hans")

	// Redaction variants
	ownDel := &state.Message{Sender: "@a:ex", SenderName: "Alice", IsRedacted: true, RedactedBySender: "@a:ex", RedactedByName: "Alice"}
	modDel := &state.Message{Sender: "@a:ex", SenderName: "Alice", IsRedacted: true, RedactedBySender: "@b:ex", RedactedByName: "Bob", RedactedReason: "off-topic"}
	if got := redactedMessage(en, ownDel); got != "Message deleted" {
		t.Fatalf("en ownDel = %q", got)
	}
	unknownDel := &state.Message{Sender: "@a:ex", SenderName: "Alice", IsRedacted: true}
	if got := redactedMessage(en, unknownDel); got != "Message deleted" {
		t.Fatalf("en unknownDel = %q", got)
	}
	if got := redactedMessage(en, modDel); got != "Bob deleted Alice's message (off-topic)" {
		t.Fatalf("en modDel = %q", got)
	}
	if got := redactedMessage(zh, modDel); got != "Bob 删除了 Alice 的消息（off-topic）" {
		t.Fatalf("zh modDel = %q", got)
	}

	// Decryption error
	decErr := &state.Message{DecryptionError: "missing session"}
	if got := MessageBodyText(en, decErr); got != "Unable to decrypt message (missing session)" {
		t.Fatalf("en decErr = %q", got)
	}
	if got := MessageBodyText(zh, decErr); got != "无法解密消息（missing session）" {
		t.Fatalf("zh decErr = %q", got)
	}

	// Room & reply previews
	selfPhoto := state.MessagePreview{Kind: state.PreviewImage, SenderSelf: true}
	if s, txt := MessagePreview(en, selfPhoto); s != "You" || txt != "Photo" {
		t.Fatalf("en selfPhoto = (%q, %q)", s, txt)
	}
	if s, txt := MessagePreview(zh, selfPhoto); s != "你" || txt != "图片" {
		t.Fatalf("zh selfPhoto = (%q, %q)", s, txt)
	}

	imgReply := &state.ReplyRef{MsgType: string(event.MsgImage), Resolved: true}
	if got := ReplyRefSnippet(zh, imgReply); got != "图片" {
		t.Fatalf("zh image reply = %q", got)
	}
	redactedReply := &state.ReplyRef{IsRedacted: true, Resolved: true}
	if got := ReplyRefSnippet(zh, redactedReply); got != "消息已删除" {
		t.Fatalf("zh redacted reply = %q", got)
	}
	if _, txt := MessagePreview(en, state.MessagePreview{Kind: state.PreviewLocation, Text: "Office"}); txt != "Location: Office" {
		t.Fatalf("en location preview = %q", txt)
	}
	if _, txt := MessagePreview(zh, state.MessagePreview{Kind: state.PreviewPoll, Text: "午饭？"}); txt != "投票：午饭？" {
		t.Fatalf("zh poll preview = %q", txt)
	}
	if got := ReplyRefSnippet(zh, &state.ReplyRef{MsgType: string(event.MsgLocation), Resolved: true}); got != "位置" {
		t.Fatalf("zh location reply = %q", got)
	}
	loadingPin := state.PinnedMessage{Preview: state.MessagePreview{Kind: state.PreviewLoadingPinned}}
	if got := PinnedSnippet(zh, loadingPin); got != "正在加载置顶消息…" {
		t.Fatalf("zh loading pin = %q", got)
	}

	spoilerText := "before " + state.PreviewSpoilerToken + " after"
	if s, txt := MessagePreview(en, state.MessagePreview{Kind: state.PreviewText, SenderName: "Alice", Text: spoilerText}); s != "Alice" || txt != "before [Spoiler] after" {
		t.Fatalf("en spoiler preview = (%q, %q)", s, txt)
	}
	if s, txt := MessagePreview(zh, state.MessagePreview{Kind: state.PreviewText, SenderName: "Alice", Text: spoilerText}); s != "Alice" || txt != "before [剧透] after" {
		t.Fatalf("zh spoiler preview = (%q, %q)", s, txt)
	}
	if got := ReplyRefSnippet(en, &state.ReplyRef{Resolved: true, Snippet: spoilerText}); got != "before [Spoiler] after" {
		t.Fatalf("en spoiler reply = %q", got)
	}
	if got := ReplyRefSnippet(zh, &state.ReplyRef{Resolved: true, Snippet: spoilerText}); got != "before [剧透] after" {
		t.Fatalf("zh spoiler reply = %q", got)
	}
	if got := PinnedSnippet(zh, state.PinnedMessage{Preview: state.MessagePreview{}, Snippet: spoilerText}); got != "before [剧透] after" {
		t.Fatalf("zh spoiler pin = %q", got)
	}
	literal := "before " + state.PreviewSpoilerToken + " after"
	escaped := state.PreviewPlainText(literal, "")
	if got := PreviewText(en, escaped); got != literal {
		t.Fatalf("literal token preview = %q, want %q", got, literal)
	}

	// Unsupported event placeholders
	unsupMsg := &state.Message{UnsupportedType: "m.poll.start"}
	if got := MessageBodyText(en, unsupMsg); got != "Unsupported message (m.poll.start)" {
		t.Fatalf("en unsup body = %q", got)
	}
	if got := MessageBodyText(zh, unsupMsg); got != "不支持的消息（m.poll.start）" {
		t.Fatalf("zh unsup body = %q", got)
	}
	if s, txt := MessagePreview(en, state.MessagePreview{Kind: state.PreviewUnsupported, SenderSelf: true, Text: "m.poll.start"}); s != "You" || txt != "Unsupported message (m.poll.start)" {
		t.Fatalf("en unsup preview = (%q, %q)", s, txt)
	}
	if s, txt := MessagePreview(zh, state.MessagePreview{Kind: state.PreviewUnsupported}); s != "" || txt != "不支持的消息" {
		t.Fatalf("zh unsup generic preview = (%q, %q)", s, txt)
	}
	if got := ReplyRefSnippet(zh, &state.ReplyRef{UnsupportedType: "m.poll.start", Resolved: true}); got != "不支持的消息（m.poll.start）" {
		t.Fatalf("zh unsup reply = %q", got)
	}
	unsupPin := state.PinnedMessage{Preview: state.MessagePreview{Kind: state.PreviewUnsupported, Text: "m.poll.start"}}
	if got := PinnedSnippet(zh, unsupPin); got != "不支持的消息（m.poll.start）" {
		t.Fatalf("zh unsup pin = %q", got)
	}
}

func TestLocalizedRolesMetadataAndSASEmojis(t *testing.T) {
	en := locales.In("en")
	zh := locales.In("zh-Hans")

	if got := PowerLevelRole(en, 100); got != "Admin (100)" {
		t.Fatalf("en admin = %q", got)
	}
	if got := PowerLevelRole(zh, 50); got != "版主（50）" {
		t.Fatalf("zh mod = %q", got)
	}
	if got := JoinRuleLabel(zh, event.JoinRuleRestricted); got != zh.JoinRuleRestricted() {
		t.Fatalf("zh join rule = %q", got)
	}
	if got := HistoryVisibilityLabel(zh, event.HistoryVisibilityShared); got != zh.HistoryVisShared() {
		t.Fatalf("zh history vis = %q", got)
	}
	if got := GuestAccessLabel(zh, event.GuestAccessForbidden); got != zh.GuestAccessForbidden() {
		t.Fatalf("zh guest access = %q", got)
	}
	if got := EncryptionLabel(zh, id.AlgorithmMegolmV1); got != zh.EncryptionE2EE() {
		t.Fatalf("zh e2ee = %q", got)
	}

	// All 64 Matrix spec SAS emoji names must be localized in zh-Hans.
	sasSpecNames := []string{
		"Dog", "Cat", "Lion", "Horse", "Unicorn", "Pig", "Elephant", "Rabbit",
		"Panda", "Rooster", "Penguin", "Turtle", "Fish", "Octopus", "Butterfly", "Flower",
		"Tree", "Cactus", "Mushroom", "Globe", "Moon", "Cloud", "Fire", "Banana",
		"Apple", "Strawberry", "Corn", "Pizza", "Cake", "Heart", "Smiley", "Robot",
		"Hat", "Glasses", "Spanner", "Santa", "Thumbs Up", "Umbrella", "Hourglass", "Clock",
		"Gift", "Light Bulb", "Book", "Pencil", "Paperclip", "Scissors", "Lock", "Key",
		"Hammer", "Telephone", "Flag", "Train", "Bicycle", "Aeroplane", "Rocket", "Trophy",
		"Ball", "Guitar", "Trumpet", "Bell", "Anchor", "Headphones", "Folder", "Pin",
	}
	for _, name := range sasSpecNames {
		if got := SASEmojiName(en, name); got != name {
			t.Fatalf("en SAS %q = %q", name, got)
		}
		zhGot := SASEmojiName(zh, name)
		if zhGot == "" || zhGot == name {
			t.Fatalf("zh-Hans SAS %q was not translated: got %q", name, zhGot)
		}
	}

	// Verification cancel reasons
	if got := VerificationCancelReason(zh, state.VerifyCancelTimeout); got != zh.VerifyCancelTimeout() {
		t.Fatalf("zh cancel timeout = %q", got)
	}
	if got := VerificationCancelReason(zh, state.VerifyCancelKeyTransfer); !strings.Contains(got, "恢复密钥") {
		t.Fatalf("zh cancel key transfer = %q", got)
	}
}

func TestLocalizedSlashCommandsAndErrors(t *testing.T) {
	en := locales.In("en")
	zh := locales.In("zh-Hans")

	for _, cmd := range mxmodel.SlashCommands {
		enUsage, enDesc := SlashCommandMeta(en, cmd.Name)
		zhUsage, zhDesc := SlashCommandMeta(zh, cmd.Name)
		if enDesc == "" || zhDesc == "" || zhDesc == enDesc {
			t.Fatalf("command /%s missing translation: en=%q zh=%q", cmd.Name, enDesc, zhDesc)
		}
		if cmd.TakesArgs && (enUsage == "" || zhUsage == "") {
			t.Fatalf("command /%s missing usage: en=%q zh=%q", cmd.Name, enUsage, zhUsage)
		}
	}

	for _, cmd := range gomukscmd.GomuksCommands() {
		enDesc := GomuksCommandDesc(en, cmd)
		zhDesc := GomuksCommandDesc(zh, cmd)
		if enDesc == "" || zhDesc == "" || zhDesc == enDesc {
			t.Fatalf("local command /%s missing translation: en=%q zh=%q", cmd.Command, enDesc, zhDesc)
		}
	}
	if got := MatrixError(en, &mxmodel.CommandError{Kind: mxmodel.CmdErrUsage, Cmd: "upgraderoom"}); got != "Usage: /upgraderoom" {
		t.Fatalf("en upgraderoom usage err = %q, want %q", got, "Usage: /upgraderoom")
	}

	// Command feedback and structured errors
	if got := CommandFeedback(zh, mxmodel.CommandResult{FeedbackKind: mxmodel.CmdFeedbackKicked, FeedbackTarget: "@bob:ex"}); got != "已移出 @bob:ex" {
		t.Fatalf("zh kick feedback = %q", got)
	}
	if got := MatrixError(zh, &mxmodel.CommandError{Kind: mxmodel.CmdErrUsage, Cmd: "kick"}); got != "用法：/kick <@用户:服务器> [原因]" {
		t.Fatalf("zh usage err = %q", got)
	}
	if got := MatrixError(zh, &mxmodel.CommandError{Kind: mxmodel.CmdErrUnknown, Cmd: "nope"}); !strings.Contains(got, "/nope 不是命令") {
		t.Fatalf("zh unknown cmd err = %q", got)
	}
	if got := MatrixError(zh, mxmodel.ErrNothingToRepeat); got != "没有可以复读的消息" {
		t.Fatalf("zh nothing-to-repeat err = %q", got)
	}
	if got := MatrixError(zh, &mxmodel.AuthServerError{Kind: mxmodel.AuthServerNoLoginMethod, Server: "example.org"}); got != "example.org 未提供支持的登录方式" {
		t.Fatalf("zh auth server err = %q", got)
	}
	// Homeserver error text passes through verbatim.
	rawServerErr := errors.New("M_FORBIDDEN: You are not allowed to post")
	if got := MatrixError(zh, rawServerErr); got != rawServerErr.Error() {
		t.Fatalf("raw server error altered: got %q, want %q", got, rawServerErr.Error())
	}
}

func TestMatrixErrorsLocalized(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want func(locales.Messages) string
	}{
		{mxmodel.ErrInviteBlocked, locales.Messages.ErrInviteBlocked},
		{mxmodel.ErrGuestAccessForbidden, locales.Messages.ErrGuestAccessForbidden},
		{mxmodel.ErrGuestRegistrationUnsupported, locales.Messages.ErrGuestRegistrationUnsupported},
		{mxmodel.ErrNotGuestAccount, locales.Messages.ErrNotGuestAccount},
		{mxmodel.ErrRegisterUnsupported, locales.Messages.ErrRegisterUnsupported},
		{mxmodel.ErrUsernameInUse, locales.Messages.ErrUsernameInUse},
		{mxmodel.ErrUsernameInvalid, locales.Messages.ErrUsernameInvalid},
		{mxmodel.ErrUsernameExclusive, locales.Messages.ErrUsernameExclusive},
		{mxmodel.ErrRegisterRateLimited, locales.Messages.ErrRegisterRateLimited},
		{mxmodel.ErrRegisterTokenRequired, locales.Messages.ErrRegisterTokenRequired},
		{mxmodel.ErrRegisterNoSupportedFlow, locales.Messages.ErrRegisterNoSupportedFlow},
		{&uia.WeakPasswordError{}, locales.Messages.AccountPasswordWeak},
		{&uia.WeakPasswordError{Reason: "too short"}, func(msgs locales.Messages) string { return msgs.AccountPasswordWeakReason("too short") }},
	} {
		for _, lang := range []string{"en", "zh-Hans"} {
			msgs := locales.In(lang)
			if got, want := MatrixError(msgs, tc.err), tc.want(msgs); got != want {
				t.Errorf("%s MatrixError(%v) = %q, want %q", lang, tc.err, got, want)
			}
		}
	}
}
