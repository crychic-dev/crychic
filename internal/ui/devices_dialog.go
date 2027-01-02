// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/theme"
	"crychic/internal/ui/format"
	"crychic/internal/ui/kit"
)

// openDeviceDetailsDialog shows one of the user's signed-in devices.
func (a *App) openDeviceDetailsDialog(deviceID id.DeviceID) {
	if deviceID == "" {
		return
	}
	presentPopup(a, "device-details", deviceID, func(cx *core.Scope, currentID func() id.DeviceID, dismiss func()) kit.PopupSpec {
		d := a.ownDevices
		device := core.NewMemo(cx, func() *mxmodel.OwnDeviceInfo {
			dev, ok := d.ownDevice(currentID())
			if !ok {
				return nil
			}
			return &dev
		})
		cx.Effect(func() {
			if device.Get() == nil {
				dismiss()
			}
		})
		return kit.PopupSpec{
			TitleFunc: func() string {
				if dev := device.Get(); dev != nil {
					return dev.DisplayName
				}
				return ""
			},
			Width: kit.Pt(cx, 420),
			Body: []core.Node{
				// Rebuild only when another device opens, so a list refresh keeps the name draft.
				core.Dynamic(func(cx *core.Scope) core.Node {
					var dev mxmodel.OwnDeviceInfo
					var ok bool
					id := currentID()
					cx.Untrack(func() { dev, ok = d.ownDevice(id) })
					if !ok {
						return nil
					}
					return core.View{
						Style:    core.Style{Padding: core.Edges{Left: kit.Pt(cx, 20), Right: kit.Pt(cx, 20), Top: kit.Pt(cx, 12), Bottom: kit.Pt(cx, 20)}, Gap: kit.Pt(cx, 14)},
						Children: a.deviceDetailsGroups(cx, dev),
					}
				}),
			},
		}
	})
}

func (a *App) deviceDetailsGroups(cx *core.Scope, dev mxmodel.OwnDeviceInfo) []core.Node {
	deviceID := string(dev.DeviceID)
	nameInput := core.NewSignal(cx, dev.DisplayName)
	savedName := core.NewSignal(cx, dev.DisplayName)
	saving := core.NewSignal(cx, false)
	hasNameChanges := func() bool {
		name := strings.TrimSpace(nameInput.Get())
		return name != "" && name != savedName.Get()
	}
	saveName := func() {
		if saving.Get() || !hasNameChanges() {
			return
		}
		name := strings.TrimSpace(nameInput.Get())
		saving.Set(true)
		svc := a.matrix
		go func() {
			err := a.renameOwnDevice(context.Background(), svc, dev.DeviceID, name)
			cx.Post(func() {
				saving.Set(false)
				if err != nil {
					a.showErrorToast(err, locales.DeviceRenameFailed(cx, format.MatrixError(locales.For(cx), err)))
					return
				}
				savedName.Set(name)
				nameInput.Set(name)
				a.ownDevices.setOwnDeviceName(dev.DeviceID, name)
			})
		}()
	}
	nameRow := kit.EntryRowWithSuffix(cx,
		func() string { return locales.DeviceName(cx) },
		nil,
		nameInput, false, saveName,
		kit.EntrySaveSuffix(cx, "device-save-name", hasNameChanges, saving.Get, saveName),
	)
	rows := []core.Node{
		kit.MonoActionRow(cx,
			func() string { return locales.DeviceSessionID(cx) },
			func() string { return deviceID },
			kit.CopyButton(cx, func() string { return locales.DeviceCopySessionID(cx) }, func() {
				cx.SetClipboard(deviceID)
				a.showToast(locales.DeviceCopiedSessionID(cx))
			}),
			nil,
		),
		kit.ActionRow(cx,
			func() string { return locales.DeviceVerification(cx) },
			func() string {
				trust := a.ownDeviceTrust(dev)
				if dev.IsCurrent && trust == id.TrustStateUnknownDevice {
					return locales.SettingsSecurityPending(cx)
				}
				return format.TrustStateLabel(locales.For(cx), trust)
			},
			a.deviceShieldIcon(dev),
			nil,
		),
	}
	if !dev.LastSeen.IsZero() {
		rows = append(rows, kit.ActionRow(cx,
			func() string { return locales.DeviceLastActivity(cx) },
			func() string { return locales.DateTimeFull(cx, dev.LastSeen.Local()) },
			nil, nil,
		))
	}
	if dev.LastSeenIP != "" {
		ip := dev.LastSeenIP
		rows = append(rows, kit.MonoActionRow(cx,
			func() string { return locales.DeviceLastIP(cx) },
			func() string { return ip },
			nil, nil,
		))
	}
	groups := []core.Node{
		kit.PreferencesGroup(cx, nil, nil, nameRow),
		kit.PreferencesGroup(cx, nil, nil, rows...),
	}
	var actions []core.Node
	if canVerifyOwnDevice(dev) {
		actions = append(actions, kit.PillButton(cx, func() string { return locales.DeviceVerify(cx) }, kit.ButtonSuggested, func() {
			a.dismissModal("device-details")
			svc := a.matrix
			go func() {
				if err := a.startDeviceVerification(context.Background(), svc); err != nil {
					cx.Post(func() {
						a.showErrorToast(err, locales.DeviceVerifyFailed(cx, format.MatrixError(locales.For(cx), err)))
					})
				}
			}()
		}))
	}
	if !dev.IsCurrent {
		actions = append(actions, core.Show{
			When: func() bool { return a.ownDevices.signOutVia.Get().available() },
			Then: func(cx *core.Scope) core.Node {
				return kit.WithTestID(kit.PillButton(cx, func() string { return locales.DeviceSignOut(cx) }, kit.ButtonDestructive, func() {
					a.beginDeviceSignOut(cx, []id.DeviceID{dev.DeviceID})
				}), "device-sign-out")
			},
		})
	}
	if len(actions) > 0 {
		groups = append(groups, core.View{
			Style: core.Style{
				Direction:      core.Row,
				Wrap:           core.Wrap,
				JustifyContent: core.JustifyCenter,
				ColumnGap:      kit.Pt(cx, 12),
				RowGap:         kit.Pt(cx, 8),
			},
			Children: actions,
		})
	}
	return groups
}

func (a *App) deviceShieldIcon(device mxmodel.OwnDeviceInfo) core.Node {
	return kit.RowTrailingIcon(a.chatRootScope(), core.Dynamic(func(*core.Scope) core.Node {
		verified := device.Verified
		if device.IsCurrent && a.matrix != nil {
			trust := a.ownDeviceTrust(device)
			verified = trust == id.TrustStateCrossSignedVerified || trust == id.TrustStateCrossSignedTOFU
		}
		svg := lucide.ShieldAlert()
		if verified {
			svg = lucide.ShieldCheck()
		}
		return core.Icon{
			SVG:   svg,
			Style: core.Style{FontSize: a.uiPt(16), Color: theme.ColorTextSecondary},
		}
	}))
}
