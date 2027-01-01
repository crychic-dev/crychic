// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"slices"
	"strings"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/cache"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/mediacodec"
)

// cachedMediaItem is one cache entry with what it was downloaded for.
type cachedMediaItem struct {
	key   string
	bytes int64
	kind  mxmodel.CachedMediaKind
	rooms []id.RoomID
}

// MediaCacheUsage sorts the disk media cache into kinds and rooms.
func (s *Service) MediaCacheUsage(ctx context.Context) (mxmodel.MediaCacheUsage, error) {
	if s == nil || s.cache == nil {
		return mxmodel.MediaCacheUsage{}, nil
	}
	items, err := s.cachedMediaItems(ctx)
	if err != nil {
		return mxmodel.MediaCacheUsage{}, err
	}
	usage := mxmodel.MediaCacheUsage{Limit: s.cache.MaxBytes()}
	rooms := make(map[id.RoomID]*mxmodel.MediaUsage)
	for _, item := range items {
		usage.Total.Add(item.bytes)
		usage.Kinds[item.kind].Add(item.bytes)
		for _, roomID := range item.rooms {
			u := rooms[roomID]
			if u == nil {
				u = &mxmodel.MediaUsage{}
				rooms[roomID] = u
			}
			u.Add(item.bytes)
		}
	}
	usage.Rooms = make([]mxmodel.RoomMediaUsage, 0, len(rooms))
	for roomID, u := range rooms {
		usage.Rooms = append(usage.Rooms, mxmodel.RoomMediaUsage{RoomID: roomID, MediaUsage: *u})
	}
	slices.SortFunc(usage.Rooms, func(a, b mxmodel.RoomMediaUsage) int {
		return cmp.Or(cmp.Compare(b.Bytes, a.Bytes), cmp.Compare(a.RoomID, b.RoomID))
	})
	return usage, nil
}

// ClearCachedMediaKind removes the cached media of one kind from disk and
// returns how many bytes that freed.
func (s *Service) ClearCachedMediaKind(ctx context.Context, kind mxmodel.CachedMediaKind) (int64, error) {
	return s.clearCachedMedia(ctx, func(item cachedMediaItem) bool { return item.kind == kind })
}

// ClearRoomCachedMedia removes the cached media that a room's messages
// show from disk and returns how many bytes that freed. Avatars and
// custom emoji stay, since other rooms show them too.
func (s *Service) ClearRoomCachedMedia(ctx context.Context, roomID id.RoomID) (int64, error) {
	return s.clearCachedMedia(ctx, func(item cachedMediaItem) bool { return slices.Contains(item.rooms, roomID) })
}

func (s *Service) clearCachedMedia(ctx context.Context, match func(cachedMediaItem) bool) (int64, error) {
	if s == nil || s.cache == nil {
		return 0, nil
	}
	items, err := s.cachedMediaItems(ctx)
	if err != nil {
		return 0, err
	}
	var keys []string
	for _, item := range items {
		if match(item) {
			keys = append(keys, item.key)
		}
	}
	return s.cache.DeleteMedia(ctx, keys)
}

// mediaRef is what one stored event says about an MXC it names.
type mediaRef struct {
	roomID id.RoomID
	kind   mxmodel.CachedMediaKind
	// avatar marks a state event, such as a member or room avatar.
	avatar bool
	// ok is false when the event's msgtype leaves the kind to the MIME type.
	ok bool
}

func (s *Service) cachedMediaItems(ctx context.Context) ([]cachedMediaItem, error) {
	entries, err := s.cache.MediaEntries(ctx)
	if err != nil {
		return nil, err
	}
	wanted := make(map[id.ContentURIString]struct{})
	for _, e := range entries {
		if mxc, avatar := mxcFromCacheKey(e.Key); mxc != "" && !avatar {
			wanted[mxc] = struct{}{}
		}
	}
	refs := s.mediaRefs(ctx, wanted)
	packs := s.imagePackMXCs(ctx)

	items := make([]cachedMediaItem, 0, len(entries))
	for _, e := range entries {
		item := cachedMediaItem{key: e.Key, bytes: e.Bytes, kind: mxmodel.CachedOther}
		mxc, avatar := mxcFromCacheKey(e.Key)
		switch {
		case avatar:
			item.kind = mxmodel.CachedAvatars
		case mxc != "":
			item.kind, item.rooms = classifyCachedMedia(refs[mxc], entryMIME(e), packs[mxc])
		}
		items = append(items, item)
	}
	return items, nil
}

// classifyCachedMedia picks an item's kind and the rooms whose messages
// show it. Messages win over packs and avatars, since a picture sent in a
// room is what its owner looks for there.
func classifyCachedMedia(refs []mediaRef, mimeType string, inPack bool) (mxmodel.CachedMediaKind, []id.RoomID) {
	var rooms []id.RoomID
	kind, found, avatar := mxmodel.CachedOther, false, false
	for _, ref := range refs {
		if ref.avatar {
			avatar = true
			continue
		}
		if !slices.Contains(rooms, ref.roomID) {
			rooms = append(rooms, ref.roomID)
		}
		if found {
			continue
		}
		found = true
		kind = ref.kind
		if !ref.ok {
			kind = kindForMIME(mimeType)
		}
	}
	switch {
	case found:
	case inPack:
		kind = mxmodel.CachedStickers
	case avatar:
		kind = mxmodel.CachedAvatars
	}
	return kind, rooms
}

func kindForMIME(mimeType string) mxmodel.CachedMediaKind {
	major, _, _ := strings.Cut(strings.ToLower(mimeType), "/")
	switch major {
	case "image":
		return mxmodel.CachedPhotos
	case "video":
		return mxmodel.CachedVideos
	case "audio":
		return mxmodel.CachedAudio
	case "":
		return mxmodel.CachedOther
	}
	return mxmodel.CachedFiles
}

func entryMIME(e cache.MediaEntry) string {
	if e.MIME != "" || !e.File {
		return e.MIME
	}
	return mediacodec.ExtMIME(e.Name)
}

// mxcFromCacheKey returns the MXC a disk cache key names, and whether the
// key is an avatar thumbnail. Keys for other URLs give "".
func mxcFromCacheKey(key string) (mxc id.ContentURIString, avatar bool) {
	var rest string
	switch {
	case strings.HasPrefix(key, "avatar:"):
		_, rest, _ = strings.Cut(strings.TrimPrefix(key, "avatar:"), ":")
		avatar = true
	case strings.HasPrefix(key, "img:"):
		// img:<edge>:, img:enc: and img:orig: all name one MXC.
		_, rest, _ = strings.Cut(strings.TrimPrefix(key, "img:"), ":")
	case strings.HasPrefix(key, "file:"):
		rest = strings.TrimPrefix(key, "file:")
	case strings.HasPrefix(key, "play:file:"):
		// Legacy pre-decoded voice WAV cache entries.
		rest = strings.TrimPrefix(key, "play:file:")
	}
	if !strings.HasPrefix(rest, "mxc://") {
		return "", false
	}
	return id.ContentURIString(rest), avatar
}

// mediaRefs reads what the stored events naming each wanted MXC are.
func (s *Service) mediaRefs(ctx context.Context, wanted map[id.ContentURIString]struct{}) map[id.ContentURIString][]mediaRef {
	out := make(map[id.ContentURIString][]mediaRef)
	if len(wanted) == 0 || s.client == nil || s.client.DB == nil {
		return out
	}
	// media_reference has no index on media_mxc, so one scan of the narrow
	// table beats a lookup per MXC.
	rows, err := s.client.DB.Query(ctx, `SELECT media_mxc, event_rowid FROM media_reference`)
	if err != nil {
		return out
	}
	byRow := make(map[int64][]id.ContentURIString)
	for rows.Next() {
		var mxc id.ContentURIString
		var rowID int64
		if rows.Scan(&mxc, &rowID) != nil {
			continue
		}
		if _, ok := wanted[mxc]; ok {
			byRow[rowID] = append(byRow[rowID], mxc)
		}
	}
	_ = rows.Close()

	rowIDs := make([]int64, 0, len(byRow))
	for rowID := range byRow {
		rowIDs = append(rowIDs, rowID)
	}
	slices.Sort(rowIDs)
	for part := range slices.Chunk(rowIDs, 500) {
		in := strings.TrimSuffix(strings.Repeat("?,", len(part)), ",")
		args := make([]any, len(part))
		for i, rowID := range part {
			args[i] = rowID
		}
		rows, err := s.client.DB.Query(ctx, `
			SELECT rowid, room_id, COALESCE(decrypted_type, type), state_key IS NOT NULL,
			       COALESCE(json_extract(decrypted, '$.msgtype'), json_extract(content, '$.msgtype'), '')
			FROM event WHERE rowid IN (`+in+`)`, args...)
		if err != nil {
			continue
		}
		for rows.Next() {
			var rowID int64
			var roomID id.RoomID
			var evtType, msgType string
			var isState bool
			if rows.Scan(&rowID, &roomID, &evtType, &isState, &msgType) != nil {
				continue
			}
			ref := refForEvent(roomID, evtType, isState, msgType)
			for _, mxc := range byRow[rowID] {
				out[mxc] = append(out[mxc], ref)
			}
		}
		_ = rows.Close()
	}
	return out
}

func refForEvent(roomID id.RoomID, evtType string, isState bool, msgType string) mediaRef {
	ref := mediaRef{roomID: roomID, ok: true}
	switch {
	case isState:
		ref.avatar = true
	case evtType == event.EventSticker.Type:
		ref.kind = mxmodel.CachedStickers
	default:
		switch event.MessageType(msgType) {
		case event.MsgImage:
			ref.kind = mxmodel.CachedPhotos
		case event.MsgVideo:
			ref.kind = mxmodel.CachedVideos
		case event.MsgAudio:
			ref.kind = mxmodel.CachedAudio
		case event.MsgFile:
			ref.kind = mxmodel.CachedFiles
		case event.MsgText, event.MsgNotice, event.MsgEmote:
			// A text message names media only for its link previews.
			ref.kind = mxmodel.CachedOther
		default:
			// Galleries and unknown types: the MIME type tells.
			ref.ok = false
		}
	}
	return ref
}

// imagePackMXCs collects the pictures of every image pack the account or
// its rooms hold.
func (s *Service) imagePackMXCs(ctx context.Context) map[id.ContentURIString]bool {
	out := make(map[id.ContentURIString]bool)
	if s.client == nil || s.client.DB == nil {
		return out
	}
	add := func(raw jsontext.Value) {
		var pack rawImagePack
		if json.Unmarshal(raw, &pack) != nil {
			return
		}
		if pack.Pack.AvatarURL != "" {
			out[pack.Pack.AvatarURL] = true
		}
		for _, img := range pack.Images {
			if img.URL != "" {
				out[img.URL] = true
			}
		}
	}
	if s.client.Account != nil {
		add(s.cachedImagePackAccountData(ctx, accountDataUserEmotes, accountDataLegacyPack))
	}
	rows, err := s.client.DB.Query(ctx, `
		SELECT e.content FROM current_state cs JOIN event e ON e.rowid = cs.event_rowid
		WHERE cs.event_type IN (?, ?)`, stateImagePack.Type, stateRoomEmotes.Type)
	if err != nil {
		return out
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var raw string
		if rows.Scan(&raw) == nil {
			add(jsontext.Value(raw))
		}
	}
	return out
}
