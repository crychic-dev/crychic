// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package kit

// ActiveToggleLabel is the label of the active option, for a locked row.
func ActiveToggleLabel(opts []ToggleOption) func() string {
	return func() string {
		for _, o := range opts {
			if o.Active != nil && o.Active() && o.LabelFunc != nil {
				return o.LabelFunc()
			}
		}
		return ""
	}
}
