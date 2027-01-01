// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/config"
)

func sampleDynamicColors() core.DynamicColors {
	return core.DynamicColors{
		Light: core.ColorScheme{
			Primary:                 core.RGB(0x3a6a4c),
			OnPrimary:               core.RGB(0xffffff),
			PrimaryContainer:        core.RGB(0xbcf0cb),
			OnPrimaryContainer:      core.RGB(0x002110),
			Secondary:               core.RGB(0x506353),
			OnSecondary:             core.RGB(0xffffff),
			SecondaryContainer:      core.RGB(0xd3e8d4),
			OnSecondaryContainer:    core.RGB(0x0e1f13),
			Tertiary:                core.RGB(0x3a656e),
			OnTertiary:              core.RGB(0xffffff),
			TertiaryContainer:       core.RGB(0xbdeaf5),
			OnTertiaryContainer:     core.RGB(0x001f25),
			Surface:                 core.RGB(0xf7fbf5),
			OnSurface:               core.RGB(0x181d19),
			OnSurfaceVariant:        core.RGB(0x414942),
			SurfaceContainerLowest:  core.RGB(0xffffff),
			SurfaceContainerLow:     core.RGB(0xf1f5ef),
			SurfaceContainer:        core.RGB(0xebefe9),
			SurfaceContainerHigh:    core.RGB(0xe5eae3),
			SurfaceContainerHighest: core.RGB(0xe0e4de),
			Outline:                 core.RGB(0x717971),
			OutlineVariant:          core.RGB(0xc1c9c0),
		},
		Dark: core.ColorScheme{
			Primary:                 core.RGB(0x9fd4b0),
			OnPrimary:               core.RGB(0x063820),
			PrimaryContainer:        core.RGB(0x215035),
			OnPrimaryContainer:      core.RGB(0xbcf0cb),
			Secondary:               core.RGB(0xb7ccb9),
			OnSecondary:             core.RGB(0x233427),
			SecondaryContainer:      core.RGB(0x394b3c),
			OnSecondaryContainer:    core.RGB(0xd3e8d4),
			Tertiary:                core.RGB(0xa2ced9),
			OnTertiary:              core.RGB(0x01363f),
			TertiaryContainer:       core.RGB(0x204d56),
			OnTertiaryContainer:     core.RGB(0xbdeaf5),
			Surface:                 core.RGB(0x101511),
			OnSurface:               core.RGB(0xe0e4de),
			OnSurfaceVariant:        core.RGB(0xc1c9c0),
			SurfaceContainerLowest:  core.RGB(0x0b0f0c),
			SurfaceContainerLow:     core.RGB(0x181d19),
			SurfaceContainer:        core.RGB(0x1c211d),
			SurfaceContainerHigh:    core.RGB(0x272b27),
			SurfaceContainerHighest: core.RGB(0x313632),
			Outline:                 core.RGB(0x8b938b),
			OutlineVariant:          core.RGB(0x414942),
		},
	}
}

func TestWithDynamicDefaultsAndAMOLED(t *testing.T) {
	dc := sampleDynamicColors()
	reg := Builtin.WithDynamic(dc)

	if got := reg.Lookup("", true); got.ID != SystemDarkID || got.Family != SystemFamily {
		t.Fatalf("default dark = %+v, want %s", got, SystemDarkID)
	}
	if got := reg.Lookup("", false); got.ID != SystemLightID || got.Family != SystemFamily {
		t.Fatalf("default light = %+v, want %s", got, SystemLightID)
	}
	if got := reg.Lookup("catppuccin-mocha", true); got.ID != "catppuccin-mocha" {
		t.Fatalf("explicit dark = %q, want catppuccin-mocha", got.ID)
	}

	darkMembers := reg.Members(SystemFamily, true)
	if len(darkMembers) != 2 || darkMembers[0].ID != SystemDarkID || darkMembers[1].ID != SystemAMOLEDID {
		t.Fatalf("System dark members = %+v, want [system-dark, system-amoled]", darkMembers)
	}
	lightMembers := reg.Members(SystemFamily, false)
	if len(lightMembers) != 1 || lightMembers[0].ID != SystemLightID {
		t.Fatalf("System light members = %+v, want [system-light]", lightMembers)
	}

	lightRoles := Derive(reg.Lookup(SystemLightID, false), Look{})
	if lightRoles.View != dc.Light.Surface || lightRoles.Accent != dc.Light.Primary || lightRoles.OnAccent != dc.Light.OnPrimary {
		t.Fatalf("light roles: View=%x Accent=%x OnAccent=%x, want %x %x %x", lightRoles.View, lightRoles.Accent, lightRoles.OnAccent, dc.Light.Surface, dc.Light.Primary, dc.Light.OnPrimary)
	}
	if lightRoles.AccentContainer != dc.Light.PrimaryContainer || lightRoles.OnAccentContainer != dc.Light.OnPrimaryContainer {
		t.Fatalf("light AccentContainer = (%x, %x), want (%x, %x)", lightRoles.AccentContainer, lightRoles.OnAccentContainer, dc.Light.PrimaryContainer, dc.Light.OnPrimaryContainer)
	}
	if lightRoles.Tonal != dc.Light.SecondaryContainer || lightRoles.OnTonal != dc.Light.OnSecondaryContainer {
		t.Fatalf("light Tonal = (%x, %x), want (%x, %x)", lightRoles.Tonal, lightRoles.OnTonal, dc.Light.SecondaryContainer, dc.Light.OnSecondaryContainer)
	}
	if lightRoles.Border != dc.Light.Outline.Faded(0.16) {
		t.Fatalf("light Border = %x, want subtle tinted outline %x", lightRoles.Border, dc.Light.Outline.Faded(0.16))
	}

	normalRoles := Derive(reg.Lookup(SystemDarkID, true), Look{})
	if normalRoles.View != dc.Dark.Surface || normalRoles.Accent != dc.Dark.Primary || normalRoles.OnAccent != dc.Dark.OnPrimary {
		t.Fatalf("dark normal roles: View=%x Accent=%x OnAccent=%x, want %x %x %x", normalRoles.View, normalRoles.Accent, normalRoles.OnAccent, dc.Dark.Surface, dc.Dark.Primary, dc.Dark.OnPrimary)
	}
	if normalRoles.AccentContainer != dc.Dark.PrimaryContainer || normalRoles.Tonal != dc.Dark.SecondaryContainer {
		t.Fatalf("dark containers = (%x, %x), want (%x, %x)", normalRoles.AccentContainer, normalRoles.Tonal, dc.Dark.PrimaryContainer, dc.Dark.SecondaryContainer)
	}

	// Explicit accent override shifts derived tonal containers instead of keeping wallpaper containers.
	shifted := Derive(reg.Lookup(SystemDarkID, true), Look{Accent: config.AccentRed})
	if shifted.AccentContainer == dc.Dark.PrimaryContainer || shifted.Tonal == dc.Dark.SecondaryContainer {
		t.Fatalf("AccentRed should shift dynamic tonal containers away from wallpaper colors")
	}

	amoledRoles := Derive(reg.Lookup(SystemAMOLEDID, true), Look{})
	black := core.RGB(0x000000)
	if amoledRoles.View != black || amoledRoles.Sidebar != black || amoledRoles.Rail != black {
		t.Fatalf("AMOLED backgrounds = View:%x Sidebar:%x Rail:%x, want pure black", amoledRoles.View, amoledRoles.Sidebar, amoledRoles.Rail)
	}
	if amoledRoles.Card == black || amoledRoles.Field == black || amoledRoles.Popover == black {
		t.Fatalf("AMOLED elevated surfaces should stay subtly tinted above black: Card=%x Field=%x Popover=%x", amoledRoles.Card, amoledRoles.Field, amoledRoles.Popover)
	}
	if amoledRoles.Accent != dc.Dark.Primary || amoledRoles.Tonal != dc.Dark.SecondaryContainer || amoledRoles.AccentContainer != dc.Dark.PrimaryContainer {
		t.Fatalf("AMOLED accent/containers = %x/%x/%x, want %x/%x/%x", amoledRoles.Accent, amoledRoles.Tonal, amoledRoles.AccentContainer, dc.Dark.Primary, dc.Dark.SecondaryContainer, dc.Dark.PrimaryContainer)
	}

	// Surface ladder invariant: cards stay distinct from View and from Fill controls nested inside them.
	for name, r := range map[string]Roles{"light": lightRoles, "dark": normalRoles, "amoled": amoledRoles} {
		if r.View == r.Card {
			t.Fatalf("%s: View (%x) == Card (%x)", name, r.View, r.Card)
		}
		if r.Card == r.Fill {
			t.Fatalf("%s: Card (%x) == Fill (%x)", name, r.Card, r.Fill)
		}
		if r.Fill == r.FillStrong {
			t.Fatalf("%s: Fill (%x) == FillStrong (%x)", name, r.Fill, r.FillStrong)
		}
	}
}
