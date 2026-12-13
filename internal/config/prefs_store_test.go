// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAcceptsNotification(t *testing.T) {
	tests := []struct {
		override  RoomNotifyOverride
		highlight bool
		want      bool
	}{
		{RoomNotifyFollow, false, true},
		{RoomNotifyFollow, true, true},
		{RoomNotifyMentions, false, false},
		{RoomNotifyMentions, true, true},
		{RoomNotifyOff, false, false},
		{RoomNotifyOff, true, false},
	}
	for _, tt := range tests {
		if got := AcceptsNotification(tt.override, tt.highlight); got != tt.want {
			t.Errorf("AcceptsNotification(%q, %v) = %v, want %v", tt.override, tt.highlight, got, tt.want)
		}
	}
}

func TestPrefsStorePersistenceAndSubscriptions(t *testing.T) {
	dir := t.TempDir()
	ps := NewPrefsStore(dir, DefaultPreferences())

	var observed []uint32
	unsub := ps.Subscribe(func(p Preferences) {
		observed = append(observed, p.Seed)
	})

	ps.Update(func(p *Preferences) {
		p.WindowWidth = 1400
	})
	ps.Save(func(p *Preferences) {
		p.Appearance = AppearanceLight
		p.Seed = 0x511949
		p.ManualColor = true
		p.Notifications.Rooms = map[string]RoomNotifyOverride{
			"!muted:example.org":    RoomNotifyOff,
			"!mentions:example.org": RoomNotifyMentions,
		}
	})
	unsub()
	ps.Save(func(p *Preferences) {
		p.Language = "zh-Hans"
	})
	ps.Flush()

	if len(observed) != 2 || observed[1] != 0x511949 {
		t.Fatalf("unexpected seeds: %v", observed)
	}
	if ps.AcceptsNotification("!muted:example.org", true) {
		t.Fatal("expected RoomNotifyOff to reject highlights")
	}
	if ps.AcceptsNotification("!mentions:example.org", false) || !ps.AcceptsNotification("!mentions:example.org", true) {
		t.Fatal("expected RoomNotifyMentions to allow only highlights")
	}
	if !ps.AcceptsNotification("!other:example.org", false) {
		t.Fatal("expected default room to accept notifications")
	}

	if !ps.SetNotificationsEnabled(false) {
		t.Fatal("expected SetNotificationsEnabled(false) to report changed")
	}
	if ps.SetNotificationsEnabled(false) {
		t.Fatal("expected repeated SetNotificationsEnabled(false) to be a no-op")
	}
	ps.Flush()

	loaded := LoadPreferences(dir)
	if loaded.Appearance != AppearanceLight || loaded.Seed != 0x511949 || !loaded.ManualColor || loaded.Language != "zh-Hans" || loaded.WindowWidth != 1400 || loaded.Notifications.Enabled {
		t.Fatalf("reloaded prefs mismatch: %+v", loaded)
	}
}

func TestPrefsStoreWriteKeepsNewestSnapshot(t *testing.T) {
	dir := t.TempDir()
	ps := NewPrefsStore(dir, DefaultPreferences())
	newer, older := DefaultPreferences(), DefaultPreferences()
	newer.WindowWidth, older.WindowWidth = 1500, 900

	ps.write(2, newer)
	ps.write(1, older)

	if got := LoadPreferences(dir).WindowWidth; got != 1500 {
		t.Fatalf("WindowWidth = %d, want 1500 from the newer snapshot", got)
	}
}

func TestLoadPreferencesMemoryBudget(t *testing.T) {
	if got := DefaultPreferences().MemoryCacheMB; got != 128 {
		t.Fatalf("fresh memory cache limit = %d MiB", got)
	}
	dir := t.TempDir()
	for _, tc := range []struct {
		raw  string
		want int
	}{
		{`{}`, 128},
		{`{"memory_cache_mb":1}`, 128},
		{`{"memory_cache_mb":2048}`, 128},
		{`{"memory_cache_mb":100}`, 100},
		{`{"memory_cache_mb":512}`, 512},
	} {
		if err := os.WriteFile(filepath.Join(dir, "preferences.json"), []byte(tc.raw), 0o600); err != nil {
			t.Fatal(err)
		}
		got := LoadPreferences(dir)
		if got.MemoryCacheMB != tc.want || got.MediaCacheMB != 1024 {
			t.Fatalf("%s: memory=%d disk=%d, want %d and 1024 MiB", tc.raw, got.MemoryCacheMB, got.MediaCacheMB, tc.want)
		}
	}
}

func TestLoadPreferencesLegacyMessagePropertiesMigration(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "preferences.json"), []byte(`{"show_message_properties":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got := LoadPreferences(dir)
	if !got.DeveloperMode || got.ShowMessageProperties {
		t.Fatalf("DeveloperMode = %v, ShowMessageProperties = %v, want true, false", got.DeveloperMode, got.ShowMessageProperties)
	}
}

func TestSeedAndEffectsRestart(t *testing.T) {
	for _, rgb := range []uint32{0, 1, 0x524aa2, 0xffffff} {
		for _, blur := range []bool{false, true} {
			for _, animations := range []bool{false, true} {
				dir := t.TempDir()
				p := LoadPreferences(dir)
				if p.ManualColor || p.Blur || !p.Animations || p.Appearance != AppearanceSystem {
					t.Fatal("unexpected defaults")
				}
				p.ManualColor = true
				p.Seed = rgb
				p.Blur = blur
				p.Animations = animations
				p.Appearance = AppearanceLight
				if err := SavePreferences(dir, p); err != nil {
					t.Fatal(err)
				}
				got := LoadPreferences(dir)
				if !got.ManualColor || got.Seed != rgb || got.Blur != blur || got.Animations != animations || got.Appearance != AppearanceLight {
					t.Fatalf("seed=%06x blur=%t animations=%t", rgb, blur, animations)
				}
			}
		}
	}
}

func TestLoadPreferencesDeveloperModeDefaultsOn(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want bool
	}{
		{`{}`, true},
		{`{"developer_mode":false}`, false},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "preferences.json"), []byte(tc.raw), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := LoadPreferences(dir).DeveloperMode; got != tc.want {
			t.Fatalf("%s: DeveloperMode = %v, want %v", tc.raw, got, tc.want)
		}
	}
}

func TestSaveObserverAndRetry(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "preferences.json")
	if err := os.WriteFile(path, []byte("{broken"), 0600); err != nil {
		t.Fatal(err)
	}
	s := NewPrefsStore(dir, LoadPreferences(dir))
	var changes int
	s.Subscribe(func(Preferences) { changes++ })
	errs := make(chan error, 2)
	s.SetErrorHandler(func(err error) { errs <- err })
	failed, release := make(chan struct{}), make(chan struct{})
	seen := make(chan SaveState, 4)
	stop := s.WatchSaves(func() {
		// A caller may enqueue this wake-up, then observe newer work.
		if s.SaveState() == SaveFailed {
			close(failed)
			select {
			case <-release:
			case <-t.Context().Done():
				return
			}
		}
		seen <- s.SaveState()
	})
	s.Save(func(p *Preferences) { p.Blur = true })
	<-failed
	if raw, err := os.ReadFile(path); err != nil || string(raw) != "{broken" || !s.Get().Blur || s.SaveState() != SaveFailed {
		t.Fatalf("lost live edit or replaced protected settings: %s %v", raw, err)
	}
	s.Update(func(p *Preferences) { p.WindowWidth = 1345 })
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	// Freeze the writer, not the preferences mutex. Retry must be
	// nonblocking and a second activation must not start another write.
	s.writeMu.Lock()
	s.RetrySave()
	s.RetrySave()
	pending, seq := s.SaveState(), s.seq
	s.writeMu.Unlock()
	if pending != SaveRetrying || seq != 2 {
		t.Fatalf("pending %v sequence %d", pending, seq)
	}
	if got := <-seen; got != SaveOK {
		t.Fatalf("retry result: %v", got)
	}
	close(release)
	if got := <-seen; got != SaveOK || <-errs == nil {
		t.Fatalf("late result: %v", got)
	}
	if p := LoadPreferences(dir); !p.Blur || p.WindowWidth != 1345 || changes != 2 {
		t.Fatal("retry replayed an edit or persisted an obsolete snapshot", changes)
	}
	stop()
	stop()
	s.RetrySave()
	if s.seq != 2 {
		t.Fatal("retried a completed save")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	s.Flush()
	if s.SaveState() != SaveFailed || len(seen) != 0 || len(errs) != 1 {
		t.Fatal("unsubscribe affected diagnostics or missed failure")
	}
}

func TestObsoleteSaveCannotReportFailure(t *testing.T) {
	dir := t.TempDir()
	s := NewPrefsStore(filepath.Join(dir, "not-created"), DefaultPreferences())
	var calls int
	s.WatchSaves(func() { calls++ })
	// The second save is scheduled but not yet written.
	s.seq = 2
	s.write(1, s.Get())
	if s.SaveState() != SaveOK || calls != 0 {
		t.Fatal("superseded failure reached the window")
	}
	s.write(2, s.Get())
	if s.SaveState() != SaveFailed || calls != 1 {
		t.Fatal("missing current failure")
	}
	s.write(1, s.Get())
	if s.SaveState() != SaveFailed || calls != 1 {
		t.Fatal("obsolete write replaced current failure")
	}
}
