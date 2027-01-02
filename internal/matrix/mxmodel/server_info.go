// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import "maunium.net/go/mautrix/id"

type ServerRoomVersion struct {
	Version string
	Stable  bool
}

// ServerCapabilityInfo is what /capabilities and the media config allow this account.
type ServerCapabilityInfo struct {
	ForgetForcedUponLeave bool
	DefaultRoomVersion    string
	// RoomVersions is sorted with numbered versions first, in numeric order.
	RoomVersions    []ServerRoomVersion
	ChangePassword  bool
	SetDisplayName  bool
	SetAvatar       bool
	ThreePIDChanges bool
	// UploadSizeLimit is in bytes, or 0 when unknown.
	UploadSizeLimit int64
}

const (
	ServerContactRoleAdmin    = "m.role.admin"
	ServerContactRoleSecurity = "m.role.security"
)

// ServerInfo describes a homeserver. A nil part means the server did not
// answer that query, which the UI shows as unknown rather than absent.
type ServerInfo struct {
	ServerName    string
	HomeserverURL string
	// Remote marks a server the account is not on. It answers only requests
	// that need no account, so Capabilities stays nil.
	Remote bool
	// FederationHost is where other servers reach this one after delegation,
	// or "" when it could not be resolved.
	FederationHost string
	Discovery      *ServerDiscovery
	Software       *ServerSoftware
	Versions       *ServerVersions
	Capabilities   *ServerCapabilityInfo
	RTC            ServerRTC
	Auth           *ServerAuth
	Support        *ServerSupport
	// Endpoints lists every response the parts above came from, in a fixed order.
	Endpoints []ServerEndpoint
}

// ServerEndpoint is one response behind ServerInfo, kept as the server sent it.
type ServerEndpoint struct {
	Path string
	// Status is the HTTP status, or 0 when the request got no response.
	Status int
	// Body is the response body, indented when it is JSON.
	Body string
	Err  string
}

type ServerRTC struct {
	Support      RTCSupport
	Media        []string
	MediaChecked bool
}

// ServerDiscovery is the server name's .well-known/matrix/client document.
type ServerDiscovery struct {
	IdentityServer string
}

// ServerSoftware is the implementation reported by the federation API.
type ServerSoftware struct {
	Name    string
	Version string
}

// ServerVersions lists the spec versions, newest first, and the enabled
// unstable features, sorted by name.
type ServerVersions struct {
	Spec             []string
	UnstableFeatures []string
	// SlidingSync says whether hicli syncs with MSC4186 on this server.
	SlidingSync bool
}

type ServerAuth struct {
	OAuth    bool
	SSO      bool
	Password bool
	// AccountManagementURL is the OAuth 2.0 server's account page, if any.
	AccountManagementURL string
}

// ServerSupport is the server name's .well-known/matrix/support document.
type ServerSupport struct {
	Contacts    []ServerContact
	SupportPage string
}

type ServerContact struct {
	MatrixID id.UserID
	Email    string
	// Role is m.role.admin, m.role.security, or a custom namespaced role.
	Role string
}
