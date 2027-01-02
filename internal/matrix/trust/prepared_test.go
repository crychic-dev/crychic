// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package trust

import (
	"errors"
	"testing"

	"github.com/rs/zerolog"

	"crychic/internal/hicli"
	"crychic/internal/matrix/mxerr"
	"crychic/internal/state"
)

func TestPreparedRecoveryIsForgotten(t *testing.T) {
	t.Parallel()
	s := New(nil, func() *hicli.HiClient { return nil }, state.NewStore(), zerolog.Nop())
	first, err := s.PrepareEncryptionReset()
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.PrepareEncryptionReset()
	if err != nil {
		t.Fatal(err)
	}
	key, err := s.PrepareRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	if first == second || first == key {
		t.Fatal("prepared recovery keys repeat")
	}
	// A failed attempt keeps the secrets, so that the saved key stays valid.
	if err := s.ResetEncryption(t.Context(), first, nil); !errors.Is(err, mxerr.ErrClientUnavailable) {
		t.Fatalf("reset without a client = %v", err)
	}
	if s.prepared.resets[first] == nil {
		t.Fatal("a failed reset dropped its secrets")
	}
	s.DiscardRecovery(first)
	s.DiscardRecovery(key)
	if s.prepared.resets[first] != nil || s.prepared.keys[key] != nil {
		t.Fatal("discarded secrets are still held")
	}
	if s.prepared.resets[second] == nil {
		t.Fatal("discarding one reset dropped another")
	}
}
