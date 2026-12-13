// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
)

var savePrefsMu sync.Mutex

// DefaultSeed is also the automatic fallback while no desktop color is available.
const DefaultSeed = 0x6750a4

// AppearanceMode chooses light, dark, or following the operating system.
type AppearanceMode string

const (
	AppearanceSystem AppearanceMode = ""
	AppearanceLight  AppearanceMode = "light"
	AppearanceDark   AppearanceMode = "dark"
)

// ChatPattern names the background pattern in the message timeline.
type ChatPattern string

const (
	ChatPatternNone   ChatPattern = ""
	ChatPatternImage  ChatPattern = "image"
	ChatPatternGarden ChatPattern = "garden"
	ChatPatternNight  ChatPattern = "night"
)

const MaxChatImageBlur = 24

// ChatImageOptions control how a custom background is displayed, without editing the stored image.
type ChatImageOptions struct {
	Opacity int  `json:"opacity"`
	Blur    int  `json:"blur,omitempty"`
	Contain bool `json:"contain,omitempty"`
}

// PresenceMode chooses the presence this device publishes.
type PresenceMode string

const (
	// PresenceAutomatic is online, turning away after AutoAwayMinutes without input.
	PresenceAutomatic PresenceMode = ""
	PresenceOnline    PresenceMode = "online"
	PresenceAway      PresenceMode = "away"
	PresenceOffline   PresenceMode = "offline"
)

// Stored pane preferences have a narrower range than transient layout sizes.
const (
	MinLeftSidebarWidth = 180
	MaxLeftSidebarWidth = 420
)

// AutoAwayChoices are the offered AutoAwayMinutes values; 0 never turns away.
var AutoAwayChoices = []int{0, 3, 5, 10, 30}

// Dirs holds XDG-compliant application directories.
type Dirs struct {
	Config string
	Data   string
	Cache  string
	Logs   string
}

// NotificationPrefs are how this device announces messages. Which messages
// notify is the account's push rules, shared by every device. Enabled is
// false only once the user turns them off here.
type NotificationPrefs struct {
	Enabled     bool `json:"enabled"`
	ShowContent bool `json:"show_content"`
	Sound       bool `json:"sound"`
	// Rooms narrows the notifications of rooms on this device, by room ID.
	Rooms map[string]RoomNotifyOverride `json:"rooms,omitempty"`
}

// RoomNotifyOverride narrows what a room announces on this device, on top
// of the account's push rules.
type RoomNotifyOverride string

const (
	RoomNotifyFollow   RoomNotifyOverride = ""
	RoomNotifyMentions RoomNotifyOverride = "mentions"
	RoomNotifyOff      RoomNotifyOverride = "off"
)

// RecentCustomItem stores a recently used sticker or inline custom emoji.
type RecentCustomItem struct {
	Shortcode string `json:"shortcode"`
	Body      string `json:"body,omitempty"`
	URL       string `json:"url"`
	MIME      string `json:"mime,omitempty"`
	Width     int    `json:"width,omitempty"`
	Height    int    `json:"height,omitempty"`
	Size      int64  `json:"size,omitempty"`
	PackRoom  string `json:"pack_room,omitempty"`
	PackKey   string `json:"pack_key,omitempty"`
	PackName  string `json:"pack_name,omitempty"`
}

// Preferences holds user-configurable UI and client settings.
type Preferences struct {
	// protectedPath prevents later automatic saves from replacing an unreadable settings file.
	protectedPath string
	Appearance    AppearanceMode   `json:"appearance,omitempty"`
	ManualColor   bool             `json:"manual_color,omitempty"`
	Seed          uint32           `json:"seed"`
	Blur          bool             `json:"blur"`
	Animations    bool             `json:"animations"`
	ChatPattern   ChatPattern      `json:"chat_pattern,omitempty"`
	ChatImage     ChatImageOptions `json:"chat_image"`
	// Language is a BCP 47 tag (e.g. "en", "zh-Hans"), or "" to follow the OS.
	Language          string `json:"language,omitempty"`
	MediaCacheMB      int    `json:"media_cache_mb,omitempty"`
	MemoryCacheMB     int    `json:"memory_cache_mb,omitempty"`
	MemoryCacheItems  int    `json:"memory_cache_items,omitempty"`
	WindowWidth       int    `json:"window_width"`
	WindowHeight      int    `json:"window_height"`
	WindowX           int    `json:"window_x,omitempty"`
	WindowY           int    `json:"window_y,omitempty"`
	WindowPlaced      bool   `json:"window_placed,omitempty"`
	WindowMaximized   bool   `json:"window_maximized,omitempty"`
	LeftSidebarWidth  int    `json:"left_sidebar_width,omitempty"`
	LastHomeserver    string `json:"last_homeserver,omitempty"`
	LastEmojiCategory string `json:"last_emoji_category,omitempty"`
	LastStickerPack   string `json:"last_sticker_pack,omitempty"`
	LastInlinePack    string `json:"last_inline_pack,omitempty"`
	// LastPickerTab is the emoji picker tab last chosen: "emoji", "sticker" or "inline".
	LastPickerTab     string             `json:"last_picker_tab,omitempty"`
	RecentStickers    []RecentCustomItem `json:"recent_stickers,omitempty"`
	RecentInlineEmoji []RecentCustomItem `json:"recent_inline_emoji,omitempty"`
	RecentReactions   []string           `json:"recent_reactions,omitempty"`
	// DirectoryServers lists the other servers saved for room directory
	// search, in the order they were added.
	DirectoryServers []string `json:"directory_servers,omitempty"`
	// LastDirectoryServer is the server whose room directory was searched
	// last, "" for the user's own.
	LastDirectoryServer string            `json:"last_directory_server,omitempty"`
	Notifications       NotificationPrefs `json:"notifications"`
	// DeveloperMode is on by default; tapping Version in About five times toggles it.
	DeveloperMode bool `json:"developer_mode"`
	// ShowMessageProperties is the setting DeveloperMode replaced, read only to migrate it.
	ShowMessageProperties      bool         `json:"show_message_properties,omitempty"`
	PresenceMode               PresenceMode `json:"presence_mode,omitempty"`
	AutoAwayMinutes            int          `json:"auto_away_minutes"`
	PrivateReadReceipts        bool         `json:"private_read_receipts,omitempty"`
	DisableTypingNotifications bool         `json:"disable_typing_notifications,omitempty"`
	// DisableURLPreviews stops asking the homeserver to preview links;
	// URLPreviewsInEncrypted also asks for links from encrypted rooms.
	DisableURLPreviews     bool `json:"disable_url_previews,omitempty"`
	URLPreviewsInEncrypted bool `json:"url_previews_in_encrypted,omitempty"`
}

// Clone returns a deep copy of p safe to pass to background goroutines.
func (p Preferences) Clone() Preferences {
	if p.RecentStickers != nil {
		p.RecentStickers = append([]RecentCustomItem(nil), p.RecentStickers...)
	}
	if p.RecentInlineEmoji != nil {
		p.RecentInlineEmoji = append([]RecentCustomItem(nil), p.RecentInlineEmoji...)
	}
	p.RecentReactions = slices.Clone(p.RecentReactions)
	p.DirectoryServers = slices.Clone(p.DirectoryServers)
	if p.Notifications.Rooms != nil {
		p.Notifications.Rooms = maps.Clone(p.Notifications.Rooms)
	}
	return p
}

// DefaultPreferences follows the desktop for both color and light or dark mode.
func DefaultPreferences() Preferences {
	return Preferences{
		Seed:             DefaultSeed,
		Animations:       true,
		ChatImage:        ChatImageOptions{Opacity: 25},
		MediaCacheMB:     1024, // 1 GB global media cache limit
		MemoryCacheMB:    128,
		MemoryCacheItems: 2048,
		WindowWidth:      1180,
		WindowHeight:     760,
		LeftSidebarWidth: 256,
		LastHomeserver:   "https://matrix.org",
		Notifications:    NotificationPrefs{Enabled: true, ShowContent: true, Sound: true},
		AutoAwayMinutes:  5,
		DeveloperMode:    true,
	}
}

// ResolveDirs determines and creates the application directories. appID
// names the logs directory; it is "" in builds the nsgo tool did not make.
func ResolveDirs(appID string) (Dirs, error) {
	if root := os.Getenv("PINGWINK_ROOT"); root != "" {
		d := Dirs{
			Config: filepath.Join(root, "config"),
			Data:   filepath.Join(root, "data"),
			Cache:  filepath.Join(root, "cache"),
			Logs:   filepath.Join(root, "logs"),
		}
		return d, ensureDirs(d)
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return Dirs{}, err
	}

	cfgDir, err := os.UserConfigDir()
	if err != nil {
		cfgDir = filepath.Join(home, ".config")
	}
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		cacheDir = filepath.Join(home, ".cache")
	}

	dataDir := os.Getenv("XDG_DATA_HOME")
	if dataDir == "" {
		switch runtime.GOOS {
		case "darwin", "windows":
			dataDir = cfgDir
		default:
			dataDir = filepath.Join(home, ".local", "share")
		}
	}

	d := Dirs{
		Config: filepath.Join(cfgDir, "pingwink"),
		Data:   filepath.Join(dataDir, "pingwink"),
		Cache:  filepath.Join(cacheDir, "pingwink"),
		Logs:   logsDir(home, cacheDir, appID),
	}
	return d, ensureDirs(d)
}

// logsDir mirrors nsgo's core.Scope.LogsDir, which keeps crash reports, so
// the log files sit beside them.
func logsDir(home, cacheDir, appID string) string {
	if appID == "" {
		appID = "pingwink"
	}
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Logs", appID)
	case "windows":
		return filepath.Join(cacheDir, appID, "Logs")
	default:
		state := os.Getenv("XDG_STATE_HOME")
		if state == "" {
			state = filepath.Join(home, ".local", "state")
		}
		return filepath.Join(state, appID)
	}
}

func ensureDirs(d Dirs) error {
	for _, p := range []string{d.Config, d.Data, d.Cache, d.Logs} {
		if err := os.MkdirAll(p, 0o700); err != nil {
			return err
		}
	}
	return nil
}

// LoadPreferences reads preferences from disk, falling back to defaults.
func LoadPreferences(configDir string) Preferences {
	prefs := DefaultPreferences()
	path := filepath.Join(configDir, "preferences.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			prefs.protectedPath = path
		}
		return prefs
	}
	if data := bytes.TrimSpace(raw); len(data) == 0 || data[0] != '{' {
		prefs = DefaultPreferences()
		prefs.protectedPath = path
		return prefs
	}
	if err := json.Unmarshal(raw, &prefs); err != nil {
		if !json.Valid(raw) {
			prefs = DefaultPreferences()
		}
		prefs.protectedPath = path
	}
	if prefs.Seed > 0xffffff {
		prefs.Seed = DefaultSeed
		prefs.ManualColor = false
	}
	switch prefs.Appearance {
	case AppearanceSystem, AppearanceLight, AppearanceDark:
	default:
		prefs.Appearance = AppearanceSystem
	}
	prefs.ChatImage.Opacity = min(100, max(0, prefs.ChatImage.Opacity))
	prefs.ChatImage.Blur = min(MaxChatImageBlur, max(0, prefs.ChatImage.Blur))
	switch prefs.ChatPattern {
	case ChatPatternNone, ChatPatternImage, ChatPatternGarden, ChatPatternNight:
	default:
		prefs.ChatPattern = ChatPatternNone
	}
	if prefs.ShowMessageProperties {
		prefs.DeveloperMode = true
		prefs.ShowMessageProperties = false
	}
	prefs.Language = strings.TrimSpace(prefs.Language)
	if prefs.MediaCacheMB < 128 || prefs.MediaCacheMB > 8192 {
		prefs.MediaCacheMB = 1024
	}
	if prefs.MemoryCacheMB < MinMemoryCacheMB || prefs.MemoryCacheMB > MaxMemoryCacheMB {
		prefs.MemoryCacheMB = 128
	}
	if prefs.MemoryCacheItems < MinMemoryCacheItems || prefs.MemoryCacheItems > MaxMemoryCacheItems {
		prefs.MemoryCacheItems = 2048
	}
	defaults := DefaultPreferences()
	if prefs.WindowWidth < 640 {
		prefs.WindowWidth = defaults.WindowWidth
	}
	if prefs.WindowHeight < 480 {
		prefs.WindowHeight = defaults.WindowHeight
	}
	if prefs.LeftSidebarWidth < MinLeftSidebarWidth || prefs.LeftSidebarWidth > MaxLeftSidebarWidth {
		prefs.LeftSidebarWidth = 256
	}
	switch prefs.PresenceMode {
	case PresenceAutomatic, PresenceOnline, PresenceAway, PresenceOffline:
	default:
		prefs.PresenceMode = PresenceAutomatic
	}
	if !slices.Contains(AutoAwayChoices, prefs.AutoAwayMinutes) {
		prefs.AutoAwayMinutes = defaults.AutoAwayMinutes
	}
	return prefs
}

// SavePreferences writes preferences atomically to disk.
func SavePreferences(configDir string, prefs Preferences) error {
	if configDir == "" {
		return nil
	}
	savePrefsMu.Lock()
	defer savePrefsMu.Unlock()

	target := filepath.Join(configDir, "preferences.json")
	if prefs.protectedPath == target {
		if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
			return errors.New("existing preferences could not be read; refusing to overwrite them")
		}
	}
	raw, err := json.MarshalIndent(prefs, "", "  ")
	if err != nil {
		return err
	}
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		return errors.Join(err)
	}
	return nil
}

// Bounds of the in-memory media cache's preferences.
const (
	MinMemoryCacheMB    = 32
	MaxMemoryCacheMB    = 1024
	MinMemoryCacheItems = 256
	MaxMemoryCacheItems = 16384
)
