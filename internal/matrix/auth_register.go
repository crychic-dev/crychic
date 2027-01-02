// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"

	"crychic/internal/matrix/uia"

	"maunium.net/go/mautrix"

	"crychic/internal/matrix/mxerr"
	"crychic/internal/matrix/mxmodel"
)

const (
	registerProbeTimeout = 5 * time.Second
)

type uiaRegistrationTokenAuth struct {
	mautrix.BaseAuthData
	Token string `json:"token"`
}

func registerAuthData(a *mxmodel.RegisterUIAuth) any {
	if a == nil {
		return nil
	}
	switch a.Stage {
	case mautrix.AuthTypeDummy:
		return mautrix.BaseAuthData{Type: mautrix.AuthTypeDummy, Session: a.Session}
	case mxmodel.AuthTypeRegistrationToken:
		return &uiaRegistrationTokenAuth{
			BaseAuthData: mautrix.BaseAuthData{Type: mxmodel.AuthTypeRegistrationToken, Session: a.Session},
			Token:        strings.TrimSpace(a.Token),
		}
	case mxmodel.AuthTypeTerms:
		return mautrix.BaseAuthData{Type: mxmodel.AuthTypeTerms, Session: a.Session}
	default:
		// Browser fallback stages are recorded on the server session; omit type
		// so servers like Synapse do not reject an empty or unknown auth type.
		// compat(synapse)
		return &uia.SessionAuth{Session: a.Session}
	}
}

func withQueryParam(rawURL, key, value string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set(key, value)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func (s *Service) tempClient(homeserverURL string) (*mautrix.Client, error) {
	parsed, err := url.Parse(strings.TrimSpace(homeserverURL))
	if err != nil {
		return nil, err
	}
	if parsed == nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("invalid homeserver URL")
	}
	cli := &mautrix.Client{
		HomeserverURL: parsed,
		Log:           s.log.With().Str("component", "auth").Logger(),
	}
	if s.client != nil && s.client.Client != nil {
		cli.UserAgent = s.client.Client.UserAgent
		cli.Client = s.client.Client.Client
	} else {
		cli.Client = http.DefaultClient
	}
	return cli, nil
}

// probeRegister checks whether homeserverURL accepts /_matrix/client/v3/register
// without creating an account or logging in.
func (s *Service) probeRegister(ctx context.Context, homeserverURL string) bool {
	cli, err := s.tempClient(homeserverURL)
	if err != nil {
		return false
	}
	return probeRegisterClient(ctx, cli)
}

func probeRegisterClient(ctx context.Context, cli *mautrix.Client) bool {
	_, uia, err := registerPost(ctx, cli, &mautrix.ReqRegister[any]{InhibitLogin: true})
	if err != nil || uia == nil {
		return false
	}
	return hasNonEmptyFlow(uia.Flows)
}

// CheckUsernameAvailable checks whether username is valid and available on homeserverURL.
func (s *Service) CheckUsernameAvailable(ctx context.Context, homeserverURL, username string) error {
	cli, err := s.tempClient(homeserverURL)
	if err != nil {
		return mxmodel.ErrAuthEnterHomeserver
	}
	return checkUsernameAvailable(ctx, cli, username)
}

func checkUsernameAvailable(ctx context.Context, cli *mautrix.Client, username string) error {
	username = strings.TrimSpace(username)
	if username == "" {
		return mxmodel.ErrUsernameInvalid
	}
	_, err := cli.RegisterAvailable(ctx, username)
	return classifyRegisterError(err)
}

// Register creates a new Matrix account via /_matrix/client/v3/register.
// When the homeserver requires user-interactive authentication beyond an
// automatic m.login.dummy stage, Register returns a *RegisterUIARequiredError.
func (s *Service) Register(ctx context.Context, req mxmodel.RegisterRequest) error {
	if s.client == nil {
		return mxerr.ErrClientUnavailable
	}
	homeserverURL := strings.TrimSpace(req.HomeserverURL)
	if homeserverURL == "" {
		return mxmodel.ErrAuthEnterHomeserver
	}
	cli, err := s.tempClient(homeserverURL)
	if err != nil {
		return mxmodel.ErrAuthEnterHomeserver
	}
	resp, err := registerAccount(ctx, cli, s.client.InitialDeviceDisplayName, req)
	if err != nil {
		return err
	}
	if err := s.client.CompleteRegister(s.log.WithContext(ctx), homeserverURL, resp); err != nil {
		return err
	}
	s.log.Info().Bool("logged_in", s.client.IsLoggedIn()).Bool("verified", s.client.VerificationState.IsVerified).Msg("Account registration completed")
	s.finishLogin()
	return nil
}

func registerAccount(ctx context.Context, cli *mautrix.Client, deviceDisplayName string, req mxmodel.RegisterRequest) (*mautrix.RespRegister, error) {
	return registerWithGuestToken(ctx, cli, deviceDisplayName, req, "")
}

func registerWithGuestToken(ctx context.Context, cli *mautrix.Client, deviceDisplayName string, req mxmodel.RegisterRequest, guestToken string) (*mautrix.RespRegister, error) {
	username := strings.TrimSpace(req.Username)
	if username == "" {
		return nil, mxmodel.ErrUsernameInvalid
	}
	if req.Auth != nil && req.Auth.Stage == mxmodel.AuthTypeRegistrationToken && strings.TrimSpace(req.Auth.Token) == "" {
		return nil, mxmodel.ErrRegisterTokenRequired
	}

	curAuth := req.Auth
	triedAutoDummy := false
	for {
		body := &mautrix.ReqRegister[any]{
			Username:                 username,
			Password:                 req.Password,
			InitialDeviceDisplayName: deviceDisplayName,
			Auth:                     registerAuthData(curAuth),
		}
		kind := ""
		var payload any = body
		if guestToken != "" {
			kind = "user"
			payload = struct {
				*mautrix.ReqRegister[any]
				GuestToken string `json:"guest_access_token"`
			}{body, guestToken}
		}
		resp, uia, err := registerPostKind(ctx, cli, kind, payload)
		if err != nil {
			return nil, classifyRegisterError(err)
		}
		if uia == nil {
			return resp, nil
		}

		need, err := newRegisterUIARequiredError(cli, uia, curAuth)
		if err != nil {
			return nil, err
		}
		if need == nil {
			return nil, mxmodel.ErrRegisterNoSupportedFlow
		}
		// Complete m.login.dummy automatically without prompting the user.
		if need.NextStage == mautrix.AuthTypeDummy && !need.Rejected && !triedAutoDummy {
			triedAutoDummy = true
			curAuth = need.Answer("")
			continue
		}
		return nil, need
	}
}

// registerPost sends POST /_matrix/client/v3/register and parses 401 UIAA
// responses even when errcode is populated (mautrix.Client.Register drops UIAA
// state whenever RespError is non-nil).
func registerPost(ctx context.Context, cli *mautrix.Client, req *mautrix.ReqRegister[any]) (*mautrix.RespRegister, *mautrix.RespUserInteractive, error) {
	return registerPostKind(ctx, cli, "", req)
}

func registerPostKind(ctx context.Context, cli *mautrix.Client, kind string, req any) (*mautrix.RespRegister, *mautrix.RespUserInteractive, error) {
	endpoint := cli.BuildClientURL("v3", "register")
	if kind != "" {
		endpoint += "?kind=" + kind
	}
	var resp mautrix.RespRegister
	content, err := cli.MakeFullRequest(ctx, mautrix.FullRequest{
		Method:           http.MethodPost,
		URL:              endpoint,
		RequestJSON:      req,
		ResponseJSON:     &resp,
		SensitiveContent: true,
	})
	if err == nil {
		return &resp, nil, nil
	}
	var httpErr mautrix.HTTPError
	if errors.As(err, &httpErr) && httpErr.IsStatus(http.StatusUnauthorized) {
		var uia mautrix.RespUserInteractive
		if json.Unmarshal(content, &uia) == nil && len(uia.Flows) > 0 {
			return nil, &uia, nil
		}
	}
	return nil, nil, err
}

func classifyRegisterError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, mautrix.MUserInUse):
		return mxmodel.ErrUsernameInUse
	case errors.Is(err, mautrix.MInvalidUsername):
		return mxmodel.ErrUsernameInvalid
	case errors.Is(err, mautrix.MExclusive):
		return mxmodel.ErrUsernameExclusive
	case errors.Is(err, mautrix.MLimitExceeded):
		return mxmodel.ErrRegisterRateLimited
	case errors.Is(err, mautrix.MForbidden), mxerr.IsEndpointUnsupported(err):
		return mxmodel.ErrRegisterUnsupported
	}
	var httpErr mautrix.HTTPError
	if errors.As(err, &httpErr) && httpErr.RespError != nil && httpErr.RespError.ErrCode == errCodeWeakPassword {
		return &uia.WeakPasswordError{Reason: httpErr.RespError.Err}
	}
	return err
}

func hasNonEmptyFlow(flows []mautrix.UIAFlow) bool {
	for _, f := range flows {
		if len(f.Stages) > 0 {
			return true
		}
	}
	return false
}

func newRegisterUIARequiredError(cli *mautrix.Client, uia *mautrix.RespUserInteractive, prevAuth *mxmodel.RegisterUIAuth) (*mxmodel.RegisterUIARequiredError, error) {
	flow, nextStage, stageIndex, ok := selectRegisterFlow(uia.Flows, uia.Completed)
	if !ok {
		return nil, mxmodel.ErrRegisterNoSupportedFlow
	}
	completed := make([]mautrix.AuthType, len(uia.Completed))
	for i, s := range uia.Completed {
		completed[i] = mautrix.AuthType(s)
	}
	rejected := prevAuth != nil && (uia.ErrCode != "" || (prevAuth.Stage == nextStage && !slices.Contains(completed, prevAuth.Stage)))
	out := &mxmodel.RegisterUIARequiredError{
		Session:    uia.Session,
		NextStage:  nextStage,
		Completed:  completed,
		StageIndex: stageIndex,
		StageCount: len(flow.Stages),
		Rejected:   rejected,
		ErrorCode:  uia.ErrCode,
		ErrorMsg:   uia.Error,
	}
	switch nextStage {
	case mxmodel.AuthTypeTerms:
		out.Policies = parseTermsPolicies(uia.Params)
	case mautrix.AuthTypeDummy, mxmodel.AuthTypeRegistrationToken:
	default:
		out.FallbackURL = registerFallbackURL(cli, uia, nextStage)
	}
	return out, nil
}

type registerFlowCandidate struct {
	flow       mautrix.UIAFlow
	nextStage  mautrix.AuthType
	stageIndex int
	tier       int
	preserves  bool
	remaining  int
	order      int
}

// selectRegisterFlow chooses the best registration UIAA flow given the stages
// already completed:
//  1. A flow whose only remaining stage is m.login.dummy.
//  2. A flow whose remaining stages require only open native steps (terms/dummy).
//  3. Otherwise, the server-preferred flow that preserves completed stages with
//     the fewest remaining stages.
func selectRegisterFlow(flows []mautrix.UIAFlow, completed []string) (mautrix.UIAFlow, mautrix.AuthType, int, bool) {
	var best *registerFlowCandidate
	for idx, flow := range flows {
		if len(flow.Stages) == 0 {
			continue
		}
		var remaining []mautrix.AuthType
		nextIdx := -1
		for i, st := range flow.Stages {
			if !slices.Contains(completed, string(st)) {
				if nextIdx == -1 {
					nextIdx = i
				}
				remaining = append(remaining, st)
			}
		}
		if len(remaining) == 0 {
			continue
		}
		preserves := true
		for _, done := range completed {
			if !slices.Contains(flow.Stages, mautrix.AuthType(done)) {
				preserves = false
				break
			}
		}
		tier := 2
		if allStagesIn(remaining, mautrix.AuthTypeDummy) {
			tier = 0
		} else if allStagesIn(remaining, mautrix.AuthTypeDummy, mxmodel.AuthTypeTerms) {
			tier = 1
		}
		c := registerFlowCandidate{
			flow:       flow,
			nextStage:  flow.Stages[nextIdx],
			stageIndex: nextIdx + 1,
			tier:       tier,
			preserves:  preserves,
			remaining:  len(remaining),
			order:      idx,
		}
		if best == nil || registerCandidateBetter(c, *best) {
			copyC := c
			best = &copyC
		}
	}
	if best == nil {
		return mautrix.UIAFlow{}, "", 0, false
	}
	return best.flow, best.nextStage, best.stageIndex, true
}

func registerCandidateBetter(a, b registerFlowCandidate) bool {
	if a.tier != b.tier {
		return a.tier < b.tier
	}
	if a.preserves != b.preserves {
		return a.preserves
	}
	if a.remaining != b.remaining {
		return a.remaining < b.remaining
	}
	return a.order < b.order
}

func allStagesIn(stages []mautrix.AuthType, allowed ...mautrix.AuthType) bool {
	for _, s := range stages {
		if !slices.Contains(allowed, s) {
			return false
		}
	}
	return true
}

func parseTermsPolicies(params map[mautrix.AuthType]any) []mxmodel.RegisterPolicy {
	termsRaw, ok := params[mxmodel.AuthTypeTerms].(map[string]any)
	if !ok {
		return nil
	}
	policiesRaw, ok := termsRaw["policies"].(map[string]any)
	if !ok {
		return nil
	}
	ids := make([]string, 0, len(policiesRaw))
	for id := range policiesRaw {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	var out []mxmodel.RegisterPolicy
	for _, id := range ids {
		entry, ok := policiesRaw[id].(map[string]any)
		if !ok {
			continue
		}
		policy := mxmodel.RegisterPolicy{
			ID:   id,
			Docs: make(map[string]mxmodel.RegisterPolicyDoc),
		}
		if v, ok := entry["version"].(string); ok {
			policy.Version = v
		}
		for key, rawVal := range entry {
			if key == "version" {
				continue
			}
			docMap, ok := rawVal.(map[string]any)
			if !ok {
				continue
			}
			rawURL, _ := docMap["url"].(string)
			if !mxmodel.IsWebURL(rawURL) {
				continue
			}
			name, _ := docMap["name"].(string)
			if name == "" {
				name = id
			}
			langKey := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(key, "_", "-")))
			if langKey == "" {
				continue
			}
			policy.Docs[langKey] = mxmodel.RegisterPolicyDoc{Name: name, URL: rawURL}
		}
		if len(policy.Docs) > 0 {
			out = append(out, policy)
		}
	}
	return out
}

func registerFallbackURL(cli *mautrix.Client, uia *mautrix.RespUserInteractive, stage mautrix.AuthType) string {
	if params, ok := uia.Params[stage].(map[string]any); ok {
		if rawURL, _ := params["url"].(string); mxmodel.IsWebURL(rawURL) {
			return rawURL
		}
	}
	if cli == nil {
		return ""
	}
	return webURLOrEmpty(cli.BuildURLWithQuery(
		mautrix.ClientURLPath{"v3", "auth", stage, "fallback", "web"},
		map[string]string{"session": uia.Session},
	))
}

func (s *Service) RegisterGuest(ctx context.Context, homeserverURL string) error {
	if s.client == nil {
		return mxerr.ErrClientUnavailable
	}
	homeserverURL = strings.TrimSpace(homeserverURL)
	cli, err := s.tempClient(homeserverURL)
	if err != nil {
		return mxmodel.ErrAuthEnterHomeserver
	}
	resp, uia, err := registerPostKind(ctx, cli, "guest", struct{}{})
	var he mautrix.HTTPError
	switch {
	case errors.Is(err, mautrix.MLimitExceeded):
		return mxmodel.ErrRegisterRateLimited
	case uia != nil || mxmodel.IsGuestAccessForbidden(err) || errors.Is(err, mautrix.MForbidden) || errors.Is(err, mautrix.MUnrecognized) || errors.As(err, &he) && (he.IsStatus(http.StatusForbidden) || he.IsStatus(http.StatusNotFound)):
		return mxmodel.ErrGuestRegistrationUnsupported
	case err != nil:
		return err
	}
	if err = s.client.CompleteGuestRegister(s.log.WithContext(ctx), homeserverURL, resp); err != nil {
		return err
	}
	s.finishLogin()
	go s.client.Sync()
	return nil
}

func (s *Service) UpgradeGuest(ctx context.Context, req mxmodel.RegisterRequest) error {
	if !s.IsGuest() {
		return mxmodel.ErrNotGuestAccount
	}
	hs := s.client.Account.HomeserverURL
	if supplied := strings.TrimSpace(req.HomeserverURL); supplied != "" && strings.TrimRight(supplied, "/") != strings.TrimRight(hs, "/") {
		return mxmodel.ErrAuthEnterHomeserver
	}
	cli, err := s.tempClient(hs)
	if err != nil {
		return mxmodel.ErrAuthEnterHomeserver
	}
	localpart, _, err := s.client.Account.UserID.Parse()
	if err != nil || s.client.Client.AccessToken == "" {
		return mxmodel.ErrNotGuestAccount
	}
	req.Username = localpart
	transport := *cli.Client
	transport.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	cli.Client = &transport
	resp, err := registerWithGuestToken(ctx, cli, s.client.InitialDeviceDisplayName, req, s.client.Client.AccessToken)
	if err != nil {
		return classifyGuestError(err)
	}
	if err = s.client.CompleteGuestUpgrade(s.log.WithContext(ctx), resp); err != nil {
		return err
	}
	s.finishLogin()
	return nil
}
