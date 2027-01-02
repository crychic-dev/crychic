// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"crychic/internal/config"
	"crychic/internal/locales"
)

func TestVoiceSettingsDisconnectedDevices(t *testing.T) {
	prefs := config.DefaultPreferences()
	prefs.Calls.InputDevice = "{0.0.1}.{alice}"
	prefs.Calls.OutputDevice = "{0.0.0}.{alice}"
	mic := &nsgotest.Microphone{Devices: []nsgotest.MicrophoneDevice{{ID: prefs.Calls.InputDevice, Name: "Headset mic"}}}
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, prefs), loggedInStoreForI18nTest())
	app := nsgotest.Start(t, a.Root, nsgotest.Size(1024, 720), nsgotest.Environment(core.Environment{Locale: "en-US", OS: core.OSWindows}), nsgotest.MicrophoneInput(mic))
	app.SetAudioOutputDevices([]core.AudioOutputDevice{{ID: prefs.Calls.OutputDevice, Name: "Headphones"}})
	a.openSettingsTab("voice")
	app.Settle()
	if !app.Exists("text:Headset mic") || !app.Exists("text:Headphones") {
		t.Fatal("connected headset names missing")
	}
	app.SetAudioOutputDevices(nil)
	app.Settle()
	if !app.Exists("id:voice-output >> text:Unavailable") || app.Exists("text:"+prefs.Calls.OutputDevice) {
		t.Error("disconnected speaker should show Unavailable instead of its endpoint ID")
	}
	mic.SetDevices(nil)
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:voice-input >> text:Unavailable") })
	if got := a.audioPrefs(); got.InputDevice != prefs.Calls.InputDevice || got.OutputDevice != prefs.Calls.OutputDevice {
		t.Fatal("disconnect changed the saved choices")
	}
	app.SetVoiceDevices(nil, nil)
	app.Press("role:button >> text:Test microphone")
	app.Settle()
	if !app.VoiceActive() || a.toastText.GetUntracked() != locales.CallAudioDeviceFallback(a.rootCx) {
		t.Fatal("microphone test did not switch to the defaults with a notice")
	}
	mic.SetDevices([]nsgotest.MicrophoneDevice{{ID: prefs.Calls.InputDevice, Name: "Headset mic"}})
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("text:Headset mic") })
}

func TestDeviceRowsNeedAChoice(t *testing.T) {
	t.Parallel()
	prefs := config.DefaultPreferences()
	prefs.Calls.InputDevice = "usb"
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, prefs), loggedInStoreForI18nTest())
	app := nsgotest.Start(t, a.Root, nsgotest.Size(1024, 720))
	a.openSettingsTab("voice")
	app.Settle()
	if app.Exists("id:voice-output") {
		t.Fatal("speaker row shown with no speakers to choose")
	}
	if !app.Exists("id:voice-input") {
		t.Fatal("microphone row hidden while a saved microphone remains to clear")
	}

	app.SetAudioOutputDevices([]core.AudioOutputDevice{{ID: "hdmi", Name: "HDMI"}})
	a.openSettingsTab("general")
	app.Settle()
	a.openSettingsTab("voice")
	app.Settle()
	if !app.Exists("id:voice-output") {
		t.Fatal("speaker row hidden with a speaker to choose")
	}
}

func TestPushToTalkNeedsHardwareKeyboard(t *testing.T) {
	t.Parallel()
	prefs := config.DefaultPreferences()
	prefs.Calls.PushToTalk = true
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, prefs), loggedInStoreForI18nTest())
	app := nsgotest.Start(t, a.Root, nsgotest.Size(480, 720), nsgotest.Environment(mobileTestEnv()))
	a.openSettingsTab("voice")
	app.Settle()
	if app.Exists(`text:"Transmit"`) {
		t.Fatal("push to talk settings shown without a hardware keyboard")
	}
	if a.audioPrefs().PushToTalk {
		t.Fatal("calls use push to talk without a hardware keyboard")
	}
	requireSettingsUnlisted(t, a, locales.Messages.SettingsVoicePushToTalk)

	app.SetEnvironment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomTablet, Locale: "en-US", HardwareKeyboard: true})
	app.Settle()
	if !app.Exists(`text:"Transmit"`) {
		t.Fatal("push to talk settings hidden with a hardware keyboard")
	}
	if !a.audioPrefs().PushToTalk {
		t.Fatal("calls ignore push to talk with a hardware keyboard")
	}
}
