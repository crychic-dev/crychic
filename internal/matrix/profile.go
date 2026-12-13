// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"slices"
	"strings"

	"golang.org/x/net/html"
	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/id"
)

// ProfileField identifies a global profile property, not a room member attribute.
type ProfileField string

const (
	ProfileBanner   ProfileField = "chat.commet.profile_banner"
	ProfilePronouns ProfileField = "io.fsky.nyx.pronouns"
	ProfileBio      ProfileField = "gay.fomx.biography"
	ProfileStatus   ProfileField = "chat.commet.profile_status"
	legacySableBio  ProfileField = "moe.sable.app.bio"
	legacyCommetBio ProfileField = "chat.commet.profile_bio"
)

type PronounSet struct {
	Summary           string `json:"summary"`
	Language          string `json:"language,omitempty"`
	GrammaticalGender string `json:"grammatical_gender,omitempty"`
}

// UserProfile contains global profile data; Loaded distinguishes an empty response from an unread profile.
type UserProfile struct {
	Loaded      bool
	DisplayName string
	Avatar      id.ContentURIString
	TimeZone    string
	Banner      id.ContentURIString
	Pronouns    []PronounSet
	Bio         string
	Status      string
	bioKeys     []ProfileField // Legacy clients may publish the same biography under several keys.
}

// Equal compares detached snapshots, treating absent and empty lists alike.
func (p *UserProfile) Equal(q *UserProfile) bool {
	if p == q {
		return true
	}
	return p != nil && q != nil && p.Loaded == q.Loaded &&
		p.DisplayName == q.DisplayName && p.Avatar == q.Avatar && p.TimeZone == q.TimeZone &&
		p.Banner == q.Banner && p.Bio == q.Bio && p.Status == q.Status &&
		slices.Equal(p.Pronouns, q.Pronouns) && slices.Equal(p.bioKeys, q.bioKeys)
}

func (p UserProfile) clone() UserProfile {
	p.Pronouns = slices.Clone(p.Pronouns)
	p.bioKeys = slices.Clone(p.bioKeys)
	return p
}

func profileString(v any) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

func parseUserProfile(resp *mautrix.RespUserProfile) UserProfile {
	if resp == nil {
		return UserProfile{}
	}
	extra := resp.Extra
	p := UserProfile{Loaded: true, DisplayName: resp.DisplayName, TimeZone: extractTimeZoneFromProfile(resp), Status: profileString(extra[string(ProfileStatus)])}
	if id.ValidateServerName(resp.AvatarURL.Homeserver) && id.IsValidMediaID(resp.AvatarURL.FileID) {
		p.Avatar = resp.AvatarURL.CUString()
	}
	if uri, err := id.ParseContentURI(profileString(extra[string(ProfileBanner)])); err == nil && id.ValidateServerName(uri.Homeserver) && id.IsValidMediaID(uri.FileID) {
		p.Banner = uri.CUString()
	}
	sets, _ := extra[string(ProfilePronouns)].([]any)
	for _, item := range sets {
		set, _ := item.(map[string]any)
		if summary := profileString(set["summary"]); summary != "" {
			p.Pronouns = append(p.Pronouns, PronounSet{Summary: summary, Language: profileString(set["language"]), GrammaticalGender: profileString(set["grammatical_gender"])})
		}
	}
	for _, key := range [...]ProfileField{ProfileBio, legacySableBio, legacyCommetBio} {
		if value, ok := extra[string(key)]; ok {
			p.bioKeys = append(p.bioKeys, key)
			if p.Bio == "" {
				p.Bio = profileBiography(key, value)
			}
		}
	}
	return p
}

func biographyBody(s string) string {
	if strings.TrimSpace(s) == "" {
		return ""
	}
	return s
}

func profileBiography(key ProfileField, value any) string {
	obj, _ := value.(map[string]any)
	if key != ProfileBio {
		if body := profileString(obj["body"]); body != "" {
			return body
		}
		raw := profileString(value)
		if raw == "" {
			raw = profileString(obj["formatted_body"])
		}
		return biographyText(raw)
	}
	// MSC4440 uses extensible text. Prefer an explicit plain representation even when HTML is listed first.
	parts, _ := obj["m.text"].([]any)
	var html string
	for _, item := range parts {
		part, _ := item.(map[string]any)
		body, _ := part["body"].(string)
		if biographyBody(body) == "" {
			continue
		}
		switch profileString(part["mimetype"]) {
		case "", "text/plain":
			return body
		case "text/html":
			if html == "" {
				html = body
			}
		}
	}
	return biographyText(html)
}

// biographyText extracts visible text without following links or loading embedded media.
func biographyText(raw string) string {
	z := html.NewTokenizer(strings.NewReader(raw))
	var out strings.Builder
	var hidden string
	var paragraph bool
	for {
		switch z.Next() {
		case html.ErrorToken:
			return strings.TrimSpace(out.String())
		case html.StartTagToken, html.SelfClosingTagToken:
			tag, _ := z.TagName()
			switch string(tag) {
			case "script", "style":
				hidden = string(tag)
			case "br":
				if hidden == "" {
					out.WriteByte('\n')
					paragraph = false
				}
			case "p", "div", "li":
				paragraph = true
			}
		case html.EndTagToken:
			tag, _ := z.TagName()
			if string(tag) == hidden {
				hidden = ""
			}
			switch string(tag) {
			case "p", "div", "li":
				paragraph = true
			}
		case html.TextToken:
			if hidden != "" {
				continue
			}
			if paragraph && out.Len() > 0 && !strings.HasSuffix(out.String(), "\n") {
				out.WriteByte('\n')
			}
			paragraph = false
			out.Write(z.Text())
		}
	}
}
