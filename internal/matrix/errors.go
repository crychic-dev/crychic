// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"errors"
	"fmt"

	"maunium.net/go/mautrix"

	"crychic/internal/clienterr"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/msc"
)

var ErrUserLimitExceeded = mautrix.RespError{ErrCode: msc.UserLimitExceeded.ReadForm()}

// Sentinel errors for common client-side failures that the UI localizes.
var (
	ErrGuestAccessForbidden   = errors.New("guest accounts cannot perform this action")
	ErrServiceStopped         = errors.New("account service stopped")
	ErrCryptoStoreUnavailable = clienterr.ErrCryptoStoreUnavailable
)

// IsForbidden reports whether err is a Matrix M_FORBIDDEN error.
func IsForbidden(err error) bool {
	return errors.Is(err, mautrix.MForbidden)
}

// UserLimitError represents an M_USER_LIMIT_EXCEEDED error with structured details.
type UserLimitError struct {
	InfoURI    string
	CanUpgrade bool
}

func (e UserLimitError) Error() string { return ErrUserLimitExceeded.Error() }

func (e UserLimitError) Unwrap() error { return ErrUserLimitExceeded }

func UserLimitDetails(err error) mxmodel.UserLimit {
	var limitErr UserLimitError
	if errors.As(err, &limitErr) {
		return mxmodel.UserLimit{InfoURI: limitErr.InfoURI, CanUpgrade: limitErr.CanUpgrade}
	}
	var resp mautrix.RespError
	var ptr *mautrix.RespError
	if errors.As(err, &ptr) && ptr != nil {
		resp = *ptr
	} else if !errors.As(err, &resp) {
		return mxmodel.UserLimit{}
	}
	if resp.ErrCode != ErrUserLimitExceeded.ErrCode {
		return mxmodel.UserLimit{}
	}
	uri, _ := resp.ExtraData["info_uri"].(string)
	upgrade, _ := resp.ExtraData["can_upgrade"].(bool)
	return mxmodel.UserLimit{InfoURI: uri, CanUpgrade: upgrade}
}

func IsGuestAccessForbidden(err error) bool {
	var he mautrix.HTTPError
	return errors.Is(err, ErrGuestAccessForbidden) || errors.Is(err, clienterr.MGuestAccessForbidden) || errors.As(err, &he) && he.RespError != nil && he.RespError.ErrCode == clienterr.MGuestAccessForbidden.ErrCode
}

func classifyGuestError(err error) error {
	if IsGuestAccessForbidden(err) {
		return fmt.Errorf("%w: %w", ErrGuestAccessForbidden, err)
	}
	return err
}
