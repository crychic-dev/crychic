// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package callstats

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/base/plot"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/rtc"
	"crychic/internal/state"
	"crychic/internal/theme"
	"crychic/internal/ui/format"
	"crychic/internal/ui/kit"
)

// Host is what the statistics need from the window.
type Host struct {
	// Call and Tick subscribe the caller, to the call and to its clock.
	Call  func() state.ActiveCall
	Tick  func()
	Stats func() rtc.CallStats
	// Peer names who a stream comes from.
	Peer        func(ps rtc.CallPeerStreamStats) (name string, avatar id.ContentURIString, colorIdx int)
	FailureText func(cx *core.Scope, call state.ActiveCall) string
	StatusText  func(cx *core.Scope) string
	QualityIcon func() *core.SVG
	// WhileInCall returns fn, doing nothing once this call is over.
	WhileInCall func(cx *core.Scope, fn func()) func()
	OpenDialog  func()
	Avatar      func(cx *core.Scope, mxc func() id.ContentURIString, abbr func() string, colorIdx func() int, size, radius, fontSize core.Points) core.Node
}

func formatBitrate(bps float64) string {
	switch {
	case bps >= 1_000_000:
		return fmt.Sprintf("%.1f Mbps", bps/1_000_000)
	case bps >= 1_000:
		return fmt.Sprintf("%.0f kbps", bps/1_000)
	default:
		return fmt.Sprintf("%.0f bps", math.Max(bps, 0))
	}
}

func formatLossPct(has bool, pct float64) string {
	if !has {
		return "-"
	}
	return fmt.Sprintf("%.1f%%", math.Max(pct, 0))
}

func callPhaseTitle(cx *core.Scope, st state.ActiveCall) string {
	msgs := locales.For(cx)
	switch st.Phase {
	case state.CallConnecting:
		return msgs.CallConnecting()
	case state.CallReconnecting:
		return msgs.CallReconnecting()
	case state.CallFailed:
		return msgs.CallFailed()
	default:
		switch st.Quality {
		case state.CallQualityFair:
			return msgs.CallQualityFair()
		case state.CallQualityPoor:
			return msgs.CallQualityPoor()
		default:
			return msgs.CallQualityGood()
		}
	}
}

func callTopologyText(cx *core.Scope, topo rtc.CallTopology, relayOnly bool) string {
	switch topo {
	case rtc.CallTopologySFU:
		return locales.CallStatsTopologySFU(cx)
	case rtc.CallTopologyFullMesh:
		if relayOnly {
			return locales.CallStatsTopologyMesh(cx) + " (" + locales.CallStatsRelayed(cx) + ")"
		}
		return locales.CallStatsTopologyMesh(cx)
	case rtc.CallTopologyHybrid:
		return locales.CallStatsTopologyHybrid(cx)
	default:
		return ""
	}
}

func callEncryptionText(cx *core.Scope, enc rtc.CallEncryptionMode) string {
	switch enc {
	case rtc.CallEncryptionE2EE:
		return locales.CallStatsEncryptionE2EE(cx)
	case rtc.CallEncryptionDTLS:
		return locales.CallStatsEncryptionDTLS(cx)
	case rtc.CallEncryptionNone:
		return locales.CallStatsEncryptionNone(cx)
	default:
		return ""
	}
}

func callProtocolText(proto rtc.TransportProtocol) string {
	switch proto {
	case rtc.TransportProtocolUDP:
		return "UDP"
	case rtc.TransportProtocolTCP:
		return "TCP"
	default:
		return ""
	}
}

func callCandidateText(cx *core.Scope, kind rtc.ICECandidateKind) string {
	switch kind {
	case rtc.ICECandidateHost:
		return locales.CallStatsCandHost(cx)
	case rtc.ICECandidateServerReflexive:
		return locales.CallStatsCandSrflx(cx)
	case rtc.ICECandidatePeerReflexive:
		return locales.CallStatsCandPrflx(cx)
	case rtc.ICECandidateRelay:
		return locales.CallStatsCandRelay(cx)
	default:
		return ""
	}
}

func callCandidatePairText(cx *core.Scope, local, remote rtc.ICECandidateKind) string {
	l := callCandidateText(cx, local)
	r := callCandidateText(cx, remote)
	switch {
	case l != "" && r != "":
		if l == r {
			return l
		}
		return l + " -> " + r
	case l != "":
		return l
	default:
		return r
	}
}

func callHeaderSubtitle(cx *core.Scope, s rtc.CallStats) string {
	var parts []string
	if topo := callTopologyText(cx, s.Connection.Topology, s.Connection.RelayOnly); topo != "" {
		parts = append(parts, topo)
	}
	if proto := callProtocolText(s.Connection.Protocol); proto != "" {
		parts = append(parts, proto)
	}
	if s.Active {
		if enc := callEncryptionText(cx, s.Connection.Encryption); enc != "" {
			parts = append(parts, enc)
		}
	}
	return format.CompactList(cx, parts)
}

func callPrimarySFULabel(c rtc.CallConnectionStats) string {
	for _, sfu := range c.SFUs {
		if sfu.Publishing && sfu.Host != "" {
			if sfu.Region != "" {
				return sfu.Host + " (" + sfu.Region + ")"
			}
			return sfu.Host
		}
	}
	for _, sfu := range c.SFUs {
		if sfu.Host != "" {
			if sfu.Region != "" {
				return sfu.Host + " (" + sfu.Region + ")"
			}
			return sfu.Host
		}
	}
	return ""
}

func callTransportSummary(cx *core.Scope, c rtc.CallConnectionStats) string {
	var parts []string
	if pair := callCandidatePairText(cx, c.LocalCandidate, c.RemoteCandidate); pair != "" {
		parts = append(parts, pair)
	}
	if proto := callProtocolText(c.Protocol); proto != "" {
		parts = append(parts, proto)
	}
	if c.ProxyActive {
		parts = append(parts, locales.CallStatsViaProxy(cx))
	}
	return format.CompactList(cx, parts)
}

func callAudioFormatTitle(cx *core.Scope, audio rtc.CallAudioStats) string {
	var parts []string
	if audio.SampleRate > 0 {
		if audio.SampleRate%1000 == 0 {
			parts = append(parts, fmt.Sprintf("%d kHz", audio.SampleRate/1000))
		} else {
			parts = append(parts, fmt.Sprintf("%.1f kHz", float64(audio.SampleRate)/1000))
		}
	}
	if audio.Codec != "" {
		parts = append(parts, audio.Codec)
	}
	if len(parts) == 0 {
		return locales.CallStatsAudio(cx)
	}
	return strings.Join(parts, " ")
}

func callAudioSummarySubtitle(cx *core.Scope, audio rtc.CallAudioStats) string {
	var parts []string
	var proc []string
	if audio.EchoCancellation {
		proc = append(proc, locales.CallStatsAEC(cx))
	}
	if audio.NoiseSuppression {
		proc = append(proc, locales.CallStatsNS(cx))
	}
	if audio.AutoGainControl {
		proc = append(proc, locales.CallStatsAGC(cx))
	}
	if len(proc) > 0 {
		parts = append(parts, strings.Join(proc, " / "))
	} else if audio.SampleRate > 0 {
		parts = append(parts, locales.CallStatsOff(cx))
	}
	if audio.CaptureDrops > 0 {
		parts = append(parts, locales.CallStatsDropsCount(cx, int(audio.CaptureDrops)))
	}
	if audio.RenderUnderruns > 0 {
		parts = append(parts, locales.CallStatsUnderrunsCount(cx, int(audio.RenderUnderruns)))
	}
	return format.CompactList(cx, parts)
}

// callStatsStateIcon renders the call signal symbol or a spinner while connecting.
func (host Host) callStatsStateIcon(cx *core.Scope, bright func() bool) core.Node {
	return core.Show{
		When: func() bool {
			ph := host.Call().Phase
			return ph == state.CallConnecting || ph == state.CallReconnecting
		},
		Then: func(cx *core.Scope) core.Node {
			return nsui.Spinner{
				Size:      kit.Pt(cx, 14),
				LineWidth: kit.Pt(cx, 1.8),
				Tint:      func() core.Color { return kit.Roles(cx).TextSecondary },
			}
		},
		Else: func(cx *core.Scope) core.Node {
			return core.Icon{
				SVGFunc: func() *core.SVG {
					if host.Call().Phase == state.CallFailed {
						return lucide.TriangleAlert()
					}
					return host.QualityIcon()
				},
				StyleFunc: func() core.Style {
					p := kit.Roles(cx)
					st := host.Call()
					c := p.TextSecondary
					switch {
					case st.Phase == state.CallFailed:
						c = p.Danger
					case st.Quality == state.CallQualityPoor:
						c = p.Warning
					case st.Quality == state.CallQualityFair:
						c = p.TextMuted
					case bright != nil && bright():
						c = p.Text
					}
					return core.Style{FontSize: kit.Pt(cx, 15), Color: c, FlexShrink: core.NoShrink}
				},
			}
		},
	}
}

// callStatsButton renders the permanent .flat signal trigger that opens the
// live call status popover without introducing horizontal layout shift.
func (host Host) Button(cx *core.Scope, placement core.Placement, align core.Align, testID string) core.Node {
	open := core.NewSignal(cx, false)
	label := func() string { return callPhaseTitle(cx, host.Call()) }
	tooltip := func() string {
		st := host.Call()
		base := callPhaseTitle(cx, st)
		if st.Phase == state.CallConnected {
			host.Tick()
			if s := host.Stats(); s.Active && s.Network.HasRTT {
				return base + " (" + format.Latency(s.Network.RTTMs) + ")"
			}
		}
		return base
	}
	trigger := core.View{
		TestID:    testID,
		Role:      core.RoleButton,
		LabelFunc: label,
		Tooltip:   kit.Tooltip(tooltip),
		StyleFunc: func() core.Style {
			p := kit.Roles(cx)
			bg := core.Transparent
			if open.Get() {
				bg = p.Active
			}
			return core.Style{
				Width:          core.Pt(kit.Pt(cx, 28)),
				Height:         core.Pt(kit.Pt(cx, 28)),
				CornerRadius:   kit.Pt(cx, 7),
				Background:     bg,
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifyCenter,
				Cursor:         core.CursorPointer,
				FlexShrink:     core.NoShrink,
				Hover:          &core.Style{Background: p.Hover},
			}
		},
		Children: []core.Node{
			host.callStatsStateIcon(cx, open.Get),
		},
	}

	return base.Popover{
		Open:          open.Get,
		OnOpenChange:  func(v bool, _ base.Reason) { open.Set(v) },
		Placement:     placement,
		Align:         align,
		Offset:        kit.Pt(cx, 6),
		Margin:        kit.Pt(cx, 8),
		LabelFunc:     func() string { return locales.CallStatsTitle(cx) },
		StartingStyle: kit.PopoverEnterStyle(cx, kit.MotionFromBelow),
		EndingStyle:   kit.PopoverExitStyle(),
		PopupStyleFunc: func() core.Style {
			p := kit.Roles(cx)
			return core.Style{
				Width:        core.Pt(kit.Pt(cx, 308)),
				MaxWidth:     core.Pct(92),
				CornerRadius: kit.Pt(cx, 12),
				Background:   p.Popover,
				BorderWidth:  1,
				BorderColor:  p.Border,
				Color:        p.Text,
				FontFamily:   kit.OverlayFontFamily(cx),
				Overflow:     core.Hidden,
				Shadows:      []core.BoxShadow{{Offset: core.Point{Y: kit.Pt(cx, 6)}, Blur: kit.Pt(cx, 18), Color: p.Shadow}},
				Transition:   kit.TransitionPopover(),
			}
		},
		Trigger: trigger,
		Children: []core.Node{
			core.Show{
				When: open.Get,
				Then: func(cx *core.Scope) core.Node { return host.callStatsPopoverContent(cx, open) },
			},
		},
	}
}

// useLiveCallStats polls Controller.Stats() at 1 Hz only while cx is alive.
func (host Host) useLiveCallStats(cx *core.Scope) func() rtc.CallStats {
	snap := core.NewSignalFunc(cx, host.Stats(), func(rtc.CallStats, rtc.CallStats) bool { return false })
	timer := kit.NewScopeTimer(cx)
	var tick func()
	tick = func() {
		snap.Set(host.Stats())
		timer.After(time.Second, tick)
	}
	timer.After(time.Second, tick)
	cx.Effect(func() {
		_ = host.Call().Phase
		cx.Untrack(func() { snap.Set(host.Stats()) })
	})
	return snap.Get
}

func (host Host) callStatsPopoverContent(cx *core.Scope, open *core.Signal[bool]) core.Node {
	stats := host.useLiveCallStats(cx)
	p := func() theme.Roles { return kit.Roles(cx) }

	header := core.View{
		TestID: "call-stats-popover",
		Style:  core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 10), Padding: core.Edges{Left: kit.Pt(cx, 16), Top: kit.Pt(cx, 14), Right: kit.Pt(cx, 16), Bottom: kit.Pt(cx, 12)}},
		Children: []core.Node{
			core.View{
				Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: kit.Pt(cx, 2)},
				Children: []core.Node{
					core.View{
						Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 8)},
						Children: []core.Node{
							host.callStatsStateIcon(cx, func() bool { return true }),
							core.Text{
								ContentFunc: func() string { return callPhaseTitle(cx, host.Call()) },
								MaxLines:    1,
								StyleFunc: func() core.Style {
									return core.Style{FontSize: kit.Pt(cx, 14.5), FontWeight: core.FontWeightBold, Color: p().Text}
								},
							},
						},
					},
					core.Show{
						When: func() bool {
							st := host.Call()
							if st.Phase == state.CallFailed {
								return true
							}
							return callHeaderSubtitle(cx, stats()) != ""
						},
						Then: func(cx *core.Scope) core.Node {
							return core.Text{
								ContentFunc: func() string {
									st := host.Call()
									if st.Phase == state.CallFailed {
										return host.FailureText(cx, st)
									}
									return callHeaderSubtitle(cx, stats())
								},
								MaxLines: 2,
								StyleFunc: func() core.Style {
									c := p().TextMuted
									if host.Call().Phase == state.CallFailed {
										c = p().Danger
									}
									return core.Style{FontSize: kit.Pt(cx, 12), Color: c}
								},
							}
						},
					},
				},
			},
		},
	}

	latency := host.callStatsMetric(cx,
		func() string { return locales.ConnLatency(cx) },
		func() string {
			n := stats().Network
			if n.HasRTT {
				return format.Latency(n.RTTMs)
			}
			return locales.ConnMeasuring(cx)
		},
		func() string {
			n := stats().Network
			if n.HasJitter {
				return locales.CallStatsJitterShort(cx, format.Latency(n.JitterMs))
			}
			return ""
		},
		func() []float64 { return stats().Network.RTTHistoryMs },
		func() core.Color { return p().Accent },
		kit.Pt(cx, 32),
	)

	bitrate := host.callStatsMetric(cx,
		func() string { return locales.CallStatsBitrate(cx) },
		func() string {
			n := stats().Network
			return "↓ " + formatBitrate(n.RxBitrateBps) + "  ↑ " + formatBitrate(n.TxBitrateBps)
		},
		nil,
		func() []float64 {
			n := stats().Network
			count := max(len(n.RxBitrateHistory), len(n.TxBitrateHistory))
			out := make([]float64, count)
			for i := range count {
				var v float64
				if i < len(n.RxBitrateHistory) {
					v += n.RxBitrateHistory[i]
				}
				if i < len(n.TxBitrateHistory) {
					v += n.TxBitrateHistory[i]
				}
				out[i] = v
			}
			return out
		},
		func() core.Color { return p().Info },
		kit.Pt(cx, 32),
	)

	lossAndTotals := core.View{
		Style: core.Style{Padding: core.Edges{Left: kit.Pt(cx, 16), Top: kit.Pt(cx, 4), Right: kit.Pt(cx, 16), Bottom: kit.Pt(cx, 12)}, Gap: kit.Pt(cx, 4)},
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignBaseline, JustifyContent: core.JustifySpaceBetween, Gap: kit.Pt(cx, 8)},
				Children: []core.Node{
					core.Text{
						ContentFunc: func() string { return locales.CallStatsPacketLoss(cx) },
						StyleFunc: func() core.Style {
							return core.Style{FontSize: kit.Pt(cx, 12), FontWeight: core.FontWeightMedium, Color: p().TextSecondary}
						},
					},
					core.Text{
						ContentFunc: func() string {
							n := stats().Network
							return "↓ " + formatLossPct(n.HasRxLoss, n.RxLossPct) + "  ↑ " + formatLossPct(n.HasTxLoss, n.TxLossPct)
						},
						MaxLines: 1,
						StyleFunc: func() core.Style {
							n := stats().Network
							c := p().Text
							if n.HasRxLoss || n.HasTxLoss {
								worst := math.Max(n.RxLossPct, n.TxLossPct)
								switch {
								case worst > 5:
									c = p().Danger
								case worst > 2:
									c = p().Warning
								}
							}
							return core.Style{FontSize: kit.Pt(cx, 12.5), FontWeight: core.FontWeightSemibold, Color: c, FontVariant: core.FontTabularNums}
						},
					},
				},
			},
			core.Text{
				ContentFunc: func() string {
					n := stats().Network
					return locales.ConnTotals(cx, format.ByteSize(int64(n.RxBytes)), format.ByteSize(int64(n.TxBytes)))
				},
				StyleFunc: func() core.Style {
					return core.Style{FontSize: kit.Pt(cx, 11.5), Color: p().TextSubtle, FontVariant: core.FontTabularNums}
				},
			},
		},
	}

	connRow := host.callStatsSummaryRow(cx,
		core.Icon{
			SVGFunc: func() *core.SVG {
				switch stats().Connection.Topology {
				case rtc.CallTopologySFU, rtc.CallTopologyHybrid:
					return lucide.Server()
				case rtc.CallTopologyFullMesh:
					return lucide.Globe()
				default:
					return lucide.Network()
				}
			},
			StyleFunc: func() core.Style {
				return core.Style{FontSize: kit.Pt(cx, 15), Color: p().TextSecondary, FlexShrink: core.NoShrink}
			},
		},
		func() string {
			c := stats().Connection
			if host := callPrimarySFULabel(c); host != "" {
				return host
			}
			if topo := callTopologyText(cx, c.Topology, c.RelayOnly); topo != "" {
				return topo
			}
			return locales.CallStatsConnection(cx)
		},
		func() string { return callTransportSummary(cx, stats().Connection) },
	)

	audioRow := host.callStatsSummaryRow(cx,
		core.Icon{
			SVG: lucide.AudioLines(),
			StyleFunc: func() core.Style {
				return core.Style{FontSize: kit.Pt(cx, 15), Color: p().TextSecondary, FlexShrink: core.NoShrink}
			},
		},
		func() string { return callAudioFormatTitle(cx, stats().Audio) },
		func() string { return callAudioSummarySubtitle(cx, stats().Audio) },
	)

	detailsRow := kit.WithTestID(
		kit.ActionRow(cx,
			func() string { return locales.CallStatsDetails(cx) },
			nil,
			kit.RowTrailingIcon(cx, core.Icon{
				SVG:       lucide.ChevronRight(),
				StyleFunc: func() core.Style { return core.Style{FontSize: kit.Pt(cx, 15), Color: p().TextSecondary} },
			}),
			host.WhileInCall(cx, func() {
				open.Set(false)
				host.OpenDialog()
			}),
		),
		"call-stats-open-details",
	)

	return core.View{
		Children: []core.Node{
			header,
			core.Show{
				When: func() bool { return host.Call().Phase == state.CallConnected },
				Then: func(cx *core.Scope) core.Node {
					return core.View{
						Children: []core.Node{
							kit.Hairline(),
							core.View{Style: core.Style{Padding: core.Edges{Top: kit.Pt(cx, 4)}}, Children: []core.Node{latency, bitrate}},
							lossAndTotals,
							kit.Hairline(),
							connRow,
							kit.Hairline(),
							audioRow,
						},
					}
				},
			},
			core.Show{
				When: func() bool { return host.Call().Active() },
				Then: func(cx *core.Scope) core.Node {
					return core.View{
						Children: []core.Node{
							kit.Hairline(),
							detailsRow,
						},
					}
				},
			},
		},
	}
}

func (host Host) callStatsSummaryRow(cx *core.Scope, icon core.Node, title, subtitle func() string) core.Node {
	p := func() theme.Roles { return kit.Roles(cx) }
	return core.View{
		Style: core.Style{
			Direction:  core.Row,
			AlignItems: core.AlignCenter,
			Gap:        kit.Pt(cx, 10),
			Padding:    kit.EdgesXY(kit.Pt(cx, 16), kit.Pt(cx, 9)),
		},
		Children: []core.Node{
			icon,
			core.View{
				Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: kit.Pt(cx, 2)},
				Children: []core.Node{
					core.Text{
						ContentFunc: title,
						MaxLines:    1,
						StyleFunc: func() core.Style {
							return core.Style{FontSize: kit.Pt(cx, 13), FontWeight: core.FontWeightMedium, Color: p().Text}
						},
					},
					core.Show{
						When: func() bool { return subtitle != nil && subtitle() != "" },
						Then: func(*core.Scope) core.Node {
							return core.Text{
								ContentFunc: subtitle,
								MaxLines:    1,
								StyleFunc: func() core.Style {
									return core.Style{FontSize: kit.Pt(cx, 11.5), Color: p().TextMuted, FontVariant: core.FontTabularNums}
								},
							}
						},
					},
				},
			},
		},
	}
}

// callStatsMetric renders a label, live value, optional secondary caption, and sparkline.
func (host Host) callStatsMetric(
	cx *core.Scope,
	label, value, sub func() string,
	history func() []float64,
	tone func() core.Color,
	height core.Points,
) core.Node {
	p := func() theme.Roles { return kit.Roles(cx) }
	ys := func() []float64 {
		h := history()
		if len(h) < 2 {
			return []float64{0, 0}
		}
		return h
	}
	return core.View{
		Style: core.Style{Padding: core.Edges{Left: kit.Pt(cx, 16), Top: kit.Pt(cx, 8), Right: kit.Pt(cx, 16), Bottom: kit.Pt(cx, 8)}, Gap: kit.Pt(cx, 6)},
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignBaseline, JustifyContent: core.JustifySpaceBetween, Gap: kit.Pt(cx, 8)},
				Children: []core.Node{
					core.Text{
						ContentFunc: label,
						StyleFunc: func() core.Style {
							return core.Style{FontSize: kit.Pt(cx, 12.5), FontWeight: core.FontWeightMedium, Color: p().TextSecondary}
						},
					},
					core.View{
						Style: core.Style{Direction: core.Row, AlignItems: core.AlignBaseline, Gap: kit.Pt(cx, 6), FlexShrink: core.NoShrink},
						Children: []core.Node{
							core.Show{
								When: func() bool { return sub != nil && sub() != "" },
								Then: func(*core.Scope) core.Node {
									return core.Text{
										ContentFunc: sub,
										MaxLines:    1,
										StyleFunc: func() core.Style {
											return core.Style{FontSize: kit.Pt(cx, 11.5), Color: p().TextMuted, FontVariant: core.FontTabularNums}
										},
									}
								},
							},
							core.Text{
								ContentFunc: value,
								MaxLines:    1,
								StyleFunc: func() core.Style {
									return core.Style{FontSize: kit.Pt(cx, 13), FontWeight: core.FontWeightSemibold, Color: p().Text, FontVariant: core.FontTabularNums}
								},
							},
						},
					},
				},
			},
			plot.Plot{
				Y:       ys,
				NoHover: true,
				YScale:  func() plot.Scale { return plot.LinearScale(0, math.Max(slices.Max(ys())*1.15, 1)) },
				LabelFunc: func() string {
					return label() + ": " + value()
				},
				Style: core.Style{Height: core.Pt(height)},
				Children: []core.Node{
					plot.Area{BackgroundStyleFunc: func() core.Style {
						c := tone()
						return core.Style{Gradients: []core.Gradient{{Angle: 180, Stops: []core.ColorStop{{Color: nsui.Alpha(c, 0.18)}, {Color: nsui.Alpha(c, 0)}}}}}
					}, HoverDotStyle: core.Style{Display: core.DisplayNone}},
					plot.Line{StyleFunc: func() core.Style { return core.Style{Stroke: core.PaintColor(tone()), StrokeWidth: kit.Pt(cx, 1.5)} }},
				},
			},
		},
	}
}
