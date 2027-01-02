// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	"context"
	"os"

	"maunium.net/go/mautrix/id"

	"crychic/internal/localsecurity"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/matrix/uia"
	"crychic/internal/mxrich"
	"crychic/internal/netproxy"
)

// Account is the user's own account: signing in and out, profile, devices,
// notification rules and what the homeserver offers.
type Account interface {
	AccessToken() string
	AccountManagement(ctx context.Context) (*mxmodel.AccountManagement, error)
	AccountNotifySettings() mxmodel.AccountNotifySettings
	AddNotifyKeyword(ctx context.Context, keyword string) error
	ApplyNetworkProxy()
	ChangePassword(ctx context.Context, newPassword string, logoutDevices bool, auth *uia.Auth) error
	CheckUsernameAvailable(ctx context.Context, homeserverURL string, username string) error
	ClearOwnAvatar(ctx context.Context) error
	ClearOwnBanner(ctx context.Context) error
	CreateVoiceFile() (*os.File, error)
	DeactivateAccount(ctx context.Context, erase bool, auth *uia.Auth) error
	DeleteOwnDevices(ctx context.Context, deviceIDs []id.DeviceID, auth *uia.Auth) error
	DeviceNotificationsSilenced(ctx context.Context) (silenced bool, known bool)
	DiscoverAndGetFlows(ctx context.Context, raw string) (*mxmodel.LoginInfo, error)
	DropPushEndpoint(ctx context.Context) error
	EffectiveProxyRoute() netproxy.EffectiveRoute
	EmailNotificationAddresses(ctx context.Context) ([]string, error)
	FetchRemoteServerInfo(ctx context.Context, serverName string) (mxmodel.ServerInfo, error)
	FetchServerInfo(ctx context.Context) (mxmodel.ServerInfo, error)
	GenerateLoginToken(ctx context.Context, auth *uia.Auth) (mxmodel.LoginToken, error)
	GetAccountDataSource(ctx context.Context) (*mxmodel.AccountDataSource, error)
	GetOwnBio(ctx context.Context) (mxmodel.UserBio, error)
	GetOwnDevices(ctx context.Context) ([]mxmodel.OwnDeviceInfo, error)
	GetOwnPronouns(ctx context.Context) (string, error)
	GetOwnTimeZone(ctx context.Context) (string, error)
	GetRoomAccountDataSource(ctx context.Context, roomID id.RoomID) (*mxmodel.AccountDataSource, error)
	IsGuest() bool
	LocalCredentialProtection() localsecurity.LocalCredentialProtection
	LocalSecurityDetails(ctx context.Context) mxmodel.LocalSecurityDetails
	Login(ctx context.Context, homeserver string, username string, password string) error
	LoginBrowser(ctx context.Context, info *mxmodel.LoginInfo, copyFn func(acceptLang string) mxmodel.AuthCallbackCopy, browser mxmodel.AuthBrowser) error
	LoginDeviceCode(ctx context.Context, info *mxmodel.LoginInfo, onCode func(mxmodel.DeviceCode)) error
	LoginWithToken(ctx context.Context, info *mxmodel.LoginInfo, token string) error
	Logout(ctx context.Context) error
	LogoutAll(ctx context.Context) error
	RefreshOwnAccountProfile(ctx context.Context) (mxmodel.OwnRoomProfile, error)
	Register(ctx context.Context, req mxmodel.RegisterRequest) error
	RegisterBrowser(ctx context.Context, info *mxmodel.LoginInfo, copyFn func(acceptLang string) mxmodel.AuthCallbackCopy, browser mxmodel.AuthBrowser) error
	RegisterGuest(ctx context.Context, homeserverURL string) error
	ReloginBrowser(ctx context.Context, info *mxmodel.LoginInfo, copyFn func(acceptLang string) mxmodel.AuthCallbackCopy, browser mxmodel.AuthBrowser) error
	ReloginInfo(ctx context.Context) (*mxmodel.LoginInfo, error)
	ReloginPassword(ctx context.Context, password string) error
	RemoveNotifyKeyword(ctx context.Context, keyword string) error
	RenameOwnDevice(ctx context.Context, deviceID id.DeviceID, name string) error
	// SessionEnded reports that the server no longer accepts the account's token.
	SessionEnded() bool
	// Resumed tells the account that the app is in use again.
	Resumed()
	ServerCapabilities() mxmodel.ServerCapabilities
	SetAccountNotifySettings(ctx context.Context, next mxmodel.AccountNotifySettings) error
	SetBlockInvites(ctx context.Context, block bool) error
	SetDeviceNotificationsSilenced(ctx context.Context, silenced bool) error
	SetEmailNotifications(ctx context.Context, address string, on bool, lang string) error
	SetOwnAvatar(ctx context.Context, filePath string, filename string, mimeHint string) error
	SetOwnBanner(ctx context.Context, filePath string, filename string, mimeHint string) error
	SetOwnBio(ctx context.Context, bio mxrich.Draft) error
	SetOwnDisplayName(ctx context.Context, name string) error
	SetOwnPronouns(ctx context.Context, summary string) error
	SetOwnTimeZone(ctx context.Context, tz string) error
	UIAPageURL(e *uia.RequiredError) string
	UpgradeGuest(ctx context.Context, req mxmodel.RegisterRequest) error
	Verify(ctx context.Context, recoveryKey string) error
}
