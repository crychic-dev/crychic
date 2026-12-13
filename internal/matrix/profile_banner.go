// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"io"
	"os"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/id"
)

const profileBannerEdge = 1280

// LoadProfileBanner makes a bounded still without retaining the source filename or metadata.
func LoadProfileBanner(path string) (*image.RGBA, error) {
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() <= 0 {
		return nil, ErrInvalidProfileField
	}
	if st.Size() > maxImageDownloadBytes {
		return nil, ErrMediaTooLarge
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, ErrInvalidProfileField
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxImageDownloadBytes+1))
	if err != nil {
		return nil, ErrInvalidProfileField
	}
	if len(data) > maxImageDownloadBytes {
		return nil, ErrMediaTooLarge
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, ErrInvalidProfileField
	}
	// A small profile cover does not warrant decoding a 100-megapixel original.
	if cfg.Width > 24_000_000/cfg.Height {
		return nil, ErrImageTooLarge
	}
	pixels, err := decodeAndScaleToRGBA(data, profileBannerEdge)
	if err != nil {
		return nil, ErrInvalidProfileField
	}
	return pixels, nil
}

// UploadProfileBanner uploads the prepared still for this account; the profile isn't changed yet.
func (s *Service) UploadProfileBanner(ctx context.Context, owner id.UserID, pixels *image.RGBA) (id.ContentURIString, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	cli, session := s.ownProfileSession(owner)
	if cli == nil {
		return "", ErrNotLoggedIn
	}
	caps := s.ServerCapabilities()
	if !caps.CanSetProfileField(ProfileBanner) {
		return "", ErrProfileUnsupported
	}
	if pixels == nil || pixels.Rect.Empty() || max(pixels.Rect.Dx(), pixels.Rect.Dy()) > profileBannerEdge {
		return "", ErrInvalidProfileField
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, pixels); err != nil {
		return "", err
	}
	if limit := caps.UploadSizeLimit; limit > 0 && int64(buf.Len()) > limit {
		return "", &UploadTooLargeError{Size: int64(buf.Len()), Limit: limit}
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !s.profileSessionActive(owner, session) {
		return "", ErrNotLoggedIn
	}
	resp, err := cli.UploadMedia(profileWireLog.WithContext(ctx), mautrix.ReqUploadMedia{ContentBytes: buf.Bytes(), ContentType: "image/png", FileName: "banner.png"})
	if err != nil {
		return "", err
	}
	if !s.profileSessionActive(owner, session) {
		return "", ErrNotLoggedIn
	}
	if resp == nil || !id.ValidateServerName(resp.ContentURI.Homeserver) || !id.IsValidMediaID(resp.ContentURI.FileID) {
		return "", ErrInvalidProfileField
	}
	return resp.ContentURI.CUString(), nil
}
