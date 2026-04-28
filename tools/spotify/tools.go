package spotify

import (
	"context"
	"fmt"
	"strings"

	"github.com/zarldev/zarl/service"
)

// SearchTool implements service.Tool for Spotify catalog search.
type SearchTool struct{ c *Client }

func NewSearchTool(c *Client) *SearchTool { return &SearchTool{c: c} }

func (t *SearchTool) Definition() service.ToolDefinition {
	return service.ToolDefinition{
		Name:        "spotify_search",
		Description: "Search Spotify's catalog for tracks, albums, artists, or playlists. Returns each hit with its name, artist (for tracks), and spotify:TYPE:ID URI — pass that URI straight to spotify_play or spotify_queue_add.",
		Parameters: service.Parameters{
			{Name: "query", Type: service.ParamString, Description: "Search terms (artist, song, album, or a free-text phrase).", Required: true},
			{Name: "type", Type: service.ParamString, Description: "Kind of item to search for. One of: track, album, artist, playlist. Defaults to track.", Enum: []string{"track", "album", "artist", "playlist"}},
			{Name: "limit", Type: service.ParamInteger, Description: "Max hits (default 10, cap 20)."},
		},
	}
}

func (t *SearchTool) Execute(ctx context.Context, args service.Arguments) service.ToolResult {
	query := strings.TrimSpace(service.Get[string](args, "query"))
	if query == "" {
		return service.ToolResult{Error: fmt.Errorf("query is required")}
	}
	kind := service.Get[string](args, "type")
	if kind == "" {
		kind = "track"
	}
	limit := int(service.Get[float64](args, "limit"))
	if limit <= 0 {
		limit = 10
	}
	if limit > 20 {
		limit = 20
	}
	hits, err := t.c.Search(ctx, query, kind, limit)
	if err != nil {
		return service.ToolResult{Error: err}
	}
	if len(hits) == 0 {
		return service.ToolResult{Content: "No matches on Spotify."}
	}
	var sb strings.Builder
	for i, h := range hits {
		fmt.Fprintf(&sb, "%d. %s", i+1, h.Name)
		if h.Artist != "" {
			fmt.Fprintf(&sb, " — %s", h.Artist)
		}
		if h.Album != "" && kind == "track" {
			fmt.Fprintf(&sb, " (%s)", h.Album)
		}
		fmt.Fprintf(&sb, "\n   %s\n", h.URI)
	}
	return service.ToolResult{Content: strings.TrimRight(sb.String(), "\n")}
}

// PlayTool starts or resumes Spotify playback.
type PlayTool struct{ c *Client }

func NewPlayTool(c *Client) *PlayTool { return &PlayTool{c: c} }

func (t *PlayTool) Definition() service.ToolDefinition {
	return service.ToolDefinition{
		Name:        "spotify_play",
		Description: "Start Spotify playback. Pass `id` as a bare Spotify ID (e.g. 5gR6gTGOGsg9zcR7JhvwQz), a spotify:TYPE:ID URI, or an open.spotify.com link — any form works. Omit `id` to resume what's currently queued on the active device. Single tracks are auto-played within their album so playback continues after the song ends instead of stopping in isolation; pass an album / artist / playlist URI directly to use that as the context. ALWAYS prefer this tool over Home Assistant call_service for Spotify content — going through HA's media_player.play_media with a Spotify URI plays the track in isolation with no continuation.",
		Parameters: service.Parameters{
			{Name: "id", Type: service.ParamString, Description: "Spotify ID, URI, or open.spotify.com link. Omit to resume current playback."},
		},
	}
}

func (t *PlayTool) Execute(ctx context.Context, args service.Arguments) service.ToolResult {
	raw := service.Get[string](args, "id")
	if strings.TrimSpace(raw) == "" {
		if err := t.c.Play(ctx, "", ""); err != nil {
			return service.ToolResult{Error: err}
		}
		return service.ToolResult{Content: "Resumed playback."}
	}
	uri, kind, err := NormalizeID(raw)
	if err != nil {
		return service.ToolResult{Error: err}
	}
	if kind == "track" {
		albumURI, lookupErr := t.c.GetTrackAlbumURI(ctx, uri)
		if lookupErr == nil {
			if err := t.c.PlayInContext(ctx, albumURI, uri); err != nil {
				return service.ToolResult{Error: err}
			}
			return service.ToolResult{Content: fmt.Sprintf("Playing %s within %s.", uri, albumURI)}
		}
		// Album lookup is best-effort — if Spotify can't tell us the
		// album (rare, but possible for local files / podcasts / region
		// blocks) fall back to the original single-track play so the
		// user still hears something. Continuation is lost in that case.
	}
	if err := t.c.Play(ctx, uri, kind); err != nil {
		return service.ToolResult{Error: err}
	}
	return service.ToolResult{Content: fmt.Sprintf("Playing %s.", uri)}
}

// PauseTool pauses Spotify playback.
type PauseTool struct{ c *Client }

func NewPauseTool(c *Client) *PauseTool { return &PauseTool{c: c} }

func (t *PauseTool) Definition() service.ToolDefinition {
	return service.ToolDefinition{
		Name:        "spotify_pause",
		Description: "Pause the active Spotify device.",
		Parameters:  service.Parameters{},
	}
}

func (t *PauseTool) Execute(ctx context.Context, _ service.Arguments) service.ToolResult {
	if err := t.c.Pause(ctx); err != nil {
		return service.ToolResult{Error: err}
	}
	return service.ToolResult{Content: "Paused."}
}

// SkipTool advances the current queue by N tracks.
type SkipTool struct{ c *Client }

func NewSkipTool(c *Client) *SkipTool { return &SkipTool{c: c} }

func (t *SkipTool) Definition() service.ToolDefinition {
	return service.ToolDefinition{
		Name:        "spotify_skip",
		Description: "Skip to the next Spotify track. Pass `count` to skip multiple tracks in one go (default 1).",
		Parameters: service.Parameters{
			{Name: "count", Type: service.ParamInteger, Description: "Number of tracks to skip (default 1)."},
		},
	}
}

func (t *SkipTool) Execute(ctx context.Context, args service.Arguments) service.ToolResult {
	count := int(service.Get[float64](args, "count"))
	if err := t.c.Skip(ctx, count); err != nil {
		return service.ToolResult{Error: err}
	}
	if count <= 1 {
		return service.ToolResult{Content: "Skipped."}
	}
	return service.ToolResult{Content: fmt.Sprintf("Skipped %d tracks.", count)}
}

// QueueAddTool appends a track URI to the Spotify queue.
type QueueAddTool struct{ c *Client }

func NewQueueAddTool(c *Client) *QueueAddTool { return &QueueAddTool{c: c} }

func (t *QueueAddTool) Definition() service.ToolDefinition {
	return service.ToolDefinition{
		Name:        "spotify_queue_add",
		Description: "Append a track to the Spotify queue on the active device. `id` accepts a bare track ID, spotify:track:ID URI, or open.spotify.com link. Albums/artists/playlists are not supported — Spotify's queue API is track-only.",
		Parameters: service.Parameters{
			{Name: "id", Type: service.ParamString, Description: "Track ID, URI, or link.", Required: true},
		},
	}
}

func (t *QueueAddTool) Execute(ctx context.Context, args service.Arguments) service.ToolResult {
	raw := service.Get[string](args, "id")
	uri, kind, err := NormalizeID(raw)
	if err != nil {
		return service.ToolResult{Error: err}
	}
	if kind != "track" {
		return service.ToolResult{Error: fmt.Errorf("spotify queue: only tracks can be queued, got %s", kind)}
	}
	if err := t.c.QueueAdd(ctx, uri); err != nil {
		return service.ToolResult{Error: err}
	}
	return service.ToolResult{Content: fmt.Sprintf("Queued %s.", uri)}
}

// ListDevicesTool enumerates Spotify Connect devices visible to the
// account so the user (or the assistant) can pick one to pin.
type ListDevicesTool struct{ c *Client }

func NewListDevicesTool(c *Client) *ListDevicesTool { return &ListDevicesTool{c: c} }

func (t *ListDevicesTool) Definition() service.ToolDefinition {
	return service.ToolDefinition{
		Name:        "spotify_list_devices",
		Description: "List Spotify Connect devices the account can see right now (phones, speakers, desktops). Each line shows the device name, type, and whether it's currently active. Use this to figure out which device name to pin as the preferred playback target.",
		Parameters:  service.Parameters{},
	}
}

func (t *ListDevicesTool) Execute(ctx context.Context, _ service.Arguments) service.ToolResult {
	devs, err := t.c.ListDevices(ctx)
	if err != nil {
		return service.ToolResult{Error: err}
	}
	if len(devs) == 0 {
		return service.ToolResult{Content: "No Spotify devices visible. Open Spotify on a phone, desktop, or speaker first."}
	}
	var sb strings.Builder
	for _, d := range devs {
		fmt.Fprintf(&sb, "- %s (%s)", d.Name, d.Type)
		if d.IsActive {
			sb.WriteString(" — active")
		}
		if d.IsRestricted {
			sb.WriteString(" — restricted")
		}
		sb.WriteString("\n")
	}
	return service.ToolResult{Content: strings.TrimRight(sb.String(), "\n")}
}

// SetPreferredDeviceTool pins a Spotify device by name so subsequent
// playback calls always target it. Validates that the named device is
// currently visible before saving — silently storing a typo would
// quietly break playback later.
type SetPreferredDeviceTool struct{ c *Client }

func NewSetPreferredDeviceTool(c *Client) *SetPreferredDeviceTool {
	return &SetPreferredDeviceTool{c: c}
}

func (t *SetPreferredDeviceTool) Definition() service.ToolDefinition {
	return service.ToolDefinition{
		Name:        "spotify_set_preferred_device",
		Description: "Pin a Spotify Connect device by name as the preferred playback target. Future spotify_play / spotify_pause / spotify_skip calls will route there whenever it's visible. Pass an empty `name` to clear the pin and fall back to auto-pick. Use spotify_list_devices first to see exact names.",
		Parameters: service.Parameters{
			{Name: "name", Type: service.ParamString, Description: "Device name as shown in spotify_list_devices. Empty string clears the pin."},
		},
	}
}

func (t *SetPreferredDeviceTool) Execute(ctx context.Context, args service.Arguments) service.ToolResult {
	if t.c.cfg.Preference == nil {
		return service.ToolResult{Error: fmt.Errorf("preferred device storage not configured")}
	}
	name := strings.TrimSpace(service.Get[string](args, "name"))
	if name == "" {
		if err := t.c.cfg.Preference.SetPreferred(ctx, ""); err != nil {
			return service.ToolResult{Error: err}
		}
		return service.ToolResult{Content: "Preferred Spotify device cleared. Auto-pick is back on."}
	}
	devs, err := t.c.ListDevices(ctx)
	if err != nil {
		return service.ToolResult{Error: err}
	}
	for _, d := range devs {
		if strings.EqualFold(d.Name, name) {
			if err := t.c.cfg.Preference.SetPreferred(ctx, d.Name); err != nil {
				return service.ToolResult{Error: err}
			}
			return service.ToolResult{Content: fmt.Sprintf("Preferred Spotify device set to %q.", d.Name)}
		}
	}
	var available []string
	for _, d := range devs {
		available = append(available, d.Name)
	}
	if len(available) == 0 {
		return service.ToolResult{Error: fmt.Errorf("no Spotify devices visible right now — open Spotify on the device first")}
	}
	return service.ToolResult{Error: fmt.Errorf("no Spotify device named %q. Visible: %s", name, strings.Join(available, ", "))}
}

// NowPlayingTool reports the current Spotify track + device.
type NowPlayingTool struct{ c *Client }

func NewNowPlayingTool(c *Client) *NowPlayingTool { return &NowPlayingTool{c: c} }

func (t *NowPlayingTool) Definition() service.ToolDefinition {
	return service.ToolDefinition{
		Name:        "spotify_now_playing",
		Description: "Report what's currently playing on Spotify, including the artist, album, and device name. Returns an idle notice when nothing is playing.",
		Parameters:  service.Parameters{},
	}
}

func (t *NowPlayingTool) Execute(ctx context.Context, _ service.Arguments) service.ToolResult {
	np, err := t.c.NowPlaying(ctx)
	if err != nil {
		return service.ToolResult{Error: err}
	}
	if np.Track == "" {
		return service.ToolResult{Content: "Nothing playing on Spotify."}
	}
	status := "playing"
	if !np.IsPlaying {
		status = "paused"
	}
	return service.ToolResult{Content: fmt.Sprintf(
		"%s: %s — %s (%s) on %s",
		status, np.Track, np.Artist, np.Album, np.Device,
	)}
}
