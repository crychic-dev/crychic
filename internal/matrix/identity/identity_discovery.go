// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"slices"
	"strings"

	"golang.org/x/text/cases"
	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxerr"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
)

func CanonicalizeThreePID(medium mxmodel.ThreePIDMedium, address string) (string, bool) {
	switch medium {
	case mxmodel.ThreePIDEmail:
		if addr, ok := mxmodel.NormalizeEmailAddress(address); ok {
			return cases.Fold().String(addr), true
		}
	case mxmodel.ThreePIDPhone:
		digits := strings.TrimPrefix(strings.TrimSpace(address), "+")
		for _, d := range digits {
			if d < '0' || d > '9' {
				return "", false
			}
		}
		return digits, digits != ""
	}
	return "", false
}

func HashThreePID(medium mxmodel.ThreePIDMedium, canonicalAddr, pepper string) string {
	sum := sha256.Sum256([]byte(canonicalAddr + " " + string(medium) + " " + pepper))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

type identityHashDetailsCache struct{ baseURL, pepper string }

func (s *Client) identityHashPepper(ctx context.Context, baseURL, locale string) (string, error) {
	s.mu.Lock()
	cached := s.hash
	s.mu.Unlock()
	if cached != nil && cached.baseURL == baseURL {
		return cached.pepper, nil
	}
	var resp struct {
		LookupPepper string   `json:"lookup_pepper"`
		Algorithms   []string `json:"algorithms"`
	}
	err := s.withIdentityAuth(ctx, baseURL, locale, func(token string) error {
		return s.identityRequest(ctx, http.MethodGet, baseURL, "/hash_details", token, nil, &resp)
	})
	if err != nil {
		return "", err
	}
	if resp.LookupPepper == "" || !slices.Contains(resp.Algorithms, "sha256") {
		return "", mxmodel.ErrIdentityServerUnavailable
	}
	s.mu.Lock()
	s.hash = &identityHashDetailsCache{baseURL: baseURL, pepper: resp.LookupPepper}
	s.mu.Unlock()
	return resp.LookupPepper, nil
}

func (s *Client) LookupThreePIDs(ctx context.Context, items []mxmodel.ThreePID, locale string) (map[mxmodel.ThreePID]id.UserID, error) {
	out := make(map[mxmodel.ThreePID]id.UserID)
	if len(items) == 0 {
		return out, nil
	}
	baseURL, _, _, err := s.Ready(ctx, locale)
	if err != nil {
		return nil, err
	}
	for attempt := 0; attempt < 2; attempt++ {
		pepper, err := s.identityHashPepper(ctx, baseURL, locale)
		if err != nil {
			return nil, err
		}
		originals := make(map[string][]mxmodel.ThreePID)
		var addresses []string
		for _, p := range items {
			addr, ok := CanonicalizeThreePID(p.Medium, p.Address)
			if !ok {
				continue
			}
			hash := HashThreePID(p.Medium, addr, pepper)
			if len(originals[hash]) == 0 {
				addresses = append(addresses, hash)
			}
			originals[hash] = append(originals[hash], p)
		}
		if len(addresses) == 0 {
			return out, nil
		}
		body := map[string]any{"algorithm": "sha256", "pepper": pepper, "addresses": addresses}
		var resp struct {
			Mappings map[string]id.UserID `json:"mappings"`
		}
		err = s.withIdentityAuth(ctx, baseURL, locale, func(token string) error {
			return s.identityRequest(ctx, http.MethodPost, baseURL, "/lookup", token, body, &resp)
		})
		var failure *identityHTTPError
		if attempt == 0 && errors.As(err, &failure) && failure.StatusCode == http.StatusBadRequest && failure.ErrCode == "M_INVALID_PEPPER" {
			s.mu.Lock()
			s.hash = nil
			s.mu.Unlock()
			continue
		}
		if err != nil {
			return nil, err
		}
		for hash, uid := range resp.Mappings {
			if uid == "" {
				continue
			}
			for _, p := range originals[hash] {
				out[p] = uid
			}
		}
		break
	}
	return out, nil
}

func (s *Client) LookupThreePID(ctx context.Context, medium mxmodel.ThreePIDMedium, address, locale string) (id.UserID, error) {
	p := mxmodel.ThreePID{Medium: medium, Address: address}
	result, err := s.LookupThreePIDs(ctx, []mxmodel.ThreePID{p}, locale)
	return result[p], err
}

func (s *Client) RequestIdentityEmailValidation(ctx context.Context, email, locale string) (*mxmodel.ThreePIDValidation, error) {
	addr, ok := mxmodel.NormalizeEmailAddress(email)
	if !ok {
		return nil, mxmodel.ErrInvalidEmail
	}
	return s.requestIdentityValidation(ctx, mxmodel.ThreePIDEmail, map[string]any{"email": addr}, locale)
}

func (s *Client) RequestIdentityPhoneValidation(ctx context.Context, phone, locale string) (*mxmodel.ThreePIDValidation, error) {
	phone = strings.TrimSpace(phone)
	if !strings.HasPrefix(phone, "+") {
		return nil, mxmodel.ErrThreePIDPhoneFormat
	}
	return s.requestIdentityValidation(ctx, mxmodel.ThreePIDPhone, map[string]any{"country": unknownRegionForInternational, "phone_number": phone}, locale)
}

func (s *Client) requestIdentityValidation(ctx context.Context, medium mxmodel.ThreePIDMedium, body map[string]any, locale string) (*mxmodel.ThreePIDValidation, error) {
	baseURL, _, _, err := s.Ready(ctx, locale)
	if err != nil {
		return nil, err
	}
	secret := rand.Text()
	body["client_secret"] = secret
	body["send_attempt"] = 1
	var resp struct {
		SID string `json:"sid"`
	}
	err = s.withIdentityAuth(ctx, baseURL, locale, func(token string) error {
		return s.identityRequest(ctx, http.MethodPost, baseURL, "/validate/"+string(medium)+"/requestToken", token, body, &resp)
	})
	if err != nil {
		var failure *identityHTTPError
		if errors.As(err, &failure) && failure.StatusCode == http.StatusBadRequest {
			switch failure.ErrCode {
			case "M_INVALID_EMAIL":
				return nil, mxmodel.ErrInvalidEmail
			case "M_INVALID_ADDRESS":
				return nil, mxmodel.ErrThreePIDPhoneFormat
			}
		}
		return nil, err
	}
	return &mxmodel.ThreePIDValidation{ClientSecret: secret, SID: resp.SID}, nil
}

func (s *Client) SubmitIdentityPhoneCode(ctx context.Context, v *mxmodel.ThreePIDValidation, code, locale string) error {
	if v == nil || v.SID == "" || v.ClientSecret == "" {
		return mxmodel.ErrThreePIDNotValidated
	}
	baseURL, _, _, err := s.Ready(ctx, locale)
	if err != nil {
		return err
	}
	body := map[string]string{"sid": v.SID, "client_secret": v.ClientSecret, "token": strings.TrimSpace(code)}
	var resp struct {
		Success bool `json:"success"`
	}
	err = s.withIdentityAuth(ctx, baseURL, locale, func(token string) error {
		return s.identityRequest(ctx, http.MethodPost, baseURL, "/validate/msisdn/submitToken", token, body, &resp)
	})
	var failure *identityHTTPError
	if errors.As(err, &failure) {
		switch failure.ErrCode {
		case "M_TOKEN_INCORRECT":
			return mxmodel.ErrThreePIDCodeInvalid
		case "M_SESSION_EXPIRED":
			return mxmodel.ErrThreePIDNotValidated
		}
	}
	if err == nil && !resp.Success {
		return mxmodel.ErrThreePIDCodeInvalid
	}
	return err
}

func (s *Client) BindThreePID(ctx context.Context, v *mxmodel.ThreePIDValidation, locale string) error {
	if s.client() == nil || s.client().Client == nil {
		return mxerr.ErrClientUnavailable
	}
	if v == nil || v.SID == "" || v.ClientSecret == "" {
		return mxmodel.ErrThreePIDNotValidated
	}
	_, host, token, err := s.Ready(ctx, locale)
	if err != nil {
		return err
	}
	cli := s.client().Client
	body := map[string]string{"client_secret": v.ClientSecret, "id_server": host, "id_access_token": token, "sid": v.SID}
	_, err = cli.MakeRequest(ctx, http.MethodPost, cli.BuildClientURL("v3", "account", "3pid", "bind"), body, nil)
	return ThreePIDError(err)
}

func (s *Client) UnbindThreePID(ctx context.Context, p mxmodel.ThreePID) error {
	if s.client() == nil || s.client().Client == nil {
		return mxerr.ErrClientUnavailable
	}
	body := map[string]string{"medium": string(p.Medium), "address": p.Address}
	if cfg := s.IdentityServerState(); cfg.Mode == state.IdentityServerConfigured && cfg.BaseURL != "" {
		host, err := IdentityServerHost(cfg.BaseURL)
		if err != nil {
			return err
		}
		body["id_server"] = host
	}
	cli := s.client().Client
	var resp struct {
		Result string `json:"id_server_unbind_result"`
	}
	_, err := cli.MakeRequest(ctx, http.MethodPost, cli.BuildClientURL("v3", "account", "3pid", "unbind"), body, &resp)
	if err != nil {
		return err
	}
	if resp.Result == "no-support" {
		return mxmodel.ErrThreePIDUnbindUnsupported
	}
	return nil
}
