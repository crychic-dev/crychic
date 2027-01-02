// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"crychic/internal/backend"
	"errors"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/mobile"
	"github.com/nsgo-dev/nsgo/nfc"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/nfcverify"
	"crychic/internal/state"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/theme"
	"crychic/internal/ui/format"
	"crychic/internal/ui/kit"
)

type nfcTapPhase uint8

const (
	nfcPhaseReady nfcTapPhase = iota
	nfcPhaseExchanging
	nfcPhaseDisabled
	nfcPhaseUnsupported
)

func (a *App) nfcSupported(cx *core.Scope) bool {
	if a.nfcSupportedOverride != nil {
		return a.nfcSupportedOverride(cx)
	}
	return nfc.Supported(cx)
}

func (a *App) openNFCTap() {
	presentPopup(a, "nfc-tap", struct{}{}, func(cx *core.Scope, _ func() struct{}, dismiss func()) kit.PopupSpec {
		return a.buildNFCTapPopup(cx, dismiss)
	})
}

func (a *App) handleNFCTapResult(cx *core.Scope, res nfcverify.ExchangeResult) {
	if cx == nil || cx.Disposed() {
		return
	}
	mobile.PlayHaptic(cx, mobile.HapticSuccess)
	a.dismissModal("nfc-tap")

	peerUID := id.UserID(res.Peer.UserID)
	peerDevID := id.DeviceID(res.Peer.DeviceID)
	if peerUID == "" {
		return
	}
	if a.isSelfUser(peerUID) {
		a.showToast(locales.NfcTapSameAccount(cx))
		return
	}

	// Open the peer's user card immediately without waiting for network calls.
	a.openUserDetails(cx, peerUID, "")

	// The tap dialog is already closing. Both operations outlive it and keep
	// the peer's card open while the reader starts a DM and the host accepts.
	root := a.chatRootScope()
	if root == nil {
		return
	}
	initiateDM := res.Role == nfcverify.RoleReader
	a.runMatrixOp(root, matrixOp{
		Work: func(ctx context.Context, svc backend.Service) error {
			return svc.EnsureNFCDM(ctx, peerUID, initiateDM)
		},
		ErrToast: locales.DetailsStartDMFailed,
	})
	a.runMatrixOp(root, matrixOp{
		Work: func(ctx context.Context, svc backend.Service) error {
			return svc.VerifyUserByNFC(ctx, peerUID, peerDevID, res.Peer.DeviceKey, res.Peer.MasterKey)
		},
		OnDone: func(err error) {
			switch {
			case err == nil:
				if a.userEncRefresh != nil {
					a.userEncRefresh.Set(a.userEncRefresh.GetUntracked() + 1)
				}
				a.showToast(locales.NfcTapVerified(root, string(peerUID)))
			case errors.Is(err, mxmodel.ErrNFCSelfTap):
				a.showToast(locales.NfcTapSameAccount(root))
			case errors.Is(err, mxmodel.ErrVerifyOwnDeviceFirst):
				a.showToast(locales.NfcTapVerifyOwnFirst(root, string(peerUID)))
			case errors.Is(err, mxmodel.ErrVerifyNoIdentity):
				a.showToast(locales.NfcTapPeerNoCrossSigning(root, string(peerUID)))
			case errors.Is(err, mxmodel.ErrNFCPeerDeviceUnverified):
				a.showToast(locales.NfcTapPeerUnverified(root, string(peerUID)))
			case errors.Is(err, mxmodel.ErrNFCKeyMismatch):
				a.showToast(locales.NfcTapKeyMismatch(root))
			default:
				a.showErrorToast(err, locales.NfcTapVerifyFailed(root, string(peerUID), format.MatrixError(locales.For(root), err)))
			}
		},
	})
}

func (a *App) buildNFCTapPopup(cx *core.Scope, dismiss func()) kit.PopupSpec {
	phase := core.NewSignal(cx, nfcPhaseReady)
	retryTick := core.NewSignal(cx, uint64(0))

	var stopCurrent func()
	stopSession := func() {
		if stopCurrent != nil {
			stopCurrent()
			stopCurrent = nil
		}
	}
	cx.Cleanup(stopSession)

	startSession := func(retry uint64) {
		stopSession()
		phase.Set(nfcPhaseReady)

		if !a.nfcSupported(cx) {
			phase.Set(nfcPhaseUnsupported)
			return
		}
		if a.nfcSupportedOverride != nil && !nfc.Supported(cx) {
			// Running in a desktop UI test with an override: stay in Ready state.
			return
		}
		svc := a.matrix
		if svc == nil {
			return
		}

		sameAccount := a.sameMatrix(svc)
		current := func() bool {
			return !cx.Disposed() && retryTick.GetUntracked() == retry && sameAccount() && a.hasModal("nfc-tap")
		}
		loadIdentity := func() {
			kit.RunScopedOpResult(cx, kit.ScopedOpResultOptions[mxmodel.NFCLocalCard]{
				CancelOnDispose: true,
				Guard:           current,
				Work:            svc.NFCLocalIdentity,
				OnDone: func(card mxmodel.NFCLocalCard, err error) {
					if err != nil {
						a.showErrorToast(err, locales.NfcTapFailed(cx, format.MatrixError(locales.For(cx), err)))
						return
					}
					local := nfcverify.LocalIdentity{
						UserID:    string(card.UserID),
						DeviceID:  string(card.DeviceID),
						MasterKey: card.MasterKey,
						DeviceKey: card.DeviceKey,
						Sign:      card.Sign,
					}
					stopCurrent = a.startNFCAutoAlternation(cx, local, phase, current)
				},
			})
		}
		nfc.QueryState(cx, func(info nfc.StateInfo) {
			cx.Post(func() {
				if !current() {
					return
				}
				switch info.State {
				case nfc.StateUnsupported:
					phase.Set(nfcPhaseUnsupported)
				case nfc.StateDisabled:
					phase.Set(nfcPhaseDisabled)
				default:
					loadIdentity()
				}
			})
		})
	}

	cx.Effect(func() {
		startSession(retryTick.Get())
	})

	// Gentle breathing animation for the NFC icon while waiting for a tap.
	breathe := core.NewMotion(cx, nil)
	cx.Effect(func() {
		if phase.Get() != nfcPhaseReady || cx.Env().ReduceMotion() {
			breathe.Value(core.MotionOpacity).Set(1)
			breathe.Value(core.MotionScale).Set(1.06)
			return
		}
		pulse := breathe.Animation(core.MotionSpec{
			Tracks: []core.MotionTrack{
				{Channel: core.MotionOpacity, Stops: core.Stops(0.45, 1.0)},
				{Channel: core.MotionScale, Stops: core.Stops(0.94, 1.06)},
			},
			Timing: core.KeyframeTiming{
				Duration:   1150 * time.Millisecond,
				Easing:     core.BezierEasing(core.EaseInOut),
				Iterations: core.Forever,
				Direction:  core.PlayAlternate,
			},
		}, false)
		cx.StartAnimation(core.AtFrameRate(pulse, kit.MotionPulseFPS), nil)
	})

	displayName := func() string { return a.ownDisplayName(cx) }
	userID := func() string { return string(a.ownUserID()) }

	closeDialog := func() {
		stopSession()
		dismiss()
	}

	return kit.PopupSpec{
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				closeDialog()
			}
		},
		TitleFunc: func() string { return locales.NfcTapTitle(cx) },
		Width:     kit.Pt(cx, 400),
		Body: []core.Node{
			core.View{
				TestID: "nfc-tap-dialog",
				Style: core.Style{
					FlexGrow:       1,
					Width:          core.Pct(100),
					MinHeight:      core.Pt(kit.Pt(cx, 420)),
					Padding:        kit.EdgesXY(kit.Pt(cx, 28), kit.Pt(cx, 32)),
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifyCenter,
					Gap:            kit.Pt(cx, 24),
				},
				Children: []core.Node{
					core.Dynamic(func(bodyCx *core.Scope) core.Node {
						switch phase.Get() {
						case nfcPhaseDisabled:
							return core.View{
								TestID: "nfc-tap-disabled",
								Style: core.Style{
									AlignItems: core.AlignCenter,
									Gap:        kit.Pt(bodyCx, 14),
									MaxWidth:   core.Pt(kit.Pt(bodyCx, 320)),
								},
								Children: []core.Node{
									core.Icon{
										SVG: lucide.Nfc(),
										Style: core.Style{
											FontSize: kit.Pt(bodyCx, 68),
											Color:    theme.ColorTextSubtle,
										},
									},
									core.Text{
										ContentFunc: func() string { return locales.NfcTapDisabledTitle(bodyCx) },
										Style: core.Style{
											FontSize:   kit.Pt(bodyCx, 18),
											FontWeight: core.FontWeightBold,
											Color:      theme.ColorText,
											TextAlign:  core.TextAlignCenter,
										},
									},
									core.Text{
										ContentFunc: func() string { return locales.NfcTapDisabledDesc(bodyCx) },
										Style: core.Style{
											FontSize:   kit.Pt(bodyCx, 13.5),
											LineHeight: kit.Pt(bodyCx, 20),
											Color:      theme.ColorTextSecondary,
											TextAlign:  core.TextAlignCenter,
										},
									},
									core.View{
										Style: core.Style{
											Direction: core.Row,
											Gap:       kit.Pt(bodyCx, 10),
											Padding:   core.Edges{Top: kit.Pt(bodyCx, 6)},
										},
										Children: []core.Node{
											kit.WithTestID(kit.CompactButton(bodyCx, func() string { return locales.NfcTapOpenSettings(bodyCx) }, kit.ButtonSuggested, func() {
												nfc.OpenSettings(cx, nil)
											}), "nfc-tap-open-settings"),
											kit.WithTestID(kit.CompactButton(bodyCx, func() string { return locales.NfcTapRetry(bodyCx) }, kit.ButtonRegular, func() {
												retryTick.Set(retryTick.GetUntracked() + 1)
											}), "nfc-tap-retry"),
										},
									},
								},
							}

						case nfcPhaseUnsupported:
							return core.View{
								TestID: "nfc-tap-unsupported",
								Style: core.Style{
									AlignItems: core.AlignCenter,
									Gap:        kit.Pt(bodyCx, 12),
									MaxWidth:   core.Pt(kit.Pt(bodyCx, 320)),
								},
								Children: []core.Node{
									core.Icon{
										SVG: lucide.Nfc(),
										Style: core.Style{
											FontSize: kit.Pt(bodyCx, 68),
											Color:    theme.ColorTextSubtle,
										},
									},
									core.Text{
										ContentFunc: func() string { return locales.NfcTapUnsupportedTitle(bodyCx) },
										Style: core.Style{
											FontSize:   kit.Pt(bodyCx, 18),
											FontWeight: core.FontWeightBold,
											Color:      theme.ColorText,
											TextAlign:  core.TextAlignCenter,
										},
									},
									core.Text{
										ContentFunc: func() string { return locales.NfcTapUnsupportedDesc(bodyCx) },
										Style: core.Style{
											FontSize:   kit.Pt(bodyCx, 13.5),
											LineHeight: kit.Pt(bodyCx, 20),
											Color:      theme.ColorTextSecondary,
											TextAlign:  core.TextAlignCenter,
										},
									},
								},
							}

						default: // nfcPhaseReady, nfcPhaseExchanging
							exchanging := phase.Get() == nfcPhaseExchanging
							return core.View{
								TestID: "nfc-tap-ready",
								Style: core.Style{
									AlignItems: core.AlignCenter,
									Gap:        kit.Pt(bodyCx, 24),
									MaxWidth:   core.Pt(kit.Pt(bodyCx, 320)),
								},
								Children: []core.Node{
									// Big breathing NFC icon in the near-middle.
									core.View{
										TestID: "nfc-tap-icon",
										Style: core.Style{
											Width:          core.Pt(kit.Pt(bodyCx, 96)),
											Height:         core.Pt(kit.Pt(bodyCx, 96)),
											AlignItems:     core.AlignCenter,
											JustifyContent: core.JustifyCenter,
											Animated:       breathe.Style(),
										},
										Children: []core.Node{
											core.Icon{
												SVG: lucide.Nfc(),
												Style: core.Style{
													FontSize: kit.Pt(bodyCx, 84),
													Color:    theme.ColorText,
												},
											},
										},
									},
									// Current account identity below the icon.
									core.View{
										TestID: "nfc-tap-identity",
										Style: core.Style{
											AlignItems: core.AlignCenter,
											Gap:        kit.Pt(bodyCx, 6),
										},
										Children: []core.Node{
											a.adwAvatar(
												bodyCx,
												a.ownAvatarMXC,
												func() string { return state.AbbrFor(displayName()) },
												func() int { return state.ColorIndexFor(userID()) },
												kit.Pt(bodyCx, 48), kit.Pt(bodyCx, 999), kit.Pt(bodyCx, 18),
											),
											core.Text{
												ContentFunc:   displayName,
												MaxLines:      1,
												EllipsizeMode: core.EllipsizeTail,
												Style: core.Style{
													FontSize:   kit.Pt(bodyCx, 16),
													FontWeight: core.FontWeightBold,
													Color:      theme.ColorText,
													TextAlign:  core.TextAlignCenter,
												},
											},
											core.Text{
												ContentFunc:   userID,
												MaxLines:      1,
												EllipsizeMode: core.EllipsizeTail,
												Style: core.Style{
													FontSize:  kit.Pt(bodyCx, 13),
													Color:     theme.ColorTextSubtle,
													TextAlign: core.TextAlignCenter,
												},
											},
										},
									},
									// Prompt text or exchanging indicator.
									core.Show{
										When: func() bool { return exchanging },
										Then: func(exCx *core.Scope) core.Node {
											return core.View{
												Style: core.Style{
													Direction:  core.Row,
													AlignItems: core.AlignCenter,
													Gap:        kit.Pt(exCx, 8),
												},
												Children: []core.Node{
													nsui.Spinner{Size: kit.Pt(exCx, 16), LineWidth: kit.Pt(exCx, 2), Tint: func() core.Color { return a.roles().Accent }},
													core.Text{
														ContentFunc: func() string { return locales.NfcTapExchanging(exCx) },
														Style: core.Style{
															FontSize: kit.Pt(exCx, 13.5),
															Color:    theme.ColorTextSecondary,
														},
													},
												},
											}
										},
										Else: func(prCx *core.Scope) core.Node {
											return core.Text{
												TestID:      "nfc-tap-prompt",
												ContentFunc: func() string { return locales.NfcTapPrompt(prCx) },
												Style: core.Style{
													FontSize:   kit.Pt(prCx, 13.5),
													LineHeight: kit.Pt(prCx, 20),
													Color:      theme.ColorTextSecondary,
													TextAlign:  core.TextAlignCenter,
												},
											}
										},
									},
								},
							}
						}
					}),
				},
			},
		},
	}
}

func (a *App) startNFCAutoAlternation(
	cx *core.Scope,
	local nfcverify.LocalIdentity,
	phase *core.Signal[nfcTapPhase],
	current func() bool,
) func() {
	post := func(fn func()) {
		cx.Post(func() {
			if current() {
				fn()
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	var (
		mu         sync.Mutex
		locked     bool
		done       bool
		readerSess *nfc.ReaderSession
		hceSess    *nfc.HostSession
	)

	// Both hardware callbacks and the UI can finish the exchange. Only the
	// first caller tears down the sessions and reports an outcome.
	stop := func() bool {
		mu.Lock()
		if done {
			mu.Unlock()
			return false
		}
		done = true
		r, h := readerSess, hceSess
		readerSess, hceSess = nil, nil
		mu.Unlock()
		cancel()
		if r != nil {
			r.Close()
		}
		if h != nil {
			h.Close()
		}
		return true
	}

	finishOK := func(res nfcverify.ExchangeResult) {
		if !stop() {
			return
		}
		post(func() {
			a.handleNFCTapResult(cx, res)
		})
	}

	finishErr := func(err error) {
		if !stop() {
			return
		}
		post(func() {
			mobile.PlayHaptic(cx, mobile.HapticError)
			switch {
			case errors.Is(err, nfc.ErrDisabled):
				phase.Set(nfcPhaseDisabled)
			case errors.Is(err, nfc.ErrUnsupported):
				phase.Set(nfcPhaseUnsupported)
			default:
				a.showToast(locales.NfcTapFailed(cx, err.Error()))
				phase.Set(nfcPhaseReady)
			}
		})
	}

	hceHandler := nfcverify.NewHCEExchangeState(
		local,
		func() {
			mu.Lock()
			locked = true
			mu.Unlock()
			post(func() { phase.Set(nfcPhaseExchanging) })
		},
		finishErr,
	)

	enableReader := func() {
		mu.Lock()
		if done || locked {
			mu.Unlock()
			return
		}
		oldH := hceSess
		hceSess = nil
		mu.Unlock()
		if oldH != nil {
			oldH.Close()
		}

		sess, err := nfc.StartReader(cx, nfc.ReaderOptions{
			OnTag: func(tag *nfc.IsoDepTag) {
				if tag == nil {
					return
				}
				mu.Lock()
				if done || locked {
					mu.Unlock()
					tag.Close()
					return
				}
				locked = true
				mu.Unlock()
				post(func() { phase.Set(nfcPhaseExchanging) })

				go func() {
					defer tag.Close()
					opCtx, opCancel := context.WithTimeout(ctx, 5*time.Second)
					defer opCancel()
					res, err := nfcverify.RunReaderExchange(opCtx, tag, local)
					if err == nil {
						finishOK(res)
						return
					}
					// On stray tap or brief link loss, unlock and resume alternating.
					if ctx.Err() == nil {
						mu.Lock()
						locked = false
						mu.Unlock()
						post(func() { phase.Set(nfcPhaseReady) })
					}
				}()
			},
			OnError: finishErr,
		})
		if err != nil {
			finishErr(err)
			return
		}
		mu.Lock()
		if done {
			mu.Unlock()
			sess.Close()
			return
		}
		readerSess = sess
		mu.Unlock()
	}

	flush := kit.NewScopeTimer(cx)
	enableHCE := func() {
		mu.Lock()
		if done || locked {
			mu.Unlock()
			return
		}
		oldR := readerSess
		readerSess = nil
		mu.Unlock()
		if oldR != nil {
			oldR.Close()
		}
		hceHandler.Reset()

		sess, err := nfc.StartHostEmulation(cx, nfc.HostOptions{
			AIDs: []string{nfcverify.CrychicAID},
			OnAPDU: func(apdu []byte, reply func([]byte)) {
				resp, completed := hceHandler.HandleAPDU(apdu)
				// Send the response APDU (e.g. 90 00) before tearing down HCE routing.
				reply(resp)
				if completed != nil {
					res := *completed
					// Let Android flush the final 90 00 RF frame before stopping HCE.
					post(func() {
						flush.After(120*time.Millisecond, func() { finishOK(res) })
					})
				}
			},
			OnDeactivated: func(_ nfc.DeactivateReason) {
				mu.Lock()
				wasLocked := locked && !done
				if wasLocked {
					locked = false
				}
				mu.Unlock()
				if wasLocked {
					hceHandler.Reset()
					post(func() { phase.Set(nfcPhaseReady) })
				}
			},
			OnError: finishErr,
		})
		if err != nil {
			finishErr(err)
			return
		}
		mu.Lock()
		if done {
			mu.Unlock()
			sess.Close()
			return
		}
		hceSess = sess
		mu.Unlock()
	}

	// Randomized time-sliced alternation so two phones on this screen converge
	// to complementary (Reader, HCE) roles within ~0.5s.
	timer := kit.NewScopeTimer(cx)
	reader := rand.IntN(2) == 0
	var alternate func()
	alternate = func() {
		if !current() {
			stop()
			return
		}
		if reader {
			enableReader()
		} else {
			enableHCE()
		}
		if ctx.Err() == nil {
			reader = !reader
			timer.After(time.Duration(420+rand.IntN(330))*time.Millisecond, alternate)
		}
	}
	alternate()
	return func() {
		timer.Cancel()
		flush.Cancel()
		stop()
	}
}
