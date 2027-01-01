// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"strings"

	"golang.org/x/net/html"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/event/extev"

	"crychic/internal/mxrich"
	"crychic/internal/state"
)

// RoomTopic holds the parsed plain text and optional MSC3765 HTML body of an
// m.room.topic state event.
type RoomTopic struct {
	Plain string
	HTML  string
}

// Empty reports whether the topic has neither plain text nor HTML content.
func (t RoomTopic) Empty() bool {
	return strings.TrimSpace(t.Plain) == "" && strings.TrimSpace(t.HTML) == ""
}

// BuildTopicEventContent constructs an MSC3765 m.room.topic state event content
// from a Rich Text or Markdown draft (including multi-line, formatting, and
// custom :shortcode: emotes from packs).
func BuildTopicEventContent(draft mxrich.Draft, packs ...state.CustomEmojiPack) *event.TopicEventContent {
	draft = draft.Trimmed()
	if draft.IsBlank() {
		return &event.TopicEventContent{Topic: ""}
	}
	rendered := BuildDraftContent(draft, true, packs, nil)
	var reps []extev.Text
	if body := strings.TrimSpace(rendered.FormattedBody); body != "" {
		reps = append(reps, extev.Text{
			MimeType: "text/html",
			Body:     body,
		})
	}
	reps = append(reps, extev.Text{
		MimeType: "text/plain",
		Body:     rendered.Body,
	})
	return &event.TopicEventContent{
		Topic: rendered.Body,
		ExtensibleTopic: &event.ExtensibleTopic{
			Text: reps,
		},
	}
}

// RoomTopicFromInput returns the local RoomTopic preview produced by
// BuildTopicEventContent for draft.
func RoomTopicFromInput(draft mxrich.Draft, packs ...state.CustomEmojiPack) RoomTopic {
	c := BuildTopicEventContent(draft, packs...)
	out := RoomTopic{Plain: c.Topic}
	if c.ExtensibleTopic != nil {
		for _, rep := range c.ExtensibleTopic.Text {
			if rep.MimeType == "text/html" {
				out.HTML = rep.Body
				break
			}
		}
	}
	return out
}

// TopicSubtitle returns plain text suitable for a single-line room subtitle:
// when rich HTML is present, it strips tags so Markdown syntax is not exposed.
func TopicSubtitle(plain, htmlBody string) string {
	if strings.TrimSpace(htmlBody) != "" {
		if stripped := PlainHTMLText(htmlBody); stripped != "" {
			return stripped
		}
	}
	return strings.TrimSpace(plain)
}

// mautrix's HTMLToText inserts Markdown around inline formatting.
func PlainHTMLText(body string) string {
	var text strings.Builder
	tokens := html.NewTokenizer(strings.NewReader(body))
	for {
		switch tokens.Next() {
		case html.ErrorToken:
			return strings.TrimSpace(text.String())
		case html.TextToken:
			text.Write(tokens.Text())
		case html.StartTagToken, html.SelfClosingTagToken:
			tag, _ := tokens.TagName()
			if string(tag) == "br" {
				text.WriteByte('\n')
			}
		case html.EndTagToken:
			tag, _ := tokens.TagName()
			switch string(tag) {
			case "p", "div", "li", "pre", "blockquote":
				text.WriteByte('\n')
			}
		}
	}
}
