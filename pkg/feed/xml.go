package feed

import (
	"context"
	"encoding/xml"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	itunes "github.com/eduncan911/podcast"
	"github.com/pkg/errors"

	"github.com/mxpv/podsync/pkg/model"
)

// sort.Interface implementation
type timeSlice []*model.Episode

const defaultFilenameTemplate = "{{id}}"

var (
	filenameTemplateTokenPattern       = regexp.MustCompile(`{{\s*([a-z_]+)\s*}}`)
	filenameTemplatePlaceholderPattern = regexp.MustCompile(`{{\s*([^{}]*)\s*}}`)
	filenameTemplateTokenNamePattern   = regexp.MustCompile(`^[a-z_]+$`)
	validExtensionPattern              = regexp.MustCompile(`^[a-z0-9]+$`)
	invalidFilenameCharsPattern        = regexp.MustCompile(`[^A-Za-z0-9._ -]+`)
	multiWhitespacePattern             = regexp.MustCompile(`\s+`)
)

var filenameTemplateAllowedTokens = map[string]struct{}{
	"id":       {},
	"title":    {},
	"pub_date": {},
	"feed_id":  {},
}

func (p timeSlice) Len() int {
	return len(p)
}

// In descending order
func (p timeSlice) Less(i, j int) bool {
	return p[i].PubDate.After(p[j].PubDate)
}

func (p timeSlice) Swap(i, j int) {
	p[i], p[j] = p[j], p[i]
}

func Build(_ctx context.Context, feed *model.Feed, cfg *Config, hostname string) (*itunes.Podcast, error) {
	const (
		podsyncGenerator = "Podsync generator (support us at https://github.com/mxpv/podsync)"
		defaultCategory  = "TV & Film"
	)

	var (
		now         = time.Now().UTC()
		author      = feed.Author
		title       = feed.Title
		description = feed.Description
		feedLink    = feed.ItemURL
	)

	if author == "<notfound>" {
		author = feed.Title
	}

	if cfg.Custom.Author != "" {
		author = cfg.Custom.Author
	}

	if cfg.Custom.Title != "" {
		title = cfg.Custom.Title
	}

	if cfg.Custom.Description != "" {
		description = cfg.Custom.Description
	}

	if cfg.Custom.Link != "" {
		feedLink = cfg.Custom.Link
	}

	p := itunes.New(title, feedLink, description, &feed.PubDate, &now)
	p.Generator = podsyncGenerator
	p.AddSubTitle(title)
	p.IAuthor = author
	p.AddSummary(description)

	if feed.PrivateFeed {
		p.IBlock = "yes"
	}

	if cfg.Custom.OwnerName != "" && cfg.Custom.OwnerEmail != "" {
		p.IOwner = &itunes.Author{
			Name:  cfg.Custom.OwnerName,
			Email: cfg.Custom.OwnerEmail,
		}
	}

	if cfg.Custom.CoverArt != "" {
		p.AddImage(cfg.Custom.CoverArt)
	} else {
		p.AddImage(feed.CoverArt)
	}

	if cfg.Custom.Category != "" {
		p.AddCategory(cfg.Custom.Category, cfg.Custom.Subcategories)
	} else {
		p.AddCategory(defaultCategory, cfg.Custom.Subcategories)
	}

	if cfg.Custom.Explicit {
		p.IExplicit = "true"
	} else {
		p.IExplicit = "false"
	}

	if cfg.Custom.Language != "" {
		p.Language = cfg.Custom.Language
	}

	for _, episode := range feed.Episodes {
		if episode.PubDate.IsZero() {
			episode.PubDate = now
		}
	}

	// Sort all episodes in descending order of the date shown in the feed
	sort.SliceStable(feed.Episodes, func(i, j int) bool {
		return DisplayDate(cfg.PubDates, feed.Episodes[i]).After(DisplayDate(cfg.PubDates, feed.Episodes[j]))
	})

	for i, episode := range feed.Episodes {
		if episode.Status != model.EpisodeDownloaded {
			// Skip episodes that are not yet downloaded or have been removed
			continue
		}

		var (
			displayTitle = DisplayTitle(cfg.TitleReplace, episode.Title)
			description  = DisplayDescription(cfg.DescriptionTemplate, episode)
			pubDate      = DisplayDate(cfg.PubDates, episode)
		)

		item := itunes.Item{
			GUID:        episode.ID,
			Link:        episode.VideoURL,
			Title:       displayTitle,
			Description: description,
			ISubtitle:   displayTitle,
			// Some app prefer 1-based order
			IOrder: strconv.Itoa(i + 1),
		}

		item.AddPubDate(&pubDate)
		item.AddSummary(description)
		item.AddImage(episode.Thumbnail)
		item.AddDuration(episode.Duration)

		enclosureType := itunes.MP4
		if feed.Format == model.FormatAudio {
			enclosureType = itunes.MP3
		}
		var mimeOverride string
		if feed.Format == model.FormatCustom {
			enclosureType = EnclosureFromExtension(cfg)
			if mime, ok := enclosureMIMEOverrides[normalizeExtension(cfg.CustomFormat.Extension)]; ok {
				// Placeholder that passes the podcast library validation, the
				// MIME type is replaced after the item is added.
				enclosureType = itunes.M4A
				mimeOverride = mime
			}
		}

		var (
			episodeName = EpisodeName(cfg, episode)
			downloadURL = fmt.Sprintf("%s/%s/%s", strings.TrimRight(hostname, "/"), cfg.ID, episodeName)
		)

		item.AddEnclosure(downloadURL, enclosureType, episode.Size)

		// p.AddItem requires description to be not empty, use workaround
		if item.Description == "" {
			item.Description = " "
		}

		if cfg.Custom.Explicit {
			item.IExplicit = "true"
		} else {
			item.IExplicit = "false"
		}

		n, err := p.AddItem(item)
		if err != nil {
			return nil, errors.Wrapf(err, "failed to add item to podcast (id %q)", episode.ID)
		}
		if mimeOverride != "" && n > 0 && p.Items[n-1].Enclosure != nil {
			p.Items[n-1].Enclosure.TypeFormatted = mimeOverride
		}
	}

	return &p, nil
}

// ValidateEpisodeRegex checks that an episode_regex compiles and has a capture group.
// An empty pattern is valid and disables episode numbering.
func ValidateEpisodeRegex(pattern string) error {
	if strings.TrimSpace(pattern) == "" {
		return nil
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return errors.Wrap(err, "episode_regex is not a valid regular expression")
	}
	if re.NumSubexp() < 1 {
		return errors.New("episode_regex needs a capture group for the episode number, e.g. 'Ep\\.(\\d+)'")
	}
	return nil
}

// EpisodeNumber extracts the episode number from a title using the first capture
// group of pattern. It returns false when the pattern is empty or invalid, does not
// match, or the captured text is not a positive integer.
func EpisodeNumber(pattern, title string) (int, bool) {
	if strings.TrimSpace(pattern) == "" {
		return 0, false
	}
	re, err := regexp.Compile(pattern)
	if err != nil || re.NumSubexp() < 1 {
		return 0, false
	}
	match := re.FindStringSubmatch(title)
	if len(match) < 2 {
		return 0, false
	}
	number, err := strconv.Atoi(strings.TrimSpace(match[1]))
	if err != nil || number <= 0 {
		return 0, false
	}
	return number, true
}

// ValidateSeasonRules checks that every season rule has a valid title regex and a positive
// season number.
func ValidateSeasonRules(rules []SeasonRule) error {
	for i, rule := range rules {
		if strings.TrimSpace(rule.Title) == "" {
			return errors.Errorf("seasons[%d]: title is required", i)
		}
		if _, err := regexp.Compile(rule.Title); err != nil {
			return errors.Wrapf(err, "seasons[%d]: title is not a valid regular expression", i)
		}
		if rule.Season < 1 {
			return errors.Errorf("seasons[%d]: season must be a positive integer, got %d", i, rule.Season)
		}
	}
	return nil
}

// SeasonFor returns the first season rule whose title regex matches title, or nil.
func SeasonFor(rules []SeasonRule, title string) *SeasonRule {
	for i := range rules {
		re, err := regexp.Compile(rules[i].Title)
		if err != nil {
			continue
		}
		if re.MatchString(title) {
			return &rules[i]
		}
	}
	return nil
}

// ValidateTitleReplacements checks that every title_replace regex is present and compiles.
func ValidateTitleReplacements(rules []TitleReplacement) error {
	for i, rule := range rules {
		if rule.Regex == "" {
			return errors.Errorf("title_replace[%d]: regex is required", i)
		}
		if _, err := regexp.Compile(rule.Regex); err != nil {
			return errors.Wrapf(err, "title_replace[%d]: regex is not valid", i)
		}
	}
	return nil
}

// DisplayTitle applies the title_replace rules in order. If the result would be empty the
// original title is kept.
func DisplayTitle(rules []TitleReplacement, title string) string {
	result := title
	for _, rule := range rules {
		re, err := regexp.Compile(rule.Regex)
		if err != nil {
			continue
		}
		result = re.ReplaceAllString(result, rule.With)
	}
	result = strings.TrimSpace(result)
	if result == "" {
		return title
	}
	return result
}

const pubDateLayout = "2006-01-02"

var descriptionTokenPattern = regexp.MustCompile(`{{\s*([^{}]*?)\s*}}`)

// ValidatePubDates checks that every pub_dates value is a "YYYY-MM-DD" date.
func ValidatePubDates(dates map[string]string) error {
	for id, date := range dates {
		if _, err := time.Parse(pubDateLayout, date); err != nil {
			return errors.Errorf("pub_dates[%q]: %q is not a YYYY-MM-DD date", id, date)
		}
	}
	return nil
}

// DisplayDate is the publication date shown in the feed: the pub_dates entry for the episode at
// noon UTC (so that no time zone moves it to another day), or else the episode's own date.
func DisplayDate(dates map[string]string, episode *model.Episode) time.Time {
	if value, ok := dates[episode.ID]; ok {
		if date, err := time.Parse(pubDateLayout, value); err == nil {
			return date.Add(12 * time.Hour)
		}
	}
	return episode.PubDate
}

// ValidateDescriptionTemplate rejects unknown {{tokens}} in a description_template.
func ValidateDescriptionTemplate(template string) error {
	for _, match := range descriptionTokenPattern.FindAllStringSubmatch(template, -1) {
		if match[1] != "description" && match[1] != "video_url" {
			return errors.Errorf("unknown description template token %q", match[1])
		}
	}
	return nil
}

// DisplayDescription renders the description_template for an episode. An empty template keeps
// the episode's description.
func DisplayDescription(template string, episode *model.Episode) string {
	if template == "" {
		return episode.Description
	}
	return descriptionTokenPattern.ReplaceAllStringFunc(template, func(token string) string {
		switch descriptionTokenPattern.FindStringSubmatch(token)[1] {
		case "description":
			return episode.Description
		case "video_url":
			return episode.VideoURL
		}
		return token
	})
}

const podcastNamespace = "https://podcastindex.org/namespace/1.0"

func escapeXML(value string) (string, bool) {
	var escaped strings.Builder
	if err := xml.EscapeText(&escaped, []byte(value)); err != nil {
		return "", false
	}
	return escaped.String(), true
}

// RenderXML renders the podcast to RSS text. The podcast library has no fields for the
// episode and season tags, so they are inserted into the rendered text right after each
// item's <guid>: <itunes:episode> (from episode_regex), <itunes:season> and
// <itunes:episodeType> (from seasons), plus <podcast:season> for named seasons.
func RenderXML(podcast *itunes.Podcast, feed *model.Feed, cfg *Config) string {
	return RenderXMLWith(podcast, feed, cfg, RenderOptions{})
}

// RenderOptions carries what RenderXMLWith needs besides the podcast itself.
type RenderOptions struct {
	// Hostname is the public base URL of the server, used for transcript links.
	Hostname string
	// Transcripts holds the IDs of the episodes that have a transcript file. Episodes not in
	// the set get no <podcast:transcript> tag. It is only used when cfg.TranscriptLang is set.
	Transcripts map[string]bool
}

// RenderXMLWith is RenderXML plus a <podcast:transcript> tag for the episodes in opts.Transcripts.
func RenderXMLWith(podcast *itunes.Podcast, feed *model.Feed, cfg *Config, opts RenderOptions) string {
	out := podcast.String()
	if feed == nil || cfg == nil {
		return out
	}

	var usesPodcastNamespace bool

	for _, episode := range feed.Episodes {
		if episode.Status != model.EpisodeDownloaded {
			continue
		}

		var tags []string
		if number, ok := EpisodeNumber(cfg.EpisodeRegex, episode.Title); ok {
			tags = append(tags, fmt.Sprintf("<itunes:episode>%d</itunes:episode>", number))
		}
		if rule := SeasonFor(cfg.Seasons, episode.Title); rule != nil {
			tags = append(tags, fmt.Sprintf("<itunes:season>%d</itunes:season>", rule.Season))
			if rule.Bonus {
				tags = append(tags, "<itunes:episodeType>bonus</itunes:episodeType>")
			}
			if rule.Name != "" {
				if name, ok := escapeXML(rule.Name); ok {
					tags = append(tags, fmt.Sprintf(`<podcast:season name="%s">%d</podcast:season>`, name, rule.Season))
					usesPodcastNamespace = true
				}
			}
		}
		if cfg.TranscriptLang != "" && opts.Transcripts[episode.ID] {
			transcriptURL := fmt.Sprintf("%s/%s/%s", strings.TrimRight(opts.Hostname, "/"), cfg.ID, TranscriptName(cfg, episode))
			if href, ok := escapeXML(transcriptURL); ok {
				tags = append(tags, fmt.Sprintf(`<podcast:transcript url="%s" type="text/vtt" language="%s"/>`, href, cfg.TranscriptLang))
				usesPodcastNamespace = true
			}
		}
		if len(tags) == 0 {
			continue
		}

		id, ok := escapeXML(episode.ID)
		if !ok {
			continue
		}
		guid := fmt.Sprintf("<guid>%s</guid>", id)
		insert := guid
		for _, tag := range tags {
			insert += "\n      " + tag
		}
		out = strings.Replace(out, guid, insert, 1)
	}

	if usesPodcastNamespace {
		out = strings.Replace(out, "<rss ", fmt.Sprintf(`<rss xmlns:podcast="%s" `, podcastNamespace), 1)
	}

	return out
}

func EpisodeName(feedConfig *Config, episode *model.Episode) string {
	return fmt.Sprintf("%s.%s", EpisodeBaseName(feedConfig, episode), episodeExtension(feedConfig))
}

func LegacyEpisodeName(feedConfig *Config, episode *model.Episode) string {
	return fmt.Sprintf("%s.%s", episode.ID, episodeExtension(feedConfig))
}

// enclosureMIMEOverrides maps custom format extensions that have no
// itunes.EnclosureType to the MIME type written to the feed.
var enclosureMIMEOverrides = map[string]string{
	"opus": "audio/ogg",
	"ogg":  "audio/ogg",
}

func EnclosureFromExtension(feedConfig *Config) itunes.EnclosureType {
	ext := normalizeExtension(feedConfig.CustomFormat.Extension)

	switch ext {
	case "m4a":
		return itunes.M4A
	case "m4v":
		return itunes.M4V
	case "mp4":
		return itunes.MP4
	case "mp3":
		return itunes.MP3
	case "mov":
		return itunes.MOV
	case "pdf":
		return itunes.PDF
	case "epub":
		return itunes.EPUB
	default:
		return -1
	}
}

func EpisodeBaseName(feedConfig *Config, episode *model.Episode) string {
	template := strings.TrimSpace(feedConfig.FilenameTemplate)
	if template == "" {
		template = defaultFilenameTemplate
	}

	pubDate := "0000-00-00"
	if !episode.PubDate.IsZero() {
		pubDate = episode.PubDate.UTC().Format("2006-01-02")
	}

	replacements := map[string]string{
		"id":       episode.ID,
		"title":    episode.Title,
		"pub_date": pubDate,
		"feed_id":  feedConfig.ID,
	}

	rendered := filenameTemplateTokenPattern.ReplaceAllStringFunc(template, func(token string) string {
		match := filenameTemplateTokenPattern.FindStringSubmatch(token)
		if len(match) < 2 {
			return ""
		}
		return replacements[match[1]]
	})

	name := sanitizeFilename(rendered)
	if name == "" {
		name = sanitizeFilename(episode.ID)
	}
	if name == "" {
		name = "episode"
	}
	return name
}

func ValidateFilenameTemplate(template string) error {
	template = strings.TrimSpace(template)
	if template == "" {
		return nil
	}

	matches := filenameTemplatePlaceholderPattern.FindAllStringSubmatch(template, -1)
	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		token := strings.TrimSpace(match[1])
		if !filenameTemplateTokenNamePattern.MatchString(token) {
			return errors.Errorf("unknown filename template token %q", token)
		}
		if _, ok := filenameTemplateAllowedTokens[token]; !ok {
			return errors.Errorf("unknown filename template token %q", token)
		}
	}

	return nil
}

func ValidateCustomExtension(extension string) error {
	normalized := normalizeExtension(extension)
	if normalized == "" {
		return errors.New("custom format extension cannot be empty")
	}
	if !validExtensionPattern.MatchString(normalized) {
		return errors.Errorf("custom format extension %q must contain only letters and numbers", extension)
	}
	return nil
}

func episodeExtension(feedConfig *Config) string {
	defaultExt := "mp4"
	if feedConfig.Format == model.FormatAudio {
		defaultExt = "mp3"
	}

	ext := defaultExt
	if feedConfig.Format == model.FormatCustom {
		ext = normalizeExtension(feedConfig.CustomFormat.Extension)
	}
	if ext == "" || !validExtensionPattern.MatchString(ext) {
		ext = defaultExt
	}
	return ext
}

func normalizeExtension(extension string) string {
	normalized := strings.TrimSpace(extension)
	normalized = strings.TrimPrefix(normalized, ".")
	return strings.ToLower(normalized)
}

func sanitizeFilename(value string) string {
	cleaned := strings.TrimSpace(value)
	cleaned = invalidFilenameCharsPattern.ReplaceAllString(cleaned, "")
	cleaned = multiWhitespacePattern.ReplaceAllString(cleaned, "_")
	cleaned = strings.Trim(cleaned, "._- ")
	return cleaned
}
