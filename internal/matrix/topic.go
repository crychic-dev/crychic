// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"strings"

	"github.com/tidwall/gjson"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/msc"
)

// ParseRoomTopic decodes an m.room.topic event content JSON object, supporting
// both legacy "topic" and MSC3765 extensible topics ("m.topic" / unstable).
// Per MSC3765 and MSC1767, the first understood mimetype in m.text wins.
func ParseRoomTopic(raw []byte) mxmodel.RoomTopic {
	if len(raw) == 0 {
		return mxmodel.RoomTopic{}
	}
	root := gjson.ParseBytes(raw)
	if !root.IsObject() {
		return mxmodel.RoomTopic{}
	}

	var (
		plain          string
		preferredHTML  string
		sawPreferred   bool
		extensibleOnly bool
	)

	for _, key := range msc.RichRoomTopic.Reads() {
		block := root.Get(gjson.Escape(key))
		if !block.IsObject() {
			continue
		}
		extensibleOnly = true
		var foundTextArray bool
		for _, textKey := range msc.ExtensibleText.Reads() {
			arr := block.Get(gjson.Escape(textKey))
			if !arr.IsArray() {
				continue
			}
			foundTextArray = true
			arr.ForEach(func(_, item gjson.Result) bool {
				if !item.IsObject() {
					return true
				}
				bodyVal := item.Get("body")
				if bodyVal.Type != gjson.String {
					return true
				}
				body := bodyVal.Str
				mime := strings.TrimSpace(strings.ToLower(item.Get("mimetype").Str))
				switch mime {
				case "text/html":
					if !sawPreferred && strings.TrimSpace(body) != "" {
						preferredHTML = strings.TrimSpace(body)
						sawPreferred = true
					}
				case "", "text/plain":
					if !sawPreferred {
						sawPreferred = true
					}
					if plain == "" && strings.TrimSpace(body) != "" {
						plain = strings.TrimSpace(body)
					}
				}
				return true
			})
			break
		}
		if !foundTextArray {
			if shorthand := block.Get(gjson.Escape(msc.PlainText.Unstable)); shorthand.Type == gjson.String {
				plain = strings.TrimSpace(shorthand.Str)
			}
		}
		break
	}

	if plain == "" {
		if legacy := root.Get("topic"); legacy.Type == gjson.String {
			plain = strings.TrimSpace(legacy.Str)
		}
	}
	if plain == "" && preferredHTML != "" {
		plain = mxmodel.PlainHTMLText(preferredHTML)
	}
	_ = extensibleOnly
	return mxmodel.RoomTopic{
		Plain: plain,
		HTML:  preferredHTML,
	}
}
