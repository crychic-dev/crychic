// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package serverinfo shows what a homeserver supports and how it is reached.
package serverinfo

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/matrix"
	"crychic/internal/matrix/calls"
	"crychic/internal/matrix/conn"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/theme"
	"crychic/internal/ui/format"
	"crychic/internal/ui/kit"
)

// FetchFunc reads what serverName offers, or the account's own server for "".
type FetchFunc func(ctx context.Context, serverName string) (matrix.ServerInfo, error)

// Host is what the page needs from the window that shows it.
type Host struct {
	// Fetcher returns the fetch of the current account. It runs on the UI
	// goroutine, because the account can change while a request is running.
	Fetcher func() FetchFunc
	// ConnectionStatus reports the security of the connection to a homeserver
	// and subscribes the caller to its changes.
	ConnectionStatus func(homeserverURL string) conn.HomeserverTLSStatus
	ErrorText        func(err error) string
	Toast            func(text string)
	OpenSource       func(title, body string)
	UserPill         func(cx *core.Scope, user id.UserID) core.Node
}

// View holds the server page state. The expanded flags outlive a
// refresh, so reloading never collapses a list the user opened.
type View struct {
	cx   *core.Scope
	host Host
	// serverName is the server shown, or "" for the account's own.
	serverName        string
	info              *core.Signal[*matrix.ServerInfo]
	loading           *core.Signal[bool]
	err               *core.Signal[string]
	specExpanded      *core.Signal[bool]
	featuresExpanded  *core.Signal[bool]
	endpointsExpanded *core.Signal[bool]
}

func New(cx *core.Scope, host Host) *View {
	return &View{
		cx:                cx,
		host:              host,
		info:              core.NewSignal[*matrix.ServerInfo](cx, nil),
		loading:           core.NewSignal(cx, false),
		err:               core.NewSignal(cx, ""),
		specExpanded:      core.NewSignal(cx, false),
		featuresExpanded:  core.NewSignal(cx, false),
		endpointsExpanded: core.NewSignal(cx, false),
	}
}

// Reset points the view at another server and forgets the previous one.
func (v *View) Reset(serverName string) {
	v.serverName = serverName
	v.info.Set(nil)
	v.err.Set("")
	v.loading.Set(false)
	v.specExpanded.Set(false)
	v.featuresExpanded.Set(false)
	v.endpointsExpanded.Set(false)
}

func (v *View) Loading() bool { return v.loading.Get() }

// Refresh reloads the page in the background and keeps the
// previous details on screen until the new ones arrive.
func (v *View) Refresh() {
	if v.loading.GetUntracked() {
		return
	}
	v.loading.Set(true)
	serverName := v.serverName
	fetch := v.host.Fetcher()
	go func() {
		info, err := fetch(context.Background(), serverName)
		v.cx.Post(func() {
			if v.serverName != serverName {
				return
			}
			v.loading.Set(false)
			if err != nil {
				v.err.Set(v.host.ErrorText(err))
				return
			}
			v.err.Set("")
			v.info.Set(&info)
		})
	}()
}

// Bindings may run once more while reset removes the details from the page.
func (v *View) current() *matrix.ServerInfo {
	if info := v.info.Get(); info != nil {
		return info
	}
	return &matrix.ServerInfo{}
}

func (v *View) local() bool {
	info := v.info.Get()
	return info != nil && !info.Remote
}

func (v *View) Page(cx *core.Scope) core.Node {
	ready := core.NewMemo(cx, func() bool { return v.info.Get() != nil })
	showSpinner := kit.DelayedIndicator(cx, func() bool {
		return !ready.Get() && v.err.Get() == ""
	})
	return core.View{
		Style: core.Style{Padding: core.Edges{Left: kit.Pt(cx, 20), Top: kit.Pt(cx, 4), Right: kit.Pt(cx, 20), Bottom: kit.Pt(cx, 20)}},
		Children: []core.Node{
			core.Show{
				When: ready.Get,
				Then: func(cx *core.Scope) core.Node {
					return core.View{
						Style: core.Style{Gap: kit.Pt(cx, 18)},
						Children: []core.Node{
							v.findingsGroup(cx),
							v.overviewGroup(cx),
							v.authGroup(cx),
							v.supportGroup(cx),
							v.rtcGroup(cx),
							core.Show{
								When: v.local,
								Then: func(cx *core.Scope) core.Node { return v.capabilitiesGroup(cx) },
							},
							v.protocolGroup(cx),
							v.endpointsGroup(cx),
						},
					}
				},
			},
			core.Show{
				When: func() bool { return !ready.Get() && v.err.Get() != "" },
				Then: func(*core.Scope) core.Node {
					return core.Text{
						ContentFunc: v.err.Get,
						Style:       core.Style{FontSize: kit.Pt(cx, 13), Color: theme.ColorDanger},
					}
				},
			},
			core.Show{
				When: showSpinner,
				Then: func(*core.Scope) core.Node {
					return core.View{
						Style: core.Style{Padding: core.All(kit.Pt(cx, 32)), AlignItems: core.AlignCenter},
						Children: []core.Node{
							nsui.Spinner{Size: kit.Pt(cx, 22), LineWidth: kit.Pt(cx, 2.5), Tint: func() core.Color { return kit.Roles(cx).Accent }},
						},
					}
				},
			},
		},
	}
}

// Keep the optional row and its divider in the preceding FormSection slot.
func rowWithExtra(row core.Node, when func() bool, extra func(*core.Scope) core.Node) core.Node {
	return core.View{Children: []core.Node{
		row,
		core.Show{
			When: when,
			Then: func(cx *core.Scope) core.Node { return core.Group{kit.Hairline(), extra(cx)} },
		},
	}}
}

// findingsGroup lists what the server's answers suggest will be
// missing or unreliable, one row per affected feature. A healthy server
// shows nothing, since the groups below already describe it.
func (v *View) findingsGroup(cx *core.Scope) core.Node {
	type issue struct {
		first    mxmodel.ServerFinding
		detail   string
		endpoint matrix.ServerEndpoint
	}
	issues := core.NewMemoFunc(cx, func() []issue {
		info := v.current()
		findings := matrix.DiagnoseServer(info)
		var rows []issue
		for len(findings) > 0 {
			first := findings[0]
			var causes []string
			for len(findings) > 0 && findings[0].Feature == first.Feature && findings[0].Severity == first.Severity {
				causes = append(causes, findingCause(cx, findings[0].Cause))
				findings = findings[1:]
			}
			row := issue{first: first, detail: strings.Join(causes, "\n")}
			if first.Endpoint >= 0 {
				row.endpoint = info.Endpoints[first.Endpoint]
			}
			rows = append(rows, row)
		}
		return rows
	}, slices.Equal)
	row := func(cx *core.Scope, item func() issue, index func() int) core.Node {
		first := item().first
		var suffix core.Node
		var onPress func()
		if first.Endpoint >= 0 {
			suffix, onPress = v.sourceAction(cx, func() matrix.ServerEndpoint { return item().endpoint })
		}
		icon, color := lucide.TriangleAlert(), theme.ColorWarning
		if first.Severity == mxmodel.ServerFindingUnavailable {
			icon, color = lucide.CircleAlert(), theme.ColorDanger
		}
		prefix := core.Icon{
			SVG:   icon,
			Style: core.Style{FontSize: kit.Pt(cx, 17), Color: color, FlexShrink: core.NoShrink},
		}
		return core.Group{
			core.Show{
				When: func() bool { return index() > 0 },
				Then: func(*core.Scope) core.Node { return kit.Hairline() },
			},
			kit.PrefixedActionRow(cx, prefix,
				func() string { return findingTitle(cx, first) },
				func() string { return item().detail }, suffix, onPress),
		}
	}
	return core.Show{
		When: func() bool { return len(issues.Get()) > 0 },
		Then: func(cx *core.Scope) core.Node {
			return kit.PreferencesGroup(cx, func() string { return locales.SettingsServerGroupFindings(cx) }, nil,
				core.Each(issues.Get, func(i issue) mxmodel.ServerFinding { return i.first }, row))
		},
	}
}

func findingTitle(cx *core.Scope, f mxmodel.ServerFinding) string {
	switch f.Feature {
	case mxmodel.ServerFeatureCalls:
		if f.Severity == mxmodel.ServerFindingUnavailable {
			return locales.SettingsServerFindingCallsUnavailable(cx)
		}
		return locales.SettingsServerFindingCallsDegraded(cx)
	case mxmodel.ServerFeatureSync:
		return locales.SettingsServerFindingSyncDegraded(cx)
	}
	return ""
}

func findingCause(cx *core.Scope, c mxmodel.ServerFindingCause) string {
	switch c {
	case mxmodel.CauseNoCallSignaling:
		return locales.SettingsServerCauseNoCallSignaling(cx)
	case mxmodel.CauseNoCallMedia:
		return locales.SettingsServerCauseNoCallMedia(cx)
	case mxmodel.CauseNoStickyEvents:
		return locales.SettingsServerCauseNoStickyEvents(cx)
	case mxmodel.CauseNoDelayedEvents:
		return locales.SettingsServerCauseNoDelayedEvents(cx)
	case mxmodel.CauseNoSlidingSync:
		return locales.SettingsServerCauseNoSlidingSync(cx)
	}
	return ""
}

func (v *View) overviewGroup(cx *core.Scope) core.Node {
	serverName := func() string { return v.current().ServerName }
	homeserver := func() string { return v.current().HomeserverURL }
	software := func() string {
		sw := v.current().Software
		if sw == nil {
			return locales.SettingsServerUnknown(cx)
		}
		return strings.TrimSpace(sw.Name + " " + sw.Version)
	}
	federationHost := func() string {
		if host := v.current().FederationHost; host != "" {
			return host
		}
		return locales.SettingsServerUnknown(cx)
	}
	identityServer := func() string {
		discovery := v.current().Discovery
		switch {
		case discovery == nil:
			return locales.SettingsServerUnknown(cx)
		case discovery.IdentityServer == "":
			return locales.SettingsServerNone(cx)
		}
		return discovery.IdentityServer
	}
	connection := func() string {
		switch v.host.ConnectionStatus(homeserver()) {
		case conn.HomeserverPlainHTTP:
			return locales.SettingsServerConnectionPlain(cx)
		case conn.HomeserverTLSUnconfirmed:
			return locales.SettingsServerCertificatePending(cx)
		case conn.HomeserverTLSVerified:
			return locales.SettingsServerConnectionEncrypted(cx)
		case conn.HomeserverTLSCertificateError:
			return locales.SettingsServerCertificateError(cx)
		default:
			return locales.SettingsServerUnknown(cx)
		}
	}
	hostRow := kit.MonoActionRow(cx,
		func() string { return locales.SettingsHomeserver(cx) }, homeserver,
		kit.CopyButton(cx, func() string { return locales.SettingsCopyHomeserver(cx) }, func() {
			cx.SetClipboard(homeserver())
			v.host.Toast(locales.SettingsCopiedHomeserver(cx))
		}), nil,
	)
	return kit.PreferencesGroup(cx, func() string { return locales.SettingsServerGroupOverview(cx) }, nil,
		kit.MonoActionRow(cx,
			func() string { return locales.SettingsServerName(cx) }, serverName,
			kit.CopyButton(cx, func() string { return locales.SettingsServerCopyName(cx) }, func() {
				cx.SetClipboard(serverName())
				v.host.Toast(locales.SettingsServerCopiedName(cx))
			}), nil,
		),
		rowWithExtra(hostRow, v.local, func(cx *core.Scope) core.Node {
			return kit.ActionRow(cx, func() string { return locales.SettingsServerConnection(cx) }, connection, nil, nil)
		}),
		kit.MonoActionRow(cx, func() string { return locales.SettingsServerFederationHost(cx) }, federationHost, nil, nil),
		kit.MonoActionRow(cx, func() string { return locales.SettingsServerSoftware(cx) }, software, nil, nil),
		kit.MonoActionRow(cx, func() string { return locales.SettingsServerIdentityServer(cx) }, identityServer, nil, nil),
	)
}

func (v *View) protocolGroup(cx *core.Scope) core.Node {
	specSummary := func() string {
		versions := v.current().Versions
		if versions == nil {
			return locales.SettingsServerUnknown(cx)
		}
		if len(versions.Spec) == 0 {
			return locales.SettingsServerNone(cx)
		}
		return versions.Spec[0]
	}
	featureSummary := func() string {
		versions := v.current().Versions
		if versions == nil {
			return locales.SettingsServerUnknown(cx)
		}
		return locales.SettingsServerFeatureCount(cx, len(versions.UnstableFeatures))
	}
	spec := func() []string {
		if versions := v.current().Versions; versions != nil {
			return versions.Spec
		}
		return nil
	}
	features := func() []string {
		if versions := v.current().Versions; versions != nil {
			return versions.UnstableFeatures
		}
		return nil
	}
	return kit.PreferencesGroup(cx, func() string { return locales.SettingsServerGroupProtocol(cx) }, nil,
		expanderRow(func() string { return locales.SettingsServerSpecVersions(cx) }, specSummary,
			func() bool { return len(spec()) > 1 }, func() string { return strings.Join(spec(), ", ") }, v.specExpanded),
		expanderRow(func() string { return locales.SettingsServerUnstableFeatures(cx) }, featureSummary,
			func() bool { return len(features()) > 0 }, func() string { return strings.Join(features(), "\n") }, v.featuresExpanded),
	)
}

func toggleRow(cx *core.Scope, title, summary func() string, expanded *core.Signal[bool]) core.Node {
	return kit.ActionRow(cx, title, summary,
		kit.RowTrailingIcon(cx, core.Icon{
			SVGFunc: func() *core.SVG {
				if expanded.Get() {
					return lucide.ChevronUp()
				}
				return lucide.ChevronDown()
			},
			Style: core.Style{FontSize: kit.Pt(cx, 16), Color: theme.ColorTextMuted},
		}),
		func() { expanded.Set(!expanded.GetUntracked()) },
	)
}

func expanderRow(title, summary func() string, expandable func() bool, body func() string, expanded *core.Signal[bool]) core.Node {
	return core.Show{
		When: expandable,
		Then: func(cx *core.Scope) core.Node {
			row := toggleRow(cx, title, summary, expanded)
			return rowWithExtra(row, expanded.Get, func(*core.Scope) core.Node {
				return core.View{
					Style: core.Style{Padding: kit.EdgesXY(kit.Pt(cx, 14), kit.Pt(cx, 10))},
					Children: []core.Node{core.Text{
						ContentFunc: body,
						Selectable:  core.SelectableOn,
						Style:       core.Style{FontSize: kit.Pt(cx, 12), Color: theme.ColorTextMuted},
						StyleFunc:   func() core.Style { return core.Style{FontFamily: kit.MonoFontFamily(cx)} },
					}},
				}
			})
		},
		Else: func(cx *core.Scope) core.Node { return kit.ActionRow(cx, title, summary, nil, nil) },
	}
}

// valueRow renders a row with a short value trailing the title.
func valueRow(cx *core.Scope, title, value func() string) core.Node {
	return kit.ActionRow(cx, title, nil, core.Text{
		ContentFunc: value,
		MaxLines:    1,
		Style:       core.Style{FontSize: kit.Pt(cx, 13), Color: theme.ColorTextSecondary, FlexShrink: core.NoShrink},
	}, nil)
}

func (v *View) capabilitiesGroup(cx *core.Scope) core.Node {
	allowed := func(get func(*mxmodel.ServerCapabilityInfo) bool) func() string {
		return func() string {
			caps := v.current().Capabilities
			if caps == nil {
				return locales.SettingsServerUnknown(cx)
			}
			if get(caps) {
				return locales.SettingsServerAllowed(cx)
			}
			return locales.SettingsServerNotAllowed(cx)
		}
	}
	forget := func() string {
		caps := v.current().Capabilities
		if caps == nil {
			return locales.SettingsServerUnknown(cx)
		}
		if caps.ForgetForcedUponLeave {
			return locales.SettingsServerEnabled(cx)
		}
		return locales.SettingsServerDisabled(cx)
	}
	defaultVersion := func() string {
		caps := v.current().Capabilities
		if caps == nil {
			return locales.SettingsServerUnknown(cx)
		}
		if caps.DefaultRoomVersion == "" {
			return locales.SettingsServerNone(cx)
		}
		return caps.DefaultRoomVersion
	}
	uploadLimit := func() string {
		if caps := v.current().Capabilities; caps != nil && caps.UploadSizeLimit > 0 {
			return format.ByteSize(caps.UploadSizeLimit)
		}
		return locales.SettingsServerUnknown(cx)
	}
	type versionLists struct{ stable, unstable string }
	versions := core.NewMemo(cx, func() versionLists {
		caps := v.current().Capabilities
		if caps == nil {
			return versionLists{stable: locales.SettingsServerUnknown(cx)}
		}
		var stable, unstable []string
		for _, rv := range caps.RoomVersions {
			if rv.Stable {
				stable = append(stable, rv.Version)
			} else {
				unstable = append(unstable, rv.Version)
			}
		}
		lists := versionLists{stable: strings.Join(stable, ", "), unstable: strings.Join(unstable, ", ")}
		if lists.stable == "" {
			lists.stable = locales.SettingsServerNone(cx)
		}
		return lists
	})
	stableRow := kit.ActionRow(cx, func() string { return locales.SettingsServerStableRoomVersions(cx) },
		func() string { return versions.Get().stable }, nil, nil)
	return kit.PreferencesGroup(cx, func() string { return locales.SettingsServerGroupCapabilities(cx) }, nil,
		valueRow(cx, func() string { return locales.SettingsServerDefaultRoomVersion(cx) }, defaultVersion),
		rowWithExtra(stableRow, func() bool { return versions.Get().unstable != "" }, func(cx *core.Scope) core.Node {
			return kit.ActionRow(cx, func() string { return locales.SettingsServerUnstableRoomVersions(cx) },
				func() string { return versions.Get().unstable }, nil, nil)
		}),
		valueRow(cx, func() string { return locales.SettingsServerUploadLimit(cx) }, uploadLimit),
		valueRow(cx, func() string { return locales.SettingsServerChangePassword(cx) }, allowed(func(c *mxmodel.ServerCapabilityInfo) bool { return c.ChangePassword })),
		valueRow(cx, func() string { return locales.SettingsServerChangeDisplayName(cx) }, allowed(func(c *mxmodel.ServerCapabilityInfo) bool { return c.SetDisplayName })),
		valueRow(cx, func() string { return locales.SettingsServerChangeAvatar(cx) }, allowed(func(c *mxmodel.ServerCapabilityInfo) bool { return c.SetAvatar })),
		valueRow(cx, func() string { return locales.SettingsServerChangeThreePID(cx) }, allowed(func(c *mxmodel.ServerCapabilityInfo) bool { return c.ThreePIDChanges })),
		valueRow(cx, func() string { return locales.SettingsServerAutoForgetOnLeave(cx) }, forget),
	)
}

func (v *View) rtcGroup(cx *core.Scope) core.Node {
	status := func(known, enabled bool) string {
		if !known {
			return locales.SettingsServerUnknown(cx)
		}
		if enabled {
			return locales.SettingsServerEnabled(cx)
		}
		return locales.SettingsServerNotAdvertised(cx)
	}
	signaling := func() string {
		info := v.current()
		if info.Versions == nil {
			return locales.SettingsServerUnknown(cx)
		}
		switch info.RTC.Support.API {
		case calls.RTCStable:
			return locales.SettingsServerStandard(cx)
		case calls.RTCUnstable:
			return locales.SettingsServerExperimental(cx)
		default:
			return locales.SettingsServerNotAdvertised(cx)
		}
	}
	sticky := func() string {
		info := v.current()
		return status(info.Versions != nil, !slices.Contains(info.RTC.Support.Missing, calls.RTCFeatureStickyEvents))
	}
	delayed := func() string {
		info := v.current()
		return status(info.Capabilities != nil && info.Versions != nil, info.RTC.Support.Delayed.Available())
	}
	media := func() string {
		rtc := v.current().RTC
		if !rtc.MediaChecked {
			return locales.SettingsServerUnknown(cx)
		}
		if len(rtc.Media) == 0 {
			return locales.SettingsServerNone(cx)
		}
		return locales.SettingsServerDiscovered(cx)
	}
	stickyRow := valueRow(cx, func() string { return locales.DetailsStickyEvents(cx) }, sticky)
	return kit.PreferencesGroup(cx, func() string { return locales.SettingsServerGroupCalls(cx) }, nil,
		valueRow(cx, func() string { return locales.SettingsServerSignaling(cx) }, signaling),
		rowWithExtra(stickyRow, v.local, func(cx *core.Scope) core.Node {
			delayedRow := valueRow(cx, func() string { return locales.SettingsServerDelayed(cx) }, delayed)
			return rowWithExtra(delayedRow, func() bool { return v.current().RTC.Support.API != calls.RTCUnsupported }, func(cx *core.Scope) core.Node {
				return valueRow(cx, func() string { return locales.SettingsServerCallMedia(cx) }, media)
			})
		}),
	)
}

func (v *View) authGroup(cx *core.Scope) core.Node {
	methods := func() string {
		auth := v.current().Auth
		if auth == nil {
			return locales.SettingsServerUnknown(cx)
		}
		var names []string
		if auth.OAuth {
			names = append(names, locales.SettingsServerLoginOAuth(cx))
		}
		if auth.SSO {
			names = append(names, locales.SettingsServerLoginSSO(cx))
		}
		if auth.Password {
			names = append(names, locales.SettingsServerLoginPassword(cx))
		}
		if len(names) == 0 {
			return locales.SettingsServerNone(cx)
		}
		return format.CompactList(cx, names)
	}
	manageURL := func() string {
		if auth := v.current().Auth; auth != nil {
			return auth.AccountManagementURL
		}
		return ""
	}
	login := kit.ActionRow(cx, func() string { return locales.SettingsServerLoginMethods(cx) }, methods, nil, nil)
	return kit.PreferencesGroup(cx, func() string { return locales.SettingsServerGroupAuth(cx) }, nil,
		rowWithExtra(login, func() bool { return manageURL() != "" }, func(cx *core.Scope) core.Node {
			return kit.MonoActionRow(cx, func() string { return locales.SettingsServerManageAccount(cx) },
				manageURL, kit.ExternalLinkIcon(cx), func() { cx.OpenURL(manageURL(), nil) })
		}),
	)
}

func contactRoleLabel(cx *core.Scope, role string) string {
	switch role {
	case mxmodel.ServerContactRoleAdmin:
		return locales.SettingsServerRoleAdmin(cx)
	case mxmodel.ServerContactRoleSecurity:
		return locales.SettingsServerRoleSecurity(cx)
	}
	return role
}

func (v *View) supportGroup(cx *core.Scope) core.Node {
	// A contact can have two actions, and the document may repeat a contact.
	type entry struct {
		index       int
		role        string
		user        id.UserID
		email, page string
	}
	entries := func() []entry {
		var rows []entry
		if support := v.current().Support; support != nil {
			for _, c := range support.Contacts {
				if c.MatrixID != "" {
					rows = append(rows, entry{index: len(rows), role: c.Role, user: c.MatrixID})
				}
				if c.Email != "" {
					rows = append(rows, entry{index: len(rows), role: c.Role, email: c.Email})
				}
			}
			if support.SupportPage != "" {
				rows = append(rows, entry{index: len(rows), page: support.SupportPage})
			}
		}
		return rows
	}
	items := core.NewMemoFunc(cx, entries, slices.Equal)
	row := func(cx *core.Scope, item func() entry, _ func() int) core.Node {
		e := item()
		label := func() string { return contactRoleLabel(cx, e.role) }
		var action core.Node
		switch {
		case e.user != "":
			action = kit.ActionRow(cx, label, nil,
				v.host.UserPill(cx, e.user), nil)
		case e.email != "":
			action = kit.MonoActionRow(cx, label, func() string { return e.email },
				kit.RowTrailingIcon(cx, core.Icon{
					SVG:   lucide.Mail(),
					Style: core.Style{FontSize: kit.Pt(cx, 15), Color: theme.ColorTextSecondary},
				}),
				func() { cx.OpenURL("mailto:"+e.email, nil) })
		default:
			action = kit.MonoActionRow(cx, func() string { return locales.SettingsServerSupportPage(cx) },
				func() string { return e.page }, kit.ExternalLinkIcon(cx), func() { cx.OpenURL(e.page, nil) })
		}
		if e.index == 0 {
			return action
		}
		return core.Group{kit.Hairline(), action}
	}
	return kit.PreferencesGroup(cx, func() string { return locales.SettingsServerGroupSupport(cx) }, nil,
		core.Show{
			When: func() bool { return len(items.Get()) > 0 },
			Then: func(*core.Scope) core.Node { return core.Each(items.Get, func(e entry) entry { return e }, row) },
			Else: func(cx *core.Scope) core.Node {
				return valueRow(cx, func() string { return locales.SettingsServerContacts(cx) }, func() string {
					if v.current().Support == nil {
						return locales.SettingsServerUnknown(cx)
					}
					return locales.SettingsServerNone(cx)
				})
			},
		},
	)
}

func (v *View) sourceAction(cx *core.Scope, endpoint func() matrix.ServerEndpoint) (core.Node, func()) {
	suffix := kit.RowTrailingIcon(cx, core.Icon{
		SVG:   lucide.ChevronRight(),
		Style: core.Style{FontSize: kit.Pt(cx, 15), Color: theme.ColorTextSecondary},
	})
	return suffix, func() {
		e := endpoint()
		v.host.OpenSource(e.Path, cmp.Or(e.Body, e.Err))
	}
}

func (v *View) endpointsGroup(cx *core.Scope) core.Node {
	type endpointKey struct {
		path    string
		canOpen bool
	}
	key := func(e matrix.ServerEndpoint) endpointKey {
		return endpointKey{path: e.Path, canOpen: e.Body != "" || e.Err != ""}
	}
	endpoints := func() []matrix.ServerEndpoint {
		if !v.endpointsExpanded.Get() {
			return nil
		}
		return v.current().Endpoints
	}
	row := func(cx *core.Scope, item func() matrix.ServerEndpoint, _ func() int) core.Node {
		var suffix core.Node
		var onPress func()
		if key(item()).canOpen {
			suffix, onPress = v.sourceAction(cx, item)
		}
		return core.Group{
			kit.Hairline(),
			kit.MonoActionRow(cx, func() string { return item().Path },
				func() string { return endpointStatus(item()) }, suffix, onPress),
		}
	}
	return core.Show{
		When: func() bool { return len(v.current().Endpoints) > 0 },
		Then: func(cx *core.Scope) core.Node {
			count := func() string { return locales.SettingsServerEndpointCount(cx, len(v.current().Endpoints)) }
			return kit.PreferencesGroup(cx, func() string { return locales.SettingsServerGroupEndpoints(cx) }, nil,
				core.View{Children: []core.Node{
					toggleRow(cx, count, nil, v.endpointsExpanded),
					core.Each(endpoints, key, row),
				}},
			)
		},
	}
}

func endpointStatus(e matrix.ServerEndpoint) string {
	switch {
	case e.Status == 0:
		return e.Err
	case e.Err == "":
		return strconv.Itoa(e.Status)
	}
	return strconv.Itoa(e.Status) + ": " + e.Err
}
