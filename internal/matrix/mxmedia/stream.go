// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmedia

import "io"

// Stream reads a file while it downloads.
type Stream interface {
	io.ReaderAt
	io.Closer
	Size() int64
	// Cancel stops reads in progress; Close also frees the stream.
	Cancel()
}
