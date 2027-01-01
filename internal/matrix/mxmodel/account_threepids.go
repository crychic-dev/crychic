// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"errors"
)

// ThreePIDMedium is the kind of a third-party identifier on the account.
type ThreePIDMedium string

const (
	ThreePIDEmail ThreePIDMedium = "email"
	// ThreePIDPhone addresses are MSISDNs: the international number
	// without its leading "+".
	ThreePIDPhone ThreePIDMedium = "msisdn"
)

// ThreePID is an email address or phone number bound to the account.
type ThreePID struct {
	Medium  ThreePIDMedium `json:"medium"`
	Address string         `json:"address"`
}

// Errors the server returns while adding a third-party identifier.
var (
	ErrThreePIDInUse        = errors.New("this address is already in use")
	ErrThreePIDDenied       = errors.New("this server does not allow this address")
	ErrThreePIDUnsupported  = errors.New("this server does not support adding this kind of address")
	ErrThreePIDNotValidated = errors.New("the address has not been confirmed yet")
	ErrThreePIDCodeInvalid  = errors.New("the code is not correct")
	ErrThreePIDPhoneFormat  = errors.New("enter the phone number with its country code, starting with +")
)

// ThreePIDValidation is a confirmation the server started for a new
// address. The user confirms an email by its link and a phone number by its
// code, after which AddThreePID binds the address.
type ThreePIDValidation struct {
	ClientSecret string
	SID          string
	// SubmitURL takes the code sent to a phone number. It may be on another
	// server, so it never receives the access token.
	SubmitURL string
}
