package feed

import (
	"time"

	"github.com/mxpv/podsync/pkg/model"
)

// Config is a configuration for a feed loaded from TOML
type Config struct {
	ID string `toml:"-"`
	// URL is a full URL of the field
	URL string `toml:"url"`
	// PageSize is the number of pages to query from YouTube API.
	// NOTE: larger page sizes/often requests might drain your API token.
	PageSize int `toml:"page_size"`
	// UpdatePeriod is how often to check for updates.
	// Format is "300ms", "1.5h" or "2h45m".
	// Valid time units are "ns", "us" (or "µs"), "ms", "s", "m", "h".
	// NOTE: too often update check might drain your API token.
	UpdatePeriod time.Duration `toml:"update_period"`
	// Cron expression format is how often to check update
	// NOTE: too often update check might drain your API token.
	CronSchedule string `toml:"cron_schedule"`
	// Quality to use for this feed
	Quality model.Quality `toml:"quality"`
	// Maximum height of video
	MaxHeight int `toml:"max_height"`
	// Format to use for this feed
	Format model.Format `toml:"format"`
	// Custom format properties
	CustomFormat CustomFormat `toml:"custom_format"`
	// Only download episodes that match the filters (defaults to matching anything)
	Filters Filters `toml:"filters"`
	// Clean is a cleanup policy to use for this feed
	Clean *Cleanup `toml:"clean"`
	// Custom is a list of feed customizations
	Custom Custom `toml:"custom"`
	// List of additional youtube-dl arguments passed at download time
	YouTubeDLArgs []string `toml:"youtube_dl_args"`
	// Post episode download hooks - executed after each episode is successfully downloaded
	// Multiple hooks can be configured and will execute in sequence
	// Example:
	//   [[feeds.ID1.post_episode_download]]
	//   command = ["echo", "Downloaded: $EPISODE_TITLE"]
	//   timeout = 10
	PostEpisodeDownload []*ExecHook `toml:"post_episode_download"`
	// Episode download error hooks - executed when an episode download fails
	// Available environment variables: FEED_NAME, EPISODE_TITLE, ERROR_MESSAGE
	// Multiple hooks can be configured and will execute in sequence
	// Example:
	//   [[feeds.ID1.on_episode_download_error]]
	//   command = ["curl", "-X", "POST", "-d", "Download failed: $ERROR_MESSAGE", "https://webhook.example.com/notify"]
	//   timeout = 30
	OnEpisodeDownloadError []*ExecHook `toml:"on_episode_download_error"`
	// Included in OPML file
	OPML bool `toml:"opml"`
	// Private feed (not indexed by podcast aggregators)
	PrivateFeed bool `toml:"private_feed"`
	// Playlist sort
	PlaylistSort model.Sorting `toml:"playlist_sort"`
	// FilenameTemplate controls output media filename (without extension)
	// Supported tokens: {{id}}, {{title}}, {{pub_date}}, {{feed_id}}
	FilenameTemplate string `toml:"filename_template"`
	// EpisodeRegex is a Go regular expression matched against each episode title.
	// Its first capture group must be a positive integer, which is written to the feed
	// as <itunes:episode>. Episodes whose title does not match get no episode number.
	// Example: 'Ep\.(\d+)' turns "NAME | Ep.18 | Show" into episode 18.
	EpisodeRegex string `toml:"episode_regex"`
	// Seasons assigns episodes to seasons by title. Rules are checked in order and the
	// first one whose title regex matches wins; episodes matching no rule get no season.
	// Example:
	//   seasons = [
	//     { title = 'RECAP', season = 1, bonus = true },
	//     { title = 'Ep\.(2[2-9]|[3-9]\d)', season = 2, name = "Second season" },
	//     { title = 'Ep\.\d+', season = 1 },
	//   ]
	Seasons []SeasonRule `toml:"seasons"`
	// TitleReplace rewrites the episode titles shown in the feed. Rules are applied in order
	// with Go's regexp ReplaceAllString, so `with` can use $1-style group references. Filters,
	// episode_regex, seasons and filenames still see the original title.
	// Example: strip a " | Ep.18" suffix and the show name:
	//   title_replace = [
	//     { regex = '\s*\|\s*Ep\.\d+', with = '' },
	//     { regex = '\s*\|\s*My Show$', with = '' },
	//   ]
	TitleReplace []TitleReplacement `toml:"title_replace"`
	// TranscriptLang is the subtitle language to download from YouTube (uploaded subtitles, or the
	// automatic captions when there are none), for example "pt", "en" or "pt-orig". Each downloaded
	// episode then gets a WebVTT transcript next to its media file, listed in the feed with a
	// Podcasting 2.0 <podcast:transcript> tag. Empty (the default) disables transcripts.
	TranscriptLang string `toml:"transcript_lang"`
	// PubDates overrides the publication date shown in the feed, keyed by video ID, with dates as
	// "YYYY-MM-DD". Useful when videos were uploaded long after they were first broadcast.
	// Episodes not listed keep their original date. Filenames, filters and cleanup are unaffected.
	PubDates map[string]string `toml:"pub_dates"`
	// DescriptionTemplate rewrites the episode description shown in the feed. It may use the
	// {{description}} and {{video_url}} tokens. Empty keeps the description as is.
	// Example: "Watch on YouTube: {{video_url}}\n\n{{description}}"
	DescriptionTemplate string `toml:"description_template"`
}

// TitleReplacement is one find-and-replace step applied to episode titles.
type TitleReplacement struct {
	// Regex is a Go regular expression.
	Regex string `toml:"regex"`
	// With is the replacement text, which may reference capture groups as $1.
	With string `toml:"with"`
}

// SeasonRule puts the episodes whose title matches Title into a season.
type SeasonRule struct {
	// Title is a Go regular expression matched against the episode title.
	Title string `toml:"title"`
	// Season is the season number written as <itunes:season>. Apple requires a positive integer.
	Season int `toml:"season"`
	// Name is an optional season name, written as <podcast:season name="..."> (Podcasting 2.0).
	Name string `toml:"name"`
	// Bonus marks the episode as <itunes:episodeType>bonus</itunes:episodeType>. Apple places a
	// bonus that has a season but no episode number after all the full episodes of that season.
	Bonus bool `toml:"bonus"`
}

type CustomFormat struct {
	YouTubeDLFormat string `toml:"youtube_dl_format"`
	Extension       string `toml:"extension"`
}

type Filters struct {
	Title          string `toml:"title"`
	NotTitle       string `toml:"not_title"`
	Description    string `toml:"description"`
	NotDescription string `toml:"not_description"`
	MinDuration    int64  `toml:"min_duration"`
	MaxDuration    int64  `toml:"max_duration"`
	MaxAge         int    `toml:"max_age"`
	MinAge         int    `toml:"min_age"`
	// More filters to be added here
}

type Custom struct {
	CoverArt        string        `toml:"cover_art"`
	CoverArtQuality model.Quality `toml:"cover_art_quality"`
	Category        string        `toml:"category"`
	Subcategories   []string      `toml:"subcategories"`
	Explicit        bool          `toml:"explicit"`
	Language        string        `toml:"lang"`
	Author          string        `toml:"author"`
	Title           string        `toml:"title"`
	Description     string        `toml:"description"`
	OwnerName       string        `toml:"ownerName"`
	OwnerEmail      string        `toml:"ownerEmail"`
	Link            string        `toml:"link"`
}

type Cleanup struct {
	// KeepLast defines how many episodes to keep
	KeepLast int `toml:"keep_last"`
}
