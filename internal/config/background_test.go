// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"context"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPrivateBackground(t *testing.T) {
	root := t.TempDir()
	store := NewPrefsStore(root, DefaultPreferences())
	pixels := image.NewRGBA(image.Rect(0, 0, 8, 4))
	pixels.SetRGBA(2, 3, color.RGBA{R: 170, A: 255})
	commit, err := store.StageBackground(t.Context(), pixels)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(store.BackgroundPath()); !os.IsNotExist(err) {
		t.Fatal("published without acceptance")
	}
	if err = commit(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(store.BackgroundPath())
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("nonprivate background", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	commit, err = store.StageBackground(ctx, image.NewRGBA(image.Rect(0, 0, 2, 2)))
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	if commit() == nil {
		t.Fatal("published cancelled replacement")
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		entries, err := os.ReadDir(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("staged file survived cancellation")
		}
		time.Sleep(time.Millisecond)
	}
	got, err := store.LoadBackground()
	if err != nil || got.Bounds() != pixels.Bounds() || got.RGBAAt(2, 3) != pixels.RGBAAt(2, 3) {
		t.Fatal("private copy lost", err)
	}
	other := filepath.Join(root, "other.png")
	if err = os.Rename(store.BackgroundPath(), other); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(other, store.BackgroundPath()); err != nil {
		t.Fatal(err)
	}
	if _, err = store.LoadBackground(); err == nil {
		t.Fatal("followed link")
	}
	if _, err = store.StageBackground(t.Context(), image.NewRGBA(image.Rect(0, 0, BackgroundEdge+1, 1))); err == nil {
		t.Fatal("accepted impossible restore dimensions")
	}
}
