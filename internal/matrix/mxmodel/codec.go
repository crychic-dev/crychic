// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"cmp"
	"strings"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/state"
)

func CollapsePreviewSpaces(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	return strings.Join(strings.Fields(s), " ")
}

// previewUserName is name, else uid's localpart, for a preview line.
func previewUserName(name string, uid id.UserID) string {
	name = strings.TrimSpace(name)
	if name == "" && uid != "" {
		name = strings.TrimPrefix(string(uid), "@")
		if colon := strings.IndexByte(name, ':'); colon > 0 {
			name = name[:colon]
		}
	}
	return name
}

// BuildMessagePreview builds a locale-independent structured preview for a
// message. The UI formats it in the active locale.
func BuildMessagePreview(msg *state.Message, selfUser id.UserID, isDM bool) state.MessagePreview {
	if msg == nil || msg.IsIgnored {
		return state.MessagePreview{}
	}
	if msg.IsStatus {
		return state.MessagePreview{
			Kind:   state.PreviewStatus,
			Status: msg,
		}
	}
	senderName := previewUserName(msg.SenderName, msg.Sender)
	p := state.MessagePreview{Forwarded: msg.Forward != nil}
	switch {
	case selfUser != "" && msg.Sender == selfUser:
		p.SenderSelf = true
	case !isDM:
		p.SenderName = senderName
	}

	switch {
	case msg.IsRedacted:
		p.Kind = state.PreviewRedacted
	case msg.DecryptionError != "":
		p.Kind = state.PreviewDecryptionError
	case msg.Poll != nil:
		p.Kind = state.PreviewPoll
		p.Text = CollapsePreviewSpaces(state.PreviewPlainText(msg.Poll.Question, ""))
	case msg.UnsupportedType != "":
		p.Kind = state.PreviewUnsupported
		p.Text = msg.UnsupportedType
	case msg.Unrenderable:
		p.Kind = state.PreviewUnrenderable
	case msg.IsSticker:
		p.Kind = state.PreviewSticker
		p.Text = CollapsePreviewSpaces(state.PreviewPlainText(msg.Body, ""))
		p.Thumbs, p.ThumbCount = state.PreviewThumbsFromMessage(msg)
	case state.IsGalleryType(msg.MsgType):
		p.Kind = state.PreviewGallery
		p.Text = CollapsePreviewSpaces(state.PreviewPlainText(msg.Body, msg.FormattedBody))
		if p.Text != "" {
			p.FormattedBody = msg.FormattedBody
		}
		p.Thumbs, p.ThumbCount = state.PreviewThumbsFromMessage(msg)
	case msg.MsgType == string(event.MsgImage):
		p.Kind = state.PreviewImage
		if msg.MediaFilename != "" && strings.TrimSpace(msg.Body) != "" && msg.Body != msg.MediaFilename {
			p.Text = CollapsePreviewSpaces(state.PreviewPlainText(msg.Body, msg.FormattedBody))
			p.FormattedBody = msg.FormattedBody
		} else {
			p.Text = CollapsePreviewSpaces(cmp.Or(msg.MediaFilename, msg.Body))
		}
		p.Thumbs, p.ThumbCount = state.PreviewThumbsFromMessage(msg)
	case msg.MsgType == string(event.MsgVideo):
		p.Kind = state.PreviewVideo
		if msg.MediaFilename != "" && strings.TrimSpace(msg.Body) != "" && msg.Body != msg.MediaFilename {
			p.Text = CollapsePreviewSpaces(state.PreviewPlainText(msg.Body, msg.FormattedBody))
			p.FormattedBody = msg.FormattedBody
		} else {
			p.Text = CollapsePreviewSpaces(cmp.Or(msg.MediaFilename, msg.Body))
		}
		p.Thumbs, p.ThumbCount = state.PreviewThumbsFromMessage(msg)
	case msg.MsgType == string(event.MsgAudio) && msg.IsVoice:
		p.Kind = state.PreviewVoice
		if msg.MediaFilename != "" && strings.TrimSpace(msg.Body) != "" && msg.Body != msg.MediaFilename {
			p.Text = CollapsePreviewSpaces(state.PreviewPlainText(msg.Body, msg.FormattedBody))
			p.FormattedBody = msg.FormattedBody
		}
	case msg.MsgType == string(event.MsgAudio):
		p.Kind = state.PreviewAudio
	case msg.MsgType == string(event.MsgFile):
		p.Kind = state.PreviewFile
		p.Text = CollapsePreviewSpaces(state.PreviewPlainText(msg.MediaFilename, ""))
	case msg.Location != nil:
		p.Kind = state.PreviewLocation
		p.Text = CollapsePreviewSpaces(state.PreviewPlainText(msg.Location.Description, ""))
	case msg.MsgType == string(event.MsgEmote) && msg.Forward != nil:
		// A forwarded emote acts out its original sender, under whoever
		// forwarded it.
		p.Kind = state.PreviewEmote
		p.Text = CollapsePreviewSpaces(state.PreviewPlainText(msg.Body, msg.FormattedBody))
		p.FormattedBody = msg.FormattedBody
		p.EmoteActorName = previewUserName(msg.Forward.SenderName, msg.Forward.Sender)
	case msg.MsgType == string(event.MsgEmote):
		p.Kind = state.PreviewEmote
		p.Text = CollapsePreviewSpaces(state.PreviewPlainText(msg.Body, msg.FormattedBody))
		p.FormattedBody = msg.FormattedBody
		if !p.SenderSelf {
			p.EmoteActorName = senderName
		}
		p.SenderName = ""
	default:
		body := CollapsePreviewSpaces(state.PreviewPlainText(msg.Body, msg.FormattedBody))
		if body != "" {
			p.Kind = state.PreviewText
			p.Text = body
			p.FormattedBody = msg.FormattedBody
			p.Thumbs, p.ThumbCount = state.PreviewThumbsFromMessage(msg)
			if p.ThumbCount == 0 {
				p.PreviewURL = msg.PreviewURL
			}
		}
	}
	return p
}
