// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package identity

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"crychic/internal/matrix/uia"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxerr"
	"crychic/internal/matrix/mxmodel"
)

// Spec error codes mautrix does not name.
const (
	errCodeThreePIDInUse        = "M_THREEPID_IN_USE"
	errCodeThreePIDDenied       = "M_THREEPID_DENIED"
	errCodeThreePIDNotSupported = "M_THREEPID_MEDIUM_NOT_SUPPORTED"
	errCodeThreePIDAuthFailed   = "M_THREEPID_AUTH_FAILED"
)

// unknownRegionForInternational is libphonenumber's region for a number
// whose country code it reads from the number itself.
const unknownRegionForInternational = "ZZ"

// ThreePIDs lists the email addresses and phone numbers on the account.
func (s *Client) ThreePIDs(ctx context.Context) ([]mxmodel.ThreePID, error) {
	hc := s.client()
	if hc == nil || hc.Client == nil {
		return nil, mxerr.ErrClientUnavailable
	}
	return threePIDs(ctx, hc.Client)
}

func threePIDs(ctx context.Context, cli *mautrix.Client) ([]mxmodel.ThreePID, error) {
	var resp struct {
		ThreePIDs []mxmodel.ThreePID `json:"threepids"`
	}
	if _, err := cli.MakeRequest(ctx, http.MethodGet, cli.BuildClientURL("v3", "account", "3pid"), nil, &resp); err != nil {
		return nil, err
	}
	out := make([]mxmodel.ThreePID, 0, len(resp.ThreePIDs))
	for _, p := range resp.ThreePIDs {
		if p.Medium == mxmodel.ThreePIDEmail || p.Medium == mxmodel.ThreePIDPhone {
			out = append(out, p)
		}
	}
	return out, nil
}

// RequestEmailValidation has the server mail a confirmation link to email.
func (s *Client) RequestEmailValidation(ctx context.Context, email string) (*mxmodel.ThreePIDValidation, error) {
	hc := s.client()
	if hc == nil || hc.Client == nil {
		return nil, mxerr.ErrClientUnavailable
	}
	return requestEmailValidation(ctx, hc.Client, email)
}

func requestEmailValidation(ctx context.Context, cli *mautrix.Client, email string) (*mxmodel.ThreePIDValidation, error) {
	return requestThreePIDValidation(ctx, cli, "email", func(secret string) any {
		return map[string]any{"client_secret": secret, "email": strings.TrimSpace(email), "send_attempt": 1}
	})
}

// RequestPhoneValidation has the server text a code to phone, an
// international number starting with "+".
func (s *Client) RequestPhoneValidation(ctx context.Context, phone string) (*mxmodel.ThreePIDValidation, error) {
	hc := s.client()
	if hc == nil || hc.Client == nil {
		return nil, mxerr.ErrClientUnavailable
	}
	return requestPhoneValidation(ctx, hc.Client, phone)
}

func requestPhoneValidation(ctx context.Context, cli *mautrix.Client, phone string) (*mxmodel.ThreePIDValidation, error) {
	phone = strings.TrimSpace(phone)
	if !strings.HasPrefix(phone, "+") {
		return nil, mxmodel.ErrThreePIDPhoneFormat
	}
	return requestThreePIDValidation(ctx, cli, "msisdn", func(secret string) any {
		// The country is where phone_number would be dialled from. A
		// number in international format needs none.
		return map[string]any{"client_secret": secret, "country": unknownRegionForInternational, "phone_number": phone, "send_attempt": 1}
	})
}

func requestThreePIDValidation(ctx context.Context, cli *mautrix.Client, medium string, body func(secret string) any) (*mxmodel.ThreePIDValidation, error) {
	secret := rand.Text()
	var resp struct {
		SID       string `json:"sid"`
		SubmitURL string `json:"submit_url"`
	}
	if _, err := cli.MakeRequest(ctx, http.MethodPost, cli.BuildClientURL("v3", "account", "3pid", medium, "requestToken"), body(secret), &resp); err != nil {
		return nil, ThreePIDError(err)
	}
	return &mxmodel.ThreePIDValidation{ClientSecret: secret, SID: resp.SID, SubmitURL: resp.SubmitURL}, nil
}

// SubmitPhoneCode confirms a phone number with the code texted to it.
func (s *Client) SubmitPhoneCode(ctx context.Context, v *mxmodel.ThreePIDValidation, code string) error {
	hc := s.client()
	if hc == nil || hc.Client == nil {
		return mxerr.ErrClientUnavailable
	}
	return submitPhoneCode(ctx, hc.Client.Client, v, code)
}

func submitPhoneCode(ctx context.Context, hc *http.Client, v *mxmodel.ThreePIDValidation, code string) error {
	u, err := url.Parse(v.SubmitURL)
	if err != nil || v.SubmitURL == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return mxmodel.ErrThreePIDUnsupported
	}
	payload, err := json.Marshal(map[string]string{"client_secret": v.ClientSecret, "sid": v.SID, "token": strings.TrimSpace(code)})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	if resp == nil {
		return errors.New("submitting the code failed: empty response")
	}
	defer resp.Body.Close()
	var out struct {
		Success bool   `json:"success"`
		ErrCode string `json:"errcode"`
		Err     string `json:"error"`
	}
	_ = json.UnmarshalRead(resp.Body, &out)
	switch {
	case resp.StatusCode == http.StatusOK && out.Success:
		return nil
	case resp.StatusCode == http.StatusOK, out.ErrCode == errCodeThreePIDAuthFailed:
		return mxmodel.ErrThreePIDCodeInvalid
	case out.Err != "":
		return fmt.Errorf("%s: %s", out.ErrCode, out.Err)
	default:
		return fmt.Errorf("submitting the code failed: %s", resp.Status)
	}
}

// AddThreePID binds a confirmed address to the account. Without auth, or
// when auth is not enough, it returns a *uia.RequiredError; an address that
// is not confirmed yet returns ErrThreePIDNotValidated.
func (s *Client) AddThreePID(ctx context.Context, v *mxmodel.ThreePIDValidation, auth *uia.Auth) error {
	hc := s.client()
	if hc == nil || hc.Client == nil || hc.Account == nil {
		return mxerr.ErrClientUnavailable
	}
	return addThreePID(ctx, hc.Client, hc.Account.UserID, v, auth)
}

func addThreePID(ctx context.Context, cli *mautrix.Client, userID id.UserID, v *mxmodel.ThreePIDValidation, auth *uia.Auth) error {
	err := uia.Request(ctx, cli, userID, cli.BuildClientURL("v3", "account", "3pid", "add"), auth, func(authData any) any {
		body := map[string]any{"client_secret": v.ClientSecret, "sid": v.SID}
		if authData != nil {
			body["auth"] = authData
		}
		return body
	}, nil)
	return ThreePIDError(err)
}

// DeleteThreePID removes an address from the account.
func (s *Client) DeleteThreePID(ctx context.Context, p mxmodel.ThreePID) error {
	hc := s.client()
	if hc == nil || hc.Client == nil {
		return mxerr.ErrClientUnavailable
	}
	return deleteThreePID(ctx, hc.Client, p)
}

func deleteThreePID(ctx context.Context, cli *mautrix.Client, p mxmodel.ThreePID) error {
	body := map[string]string{"medium": string(p.Medium), "address": p.Address}
	_, err := cli.MakeRequest(ctx, http.MethodPost, cli.BuildClientURL("v3", "account", "3pid", "delete"), body, nil)
	return err
}

// ThreePIDError maps the spec's third-party identifier errors.
func ThreePIDError(err error) error {
	var httpErr mautrix.HTTPError
	if !errors.As(err, &httpErr) || httpErr.RespError == nil {
		return err
	}
	switch httpErr.RespError.ErrCode {
	case errCodeThreePIDInUse:
		return mxmodel.ErrThreePIDInUse
	case errCodeThreePIDDenied:
		return mxmodel.ErrThreePIDDenied
	case errCodeThreePIDNotSupported:
		return mxmodel.ErrThreePIDUnsupported
	case errCodeThreePIDAuthFailed, "M_SESSION_NOT_VALIDATED", "M_SESSION_EXPIRED":
		return mxmodel.ErrThreePIDNotValidated
	}
	return err
}
