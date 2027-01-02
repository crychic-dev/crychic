// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"slices"
	"testing"

	"crychic/internal/backend"
)

func TestAccountManagerSubscribe(t *testing.T) {
	t.Parallel()
	m := &AccountManager{}
	var got []string
	record := func(name string) func(backend.Event) {
		return func(e backend.Event) { got = append(got, name+":"+e.(backend.AccountChanged).AccountID) }
	}
	stopFirst := m.Subscribe(record("first"))
	var stopSelf func()
	stopSelf = m.Subscribe(func(backend.Event) {
		got = append(got, "once")
		stopSelf()
	})
	m.Subscribe(record("last"))
	m.emit(backend.AccountChanged{AccountID: "a"})
	stopFirst()
	stopFirst()
	m.emit(backend.AccountChanged{AccountID: "b"})
	if want := []string{"first:a", "once", "last:a", "last:b"}; !slices.Equal(got, want) {
		t.Fatalf("events = %q, want %q", got, want)
	}
}
