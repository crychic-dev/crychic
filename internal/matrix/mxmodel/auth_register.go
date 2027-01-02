// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"sort"
	"strings"

	"maunium.net/go/mautrix"
)

const (
	// AuthTypeRegistrationToken is the Matrix v1.2 registration token UIAA stage.
	AuthTypeRegistrationToken mautrix.AuthType = "m.login.registration_token"
	// AuthTypeTerms is the Matrix terms-of-service UIAA stage.
	AuthTypeTerms mautrix.AuthType = "m.login.terms"
)

// RegisterPolicyDoc is one localized title and URL for a homeserver policy.
type RegisterPolicyDoc struct {
	Name string
	URL  string
}

// RegisterPolicy is one policy entry advertised by the m.login.terms stage.
type RegisterPolicy struct {
	ID      string
	Version string
	// Docs maps lowercased BCP 47 language tags to localized policy documents.
	Docs map[string]RegisterPolicyDoc
}

// DocFor selects the best localized document for lang, falling back to its
// base language subtag, English ("en"), and then the first available entry.
func (p RegisterPolicy) DocFor(lang string) RegisterPolicyDoc {
	if len(p.Docs) == 0 {
		return RegisterPolicyDoc{}
	}
	norm := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(lang, "_", "-")))
	if norm != "" {
		if doc, ok := p.Docs[norm]; ok {
			return doc
		}
		if base, _, ok := strings.Cut(norm, "-"); ok {
			if doc, ok := p.Docs[base]; ok {
				return doc
			}
		}
	}
	if doc, ok := p.Docs["en"]; ok {
		return doc
	}
	keys := make([]string, 0, len(p.Docs))
	for k := range p.Docs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return p.Docs[keys[0]]
}

// RegisterRequest holds the credentials and optional UIAA answer for a
// /_matrix/client/v3/register attempt.
type RegisterRequest struct {
	HomeserverURL string
	Username      string
	Password      string
	Auth          *RegisterUIAuth
}

// RegisterUIAuth answers one UIAA stage during account registration.
type RegisterUIAuth struct {
	Session string
	Stage   mautrix.AuthType
	// Token is required when Stage is AuthTypeRegistrationToken.
	Token string
}

// RegisterUIARequiredError means the homeserver requires another UIAA stage
// before creating the account.
type RegisterUIARequiredError struct {
	Session     string
	NextStage   mautrix.AuthType
	Completed   []mautrix.AuthType
	StageIndex  int
	StageCount  int
	Policies    []RegisterPolicy
	FallbackURL string
	Rejected    bool
	ErrorCode   string
	ErrorMsg    string
}

func (e *RegisterUIARequiredError) Error() string {
	if e != nil && e.ErrorMsg != "" {
		return e.ErrorMsg
	}
	return "registration authentication required"
}

// NeedsBrowser reports whether NextStage is completed via the homeserver's
// web fallback page rather than a native UI step.
func (e *RegisterUIARequiredError) NeedsBrowser() bool {
	if e == nil {
		return false
	}
	return e.NextStage != mautrix.AuthTypeDummy &&
		e.NextStage != AuthTypeRegistrationToken &&
		e.NextStage != AuthTypeTerms
}

// Answer returns the UIAA payload that completes NextStage.
func (e *RegisterUIARequiredError) Answer(token string) *RegisterUIAuth {
	if e == nil {
		return nil
	}
	return &RegisterUIAuth{
		Session: e.Session,
		Stage:   e.NextStage,
		Token:   token,
	}
}
