// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package trust

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"fmt"

	"maunium.net/go/mautrix/id"

	"crychic/internal/hicli"
	"crychic/internal/matrix/mxerr"
	"crychic/internal/matrix/mxmodel"
)

func nfcSelfUserID(cli *hicli.HiClient) id.UserID {
	if cli == nil {
		return ""
	}
	if cli.Account != nil && cli.Account.UserID != "" {
		return cli.Account.UserID
	}
	if cli.Client != nil {
		return cli.Client.UserID
	}
	return ""
}

// NFCLocalIdentity builds the local identity card for NFC sharing and verification.
// If cross-signing is not yet set up on this account, MasterKey is left zeroed so
// the tap can still share the user's identity and start a direct chat.
func (s *Trust) NFCLocalIdentity(ctx context.Context) (mxmodel.NFCLocalCard, error) {
	cli := s.client()
	selfID := nfcSelfUserID(cli)
	if cli == nil || selfID == "" || cli.Crypto == nil {
		return mxmodel.NFCLocalCard{}, mxerr.ErrNotLoggedIn
	}
	mach := cli.Crypto
	own := mach.OwnIdentity()
	if own == nil || own.SigningKey == "" {
		return mxmodel.NFCLocalCard{}, mxerr.ErrNotLoggedIn
	}
	devKeyBytes, err := base64.RawStdEncoding.DecodeString(string(own.SigningKey))
	if err != nil || len(devKeyBytes) != ed25519.PublicKeySize {
		return mxmodel.NFCLocalCard{}, fmt.Errorf("nfc: decode own device signing key: %w", err)
	}
	var card mxmodel.NFCLocalCard
	card.UserID = selfID
	card.DeviceID = own.DeviceID
	copy(card.DeviceKey[:], devKeyBytes)

	if pubkeys, err := cli.OwnCrossSigningPublicKeys(ctx); err == nil && pubkeys != nil && pubkeys.MasterKey != "" {
		if raw, err := base64.RawStdEncoding.DecodeString(string(pubkeys.MasterKey)); err == nil && len(raw) == ed25519.PublicKeySize {
			copy(card.MasterKey[:], raw)
		}
	}

	acct := mach.GetAccount()
	if acct == nil || acct.Internal == nil {
		return mxmodel.NFCLocalCard{}, mxerr.ErrNotLoggedIn
	}
	card.Sign = func(msg []byte) ([]byte, error) {
		sigB64, err := acct.Internal.Sign(msg)
		if err != nil {
			return nil, err
		}
		sig, err := base64.RawStdEncoding.DecodeString(string(sigB64))
		if err != nil {
			return nil, fmt.Errorf("nfc: decode device signature: %w", err)
		}
		return sig, nil
	}
	return card, nil
}

// VerifyUserByNFC checks that the keys proven over NFC match the peer's
// homeserver keys and cross-signing chain, then signs the peer's master key
// with this account's user-signing key.
func (s *Trust) VerifyUserByNFC(ctx context.Context, peerUserID id.UserID, peerDeviceID id.DeviceID, peerDeviceKey, peerMasterKey [ed25519.PublicKeySize]byte) error {
	cli := s.client()
	selfID := nfcSelfUserID(cli)
	if cli == nil || selfID == "" || cli.Crypto == nil || cli.Crypto.CryptoStore == nil {
		return mxerr.ErrNotLoggedIn
	}
	if peerUserID == "" || peerUserID == selfID {
		return mxmodel.ErrNFCSelfTap
	}
	mach := cli.Crypto
	csKeys := mach.GetCrossSigningKeys()
	if !cli.VerificationState.IsVerified || csKeys == nil || csKeys.UserSigningKey == nil {
		return mxmodel.ErrVerifyOwnDeviceFirst
	}
	var zeroKey [ed25519.PublicKeySize]byte
	if peerMasterKey == zeroKey {
		return mxmodel.ErrVerifyNoIdentity
	}

	expectedDeviceKey := id.Ed25519(base64.RawStdEncoding.EncodeToString(peerDeviceKey[:]))
	expectedMasterKey := id.Ed25519(base64.RawStdEncoding.EncodeToString(peerMasterKey[:]))

	if _, err := mach.FetchKeys(ctx, []id.UserID{peerUserID}, true); err != nil {
		return err
	}

	dev, err := mach.CryptoStore.GetDevice(ctx, peerUserID, peerDeviceID)
	if err != nil {
		return err
	}
	if dev == nil || dev.SigningKey != expectedDeviceKey {
		return mxmodel.ErrNFCKeyMismatch
	}

	keys, err := mach.CryptoStore.GetCrossSigningKeys(ctx, peerUserID)
	if err != nil {
		return err
	}
	master := keys[id.XSUsageMaster].Key
	if master == "" {
		return mxmodel.ErrVerifyNoIdentity
	}
	if master != expectedMasterKey {
		return mxmodel.ErrNFCKeyMismatch
	}
	ssk := keys[id.XSUsageSelfSigning].Key
	if ssk == "" {
		return mxmodel.ErrNFCPeerDeviceUnverified
	}
	sskOK, err := mach.CryptoStore.IsKeySignedBy(ctx, peerUserID, ssk, peerUserID, master)
	if err != nil {
		return err
	}
	devOK, err := mach.CryptoStore.IsKeySignedBy(ctx, peerUserID, dev.SigningKey, peerUserID, ssk)
	if err != nil {
		return err
	}
	if !sskOK || !devOK {
		return mxmodel.ErrNFCPeerDeviceUnverified
	}

	if err := mach.SignUser(ctx, peerUserID, master); err != nil {
		return err
	}
	if err := cli.AcceptUserIdentity(ctx, peerUserID); err != nil {
		s.log.Warn().Err(err).Stringer("user_id", peerUserID).Msg("Failed to reset TOFU after NFC verification")
	}
	return nil
}
