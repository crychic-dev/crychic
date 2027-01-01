// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"crypto/ed25519"
	"errors"

	"maunium.net/go/mautrix/id"
)

var (
	// ErrNFCSelfTap reports that the tapped phone is signed in to the same Matrix account.
	ErrNFCSelfTap = errors.New("nfc: tapped device belongs to the same account")
	// ErrNFCKeyMismatch reports that the keys proven over NFC do not match the homeserver's keys.
	ErrNFCKeyMismatch = errors.New("nfc: peer keys do not match homeserver")
	// ErrNFCPeerDeviceUnverified reports that the tapped peer device is not cross-signed by its master key.
	ErrNFCPeerDeviceUnverified = errors.New("nfc: peer device is not cross-signed")
)

// NFCLocalCard holds the local Matrix identity and Ed25519 signing callback for
// an offline ISO-DEP NFC exchange.
type NFCLocalCard struct {
	UserID    id.UserID
	DeviceID  id.DeviceID
	MasterKey [ed25519.PublicKeySize]byte
	DeviceKey [ed25519.PublicKeySize]byte
	Sign      func(msg []byte) ([]byte, error)
}
