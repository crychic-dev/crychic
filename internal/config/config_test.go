// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestResolveDirsLogsBesideCrashReports(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("XDG layout")
	}
	root := t.TempDir()
	t.Setenv("PINGWINK_ROOT", "")
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))

	for _, tc := range []struct{ id, want string }{
		{"moe.ity.pingwink", filepath.Join(root, "state", "moe.ity.pingwink")},
		{"", filepath.Join(root, "state", "pingwink")},
	} {
		dirs, err := ResolveDirs(tc.id)
		if err != nil {
			t.Fatalf("ResolveDirs(%q): %v", tc.id, err)
		}
		if dirs.Logs != tc.want {
			t.Fatalf("ResolveDirs(%q).Logs = %q, want %q", tc.id, dirs.Logs, tc.want)
		}
		if _, err := os.Stat(dirs.Logs); err != nil {
			t.Fatalf("logs dir not created: %v", err)
		}
	}
}

func TestForkStorageIsIndependent(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("XDG layout")
	}
	root := t.TempDir()
	t.Setenv("PINGWINK_ROOT", "")
	t.Setenv("CRYCHIC_ROOT", filepath.Join(root, "other"))
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME"} {
		t.Setenv(key, filepath.Join(root, key))
	}
	dirs, err := ResolveDirs("moe.ity.pingwink")
	if err != nil {
		t.Fatal(err)
	}
	for key, got := range map[string]string{"XDG_CONFIG_HOME": dirs.Config, "XDG_DATA_HOME": dirs.Data, "XDG_CACHE_HOME": dirs.Cache} {
		if got != filepath.Join(os.Getenv(key), "pingwink") {
			t.Errorf("%s: %s", key, got)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "other")); !os.IsNotExist(err) {
		t.Fatal("another application's root was touched")
	}
}

func TestPresencePreferencesLoad(t *testing.T) {
	dir := t.TempDir()
	if got := LoadPreferences(dir); got.PresenceMode != PresenceAutomatic || got.AutoAwayMinutes != 5 {
		t.Fatalf("defaults = %q, %d", got.PresenceMode, got.AutoAwayMinutes)
	}
	for _, tc := range []struct {
		raw     string
		mode    PresenceMode
		minutes int
	}{
		{`{"presence_mode":"away","auto_away_minutes":0}`, PresenceAway, 0},
		{`{"presence_mode":"busy","auto_away_minutes":7}`, PresenceAutomatic, 5},
	} {
		if err := os.WriteFile(filepath.Join(dir, "preferences.json"), []byte(tc.raw), 0o600); err != nil {
			t.Fatal(err)
		}
		got := LoadPreferences(dir)
		if got.PresenceMode != tc.mode || got.AutoAwayMinutes != tc.minutes {
			t.Errorf("%s: got %q, %d", tc.raw, got.PresenceMode, got.AutoAwayMinutes)
		}
	}
}

func TestRetiredPresentationKeysAreNotSaved(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "preferences.json")
	input := []byte(`{"navigation":"split","theme_source":"preset","color_scheme":"old","show_members":true,"right_sidebar_width":400,"left_sidebar_width":300,"private_read_receipts":true}`)
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	p := LoadPreferences(dir)
	if p.ManualColor || p.LeftSidebarWidth != 300 || !p.PrivateReadReceipts {
		t.Fatal("retired settings affected current preferences")
	}
	if err := SavePreferences(dir, p); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]json.RawMessage
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"navigation", "theme_source", "color_scheme", "accent", "show_members", "right_sidebar_width", "home_hide_space_rooms", "last_space", "room_sort", "room_filter", "collapsed_sub_spaces"} {
		if _, ok := saved[key]; ok {
			t.Errorf("saved retired key %q", key)
		}
	}
}

func TestLanguagePreferenceRoundTrip(t *testing.T) {
	dir := t.TempDir()
	prefs := DefaultPreferences()
	if prefs.Language != "" {
		t.Fatalf("default Language = %q, want empty", prefs.Language)
	}

	prefs.Language = "zh-Hans"
	if err := SavePreferences(dir, prefs); err != nil {
		t.Fatalf("SavePreferences: %v", err)
	}
	loaded := LoadPreferences(dir)
	if loaded.Language != "zh-Hans" {
		t.Fatalf("loaded Language = %q, want zh-Hans", loaded.Language)
	}

	// Whitespace around a manually edited tag is trimmed on load.
	raw := []byte(`{"language":"  en  "}`)
	if err := os.WriteFile(filepath.Join(dir, "preferences.json"), raw, 0o600); err != nil {
		t.Fatalf("write raw prefs: %v", err)
	}
	loaded = LoadPreferences(dir)
	if loaded.Language != "en" {
		t.Fatalf("trimmed Language = %q, want en", loaded.Language)
	}
}

func TestPrivacyPreferencesDefaultsAndRoundTrip(t *testing.T) {
	defaults := DefaultPreferences()
	if defaults.PrivateReadReceipts || defaults.DisableTypingNotifications {
		t.Fatalf("unexpected privacy defaults: private=%v disableTyping=%v", defaults.PrivateReadReceipts, defaults.DisableTypingNotifications)
	}

	dir := t.TempDir()
	// Legacy preferences.json without privacy fields keeps backward-compatible defaults.
	if err := os.WriteFile(filepath.Join(dir, "preferences.json"), []byte(`{"language":"en"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded := LoadPreferences(dir)
	if loaded.PrivateReadReceipts || loaded.DisableTypingNotifications {
		t.Fatalf("legacy load privacy = (%v, %v), want (false, false)", loaded.PrivateReadReceipts, loaded.DisableTypingNotifications)
	}

	prefs := DefaultPreferences()
	prefs.PrivateReadReceipts = true
	prefs.DisableTypingNotifications = true
	cloned := prefs.Clone()
	if !cloned.PrivateReadReceipts || !cloned.DisableTypingNotifications {
		t.Fatalf("Clone() dropped privacy fields: %+v", cloned)
	}

	if err := SavePreferences(dir, prefs); err != nil {
		t.Fatalf("SavePreferences: %v", err)
	}
	loaded = LoadPreferences(dir)
	if !loaded.PrivateReadReceipts || !loaded.DisableTypingNotifications {
		t.Fatalf("round-trip privacy = (%v, %v), want (true, true)", loaded.PrivateReadReceipts, loaded.DisableTypingNotifications)
	}

	prefs.PrivateReadReceipts = false
	prefs.DisableTypingNotifications = false
	if err := SavePreferences(dir, prefs); err != nil {
		t.Fatalf("SavePreferences reset: %v", err)
	}
	loaded = LoadPreferences(dir)
	if loaded.PrivateReadReceipts || loaded.DisableTypingNotifications {
		t.Fatalf("reset round-trip privacy = (%v, %v), want (false, false)", loaded.PrivateReadReceipts, loaded.DisableTypingNotifications)
	}
}
