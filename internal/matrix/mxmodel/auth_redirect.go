// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"context"
)

// AuthRedirectScheme is the URI scheme of the redirects a system sign-in
// session catches, and the mobile apps' ID. Servers only accept one that starts
// with the reversed host of the client's ClientURI, and no authority after it.
const AuthRedirectScheme = "moe.crychic.app"

// AuthBrowser shows a server's sign-in page to the user. One field is set.
type AuthBrowser struct {
	// Open shows the page in the user's browser, which the server then sends to
	// a loopback address.
	Open func(pageURL string)
	// Session shows the page in the system's sign-in session and returns the
	// AuthRedirectScheme address with this path that the server redirects to.
	// It returns context.Canceled when the user closes the session.
	Session func(ctx context.Context, pageURL, path string) (callback string, err error)
}
