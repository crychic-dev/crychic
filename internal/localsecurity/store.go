// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package localsecurity

// BackendInfo describes the platform secret store backing a Store.
type BackendInfo struct {
	Kind      string
	Name      string
	Detail    string
	Service   string
	Available bool
}
