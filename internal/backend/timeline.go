// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	"context"
	"time"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmedia"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/mxrich"
	"crychic/internal/state"
	"crychic/internal/voicemsg"
)

// Timeline is the messages of a room: loading, reading, sending and searching.
type Timeline interface {
	AdvanceReadPosition(ctx context.Context, roomID id.RoomID, paneID string, msg *state.Message, atBottom bool) bool
	CanPinMessages(ctx context.Context, roomID id.RoomID) bool
	CanRedactMessage(ctx context.Context, roomID id.RoomID, sender id.UserID) bool
	CanSendEvent(ctx context.Context, roomID id.RoomID, evtType string) bool
	CancelScheduled(ctx context.Context, roomID id.RoomID, delayID id.DelayID) error
	CancelSending(ctx context.Context, txnID string) error
	CheckSlashCommand(roomID id.RoomID, paneID string, text string, rel mxmodel.Relation) (bool, error)
	ClearFocusedTimeline(roomID id.RoomID, paneID string) bool
	ClearRoomView(paneID string)
	CloseThread(roomID id.RoomID, paneID string, rootID id.EventID)
	DismissScheduled(ctx context.Context, roomID id.RoomID, delayID id.DelayID)
	EditMediaCaption(ctx context.Context, roomID id.RoomID, targetEventID id.EventID, caption mxrich.Draft, formatted bool, previews []*event.BeeperLinkPreview) error
	EditMessage(ctx context.Context, roomID id.RoomID, targetEventID id.EventID, draft mxrich.Draft, formatted bool, previews []*event.BeeperLinkPreview) error
	EndPoll(ctx context.Context, roomID id.RoomID, pollID id.EventID) error
	ExecuteSlashCommand(ctx context.Context, roomID id.RoomID, paneID string, text string, rel mxmodel.Relation) (mxmodel.CommandResult, error)
	FlushReadPositions()
	FocusMessage(ctx context.Context, roomID id.RoomID, paneID string, targetEventID id.EventID) (id.EventID, error)
	FocusReadMarker(ctx context.Context, roomID id.RoomID, paneID string, markerID id.EventID) (id.EventID, bool)
	ForwardMessages(ctx context.Context, to id.RoomID, from id.RoomID, events []id.EventID) error
	GetMessageSource(ctx context.Context, roomID id.RoomID, eventID id.EventID) *mxmodel.MessageSource
	GetReactionDetails(ctx context.Context, roomID id.RoomID, eventID id.EventID, key string) mxmodel.ReactionDetails
	GetStickerEventDetails(ctx context.Context, roomID id.RoomID, eventID id.EventID, mxc id.ContentURIString) mxmodel.ReactionDetails
	JumpToDate(ctx context.Context, roomID id.RoomID, paneID string, day time.Time) (id.EventID, error)
	LinkPreviewForSend(ctx context.Context, roomID id.RoomID, rawURL string) (*event.BeeperLinkPreview, error)
	ListThreads(ctx context.Context, roomID id.RoomID, participated bool, from string) (*mxmodel.ThreadListPage, error)
	MarkRoomEnteredRead(ctx context.Context, roomID id.RoomID, paneID string)
	MarkThreadFullyRead(ctx context.Context, roomID id.RoomID, root id.EventID)
	MarkThreadRead(ctx context.Context, roomID id.RoomID, root id.EventID, eventID id.EventID)
	MarkThreadsRead(ctx context.Context, roomID id.RoomID)
	MessageLink(roomID id.RoomID, eventID id.EventID, sender id.UserID) string
	OpenTimeline(ctx context.Context, req mxmodel.TimelineOpenRequest) mxmodel.TimelineOpenResult
	OpenThread(ctx context.Context, roomID id.RoomID, paneID string, rootID id.EventID) error
	PaginateFocusedNewer(ctx context.Context, roomID id.RoomID, paneID string) error
	PaginateFocusedOlder(ctx context.Context, roomID id.RoomID, paneID string) error
	PaginateOlder(ctx context.Context, roomID id.RoomID) error
	PaginateThreadOlder(ctx context.Context, roomID id.RoomID, rootID id.EventID) error
	PeekURLPreview(rawURL string) *state.LinkPreview
	PinMessage(ctx context.Context, roomID id.RoomID, paneID string, eventID id.EventID) error
	PromoteFocusedToLive(roomID id.RoomID, paneID string, topID id.EventID) (switched bool, caughtUp bool)
	RedactMessage(ctx context.Context, roomID id.RoomID, eventID id.EventID, reason string) error
	ReloadTimeline(ctx context.Context, roomID id.RoomID, paneID string) error
	ReportEvent(ctx context.Context, roomID id.RoomID, eventID id.EventID, reason string) error
	ResendMessage(ctx context.Context, roomID id.RoomID, txnID string) error
	RevealMedia(roomID id.RoomID, eventID id.EventID)
	RoomMediaPreview(roomID id.RoomID) state.MediaPreviewConfig
	ScheduleText(ctx context.Context, roomID id.RoomID, draft mxrich.Draft, rel mxmodel.Relation, formatted bool, previews []*event.BeeperLinkPreview, sendAt time.Time) error
	SearchLocal(ctx context.Context, query string, roomIDs []id.RoomID, sender id.UserID, order mxmodel.SearchOrder, nextBatch string) (*mxmodel.SearchPage, error)
	SearchServer(ctx context.Context, query string, roomIDs []id.RoomID, sender id.UserID, order mxmodel.SearchOrder, nextBatch string) (*mxmodel.SearchPage, error)
	SendGallery(ctx context.Context, roomID id.RoomID, gallery mxmodel.Gallery) error
	SendMedia(ctx context.Context, roomID id.RoomID, media *mxmedia.UploadedMedia, caption mxrich.Draft, formatted bool, rel mxmodel.Relation) error
	SendPoll(ctx context.Context, roomID id.RoomID, draft mxmodel.PollDraft, rel mxmodel.Relation) error
	SendScheduledNow(ctx context.Context, roomID id.RoomID, delayID id.DelayID) error
	SendSticker(ctx context.Context, roomID id.RoomID, sticker state.CustomEmoji, sourcePack *mxmodel.ImageSourcePackRef, rel mxmodel.Relation) error
	SendText(ctx context.Context, roomID id.RoomID, draft mxrich.Draft, rel mxmodel.Relation, formatted bool, previews []*event.BeeperLinkPreview) error
	SetInviteAvatars(ctx context.Context, v state.MediaPreviewValue) error
	SetMediaPreviews(ctx context.Context, v state.MediaPreviewValue) error
	SetNameDisambiguation(on bool)
	SetPreviewFilters(hideJoinLeaves bool, hideDeleted bool)
	SetRoomMediaPreviews(ctx context.Context, roomID id.RoomID, v state.MediaPreviewValue) error
	SetRoomView(pane mxmodel.RoomView)
	SetScrollAnchor(roomID id.RoomID, paneID string, anchorID id.EventID, offset float32, immediate bool) bool
	ShouldShowInviteAvatars() bool
	ShouldShowMedia(roomID id.RoomID, eventID id.EventID) bool
	SubscribeURLPreview(rawURL string, notify func()) func()
	SupportsThreadList() bool
	ThreadRootOf(ctx context.Context, roomID id.RoomID, evtID id.EventID) (id.EventID, error)
	ToggleReaction(ctx context.Context, roomID id.RoomID, paneID string, thread id.EventID, eventID id.EventID, emoji string) error
	URLPreview(ctx context.Context, roomID id.RoomID, rawURL string) (*state.LinkPreview, error)
	URLPreviewRetryAfter(rawURL string) (time.Duration, bool)
	URLPreviewRetryGeneration() uint64
	URLPreviewsAllowed(roomID id.RoomID) bool
	UnpinMessage(ctx context.Context, roomID id.RoomID, paneID string, eventID id.EventID) error
	UploadMedia(ctx context.Context, roomID id.RoomID, filePath string, filename string, mimeHint string, onProgress func(mxmedia.UploadProgress)) (*mxmedia.UploadedMedia, error)
	UploadVoice(ctx context.Context, roomID id.RoomID, filePath string, rec voicemsg.Result, onProgress func(mxmedia.UploadProgress)) (*mxmedia.UploadedMedia, error)
	WarmRoomBackground(ctx context.Context, roomID id.RoomID)
	VotePoll(ctx context.Context, roomID id.RoomID, pollID id.EventID, answers []string) error
}
