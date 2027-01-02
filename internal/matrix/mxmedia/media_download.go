// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmedia

import (
	"crypto/sha256"
	"encoding/hex"
	"mime"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

// FileKey names the plaintext of an upload kept as a file in the media
// cache. An encrypted upload's key also covers the event's key, IV and
// ciphertext hash, so a copy only serves events that decrypt to it: a
// homeserver that hands out one mxc twice cannot swap one event's media
// for another's.
func FileKey(mxc id.ContentURIString, enc *event.EncryptedFileInfo) string {
	if enc == nil {
		return "file:" + string(mxc)
	}
	sum := sha256.Sum256([]byte(enc.Key.Key + "\x00" + enc.InitVector + "\x00" + enc.Hashes.SHA256))
	return "file:" + string(mxc) + "#" + hex.EncodeToString(sum[:])
}

// FileRef names an upload to keep as a file.
type FileRef struct {
	MXC  id.ContentURIString
	File *event.EncryptedFileInfo
	// Name and MIME are the event's file name and info.mimetype, which
	// give the file its extension.
	Name string
	MIME string
	// Size is the event's info.size, or 0 when unknown.
	Size int64
}

// fileExt is the extension ref's file goes by: players tell formats apart
// by it.
func (ref FileRef) FileExt() string {
	if ext := filepath.Ext(ref.Name); ext != "" {
		return ext
	}
	mediaType, _, _ := mime.ParseMediaType(ref.MIME)
	switch mediaType {
	case "video/mp4":
		return ".mp4"
	case "video/quicktime":
		return ".mov"
	case "video/webm":
		return ".webm"
	case "video/x-matroska":
		return ".mkv"
	case "video/ogg":
		return ".ogv"
	}
	if exts, _ := mime.ExtensionsByType(mediaType); len(exts) > 0 {
		return exts[0]
	}
	return ""
}

// SanitizeFilename makes a sender-chosen name safe to save under.
func SanitizeFilename(name string) string {
	// Format characters such as U+202E reorder the displayed name, so
	// "invoice\u202efdp.exe" would show as a PDF.
	name = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) || unicode.IsControl(r) {
			return -1
		}
		if runtime.GOOS == "windows" && strings.ContainsRune(`<>:"|?*`, r) {
			return '_'
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	// Strip any path separators or traversal components.
	name = strings.ReplaceAll(name, "\\", "/")
	name = path.Base(name)
	name = strings.Trim(name, ". ")
	if name == "" || name == "." || name == "/" {
		return "attachment"
	}
	if !filepath.IsLocal(name) {
		// Windows also rejects reserved device names, even with extensions.
		return "_" + name
	}
	return name
}
