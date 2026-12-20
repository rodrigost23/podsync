package feed

import (
	"context"
	"strings"
	"testing"
	"time"

	itunes "github.com/eduncan911/podcast"
	"github.com/mxpv/podsync/pkg/model"
	"github.com/pelletier/go-toml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildXML(t *testing.T) {
	feed := model.Feed{
		Episodes: []*model.Episode{
			{
				ID:          "1",
				Status:      model.EpisodeDownloaded,
				Title:       "title",
				Description: "description",
			},
		},
	}

	cfg := Config{
		ID:     "test",
		Custom: Custom{Description: "description", Category: "Technology", Subcategories: []string{"Gadgets", "Podcasting"}},
	}

	out, err := Build(context.Background(), &feed, &cfg, "http://localhost/")
	assert.NoError(t, err)

	assert.EqualValues(t, "description", out.Description)
	assert.EqualValues(t, "Technology", out.Category)

	require.Len(t, out.ICategories, 1)
	category := out.ICategories[0]
	assert.EqualValues(t, "Technology", category.Text)

	require.Len(t, category.ICategories, 2)
	assert.EqualValues(t, "Gadgets", category.ICategories[0].Text)
	assert.EqualValues(t, "Podcasting", category.ICategories[1].Text)

	require.Len(t, out.Items, 1)
	require.NotNil(t, out.Items[0].Enclosure)
	assert.EqualValues(t, out.Items[0].Enclosure.URL, "http://localhost/test/1.mp4")
	assert.EqualValues(t, out.Items[0].Enclosure.Type, itunes.MP4)
}

func TestBuildXMLWithFilenameTemplate(t *testing.T) {
	feed := model.Feed{
		Episodes: []*model.Episode{
			{
				ID:          "video123",
				Status:      model.EpisodeDownloaded,
				Title:       "A title / with chars",
				Description: "description",
				PubDate:     time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC),
			},
		},
	}

	cfg := Config{
		ID:               "test",
		Format:           model.FormatVideo,
		FilenameTemplate: "{{pub_date}}_{{title}}_{{id}}",
	}

	out, err := Build(context.Background(), &feed, &cfg, "http://localhost/")
	require.NoError(t, err)
	require.Len(t, out.Items, 1)
	require.NotNil(t, out.Items[0].Enclosure)
	assert.Equal(t, "video123", out.Items[0].GUID)
	assert.Equal(t, "http://localhost/test/2025-12-31_A_title_with_chars_video123.mp4", out.Items[0].Enclosure.URL)
}

func TestBuildXMLOpusEnclosure(t *testing.T) {
	cases := []struct {
		name      string
		extension string
		wantURL   string
	}{
		{name: "opus", extension: ".Opus", wantURL: "http://localhost/test/1.opus"},
		{name: "ogg", extension: "ogg", wantURL: "http://localhost/test/1.ogg"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			feed := model.Feed{
				Format: model.FormatCustom,
				Episodes: []*model.Episode{
					{
						ID:          "1",
						Status:      model.EpisodeDownloaded,
						Title:       "title",
						Description: "description",
						Size:        1234,
					},
				},
			}

			cfg := Config{
				ID:           "test",
				Format:       model.FormatCustom,
				CustomFormat: CustomFormat{YouTubeDLFormat: "bestaudio", Extension: tc.extension},
			}

			out, err := Build(context.Background(), &feed, &cfg, "http://localhost/")
			require.NoError(t, err)
			require.Len(t, out.Items, 1)
			require.NotNil(t, out.Items[0].Enclosure)
			assert.Equal(t, tc.wantURL, out.Items[0].Enclosure.URL)
			assert.Equal(t, "audio/ogg", out.Items[0].Enclosure.TypeFormatted)
			assert.Contains(t, out.String(), `<enclosure url="`+tc.wantURL+`" length="1234" type="audio/ogg"></enclosure>`)
		})
	}
}

func TestEpisodeNameTemplate(t *testing.T) {
	cfg := &Config{
		ID:               "test",
		Format:           model.FormatVideo,
		FilenameTemplate: "{{pub_date}}_{{title}}_{{id}}",
	}

	episode := &model.Episode{
		ID:      "abc123",
		Title:   "My / Video: Title?",
		PubDate: time.Date(2026, 2, 8, 10, 0, 0, 0, time.UTC),
	}

	assert.Equal(t, "2026-02-08_My_Video_Title_abc123.mp4", EpisodeName(cfg, episode))
}

func TestValidateFilenameTemplate(t *testing.T) {
	assert.NoError(t, ValidateFilenameTemplate(""))
	assert.NoError(t, ValidateFilenameTemplate("{{pub_date}}_{{title}}_{{id}}"))
	assert.Error(t, ValidateFilenameTemplate("{{unknown}}_{{id}}"))
	assert.Error(t, ValidateFilenameTemplate("{{ID}}_{{id}}"))
	assert.Error(t, ValidateFilenameTemplate("{{pub-date}}_{{id}}"))
}

func TestValidateCustomExtension(t *testing.T) {
	assert.NoError(t, ValidateCustomExtension(".M4A"))
	assert.Error(t, ValidateCustomExtension(""))
	assert.Error(t, ValidateCustomExtension("../mp3"))
}

func TestValidateEpisodeRegex(t *testing.T) {
	assert.NoError(t, ValidateEpisodeRegex(""))
	assert.NoError(t, ValidateEpisodeRegex(`Ep\.(\d+)`))
	assert.Error(t, ValidateEpisodeRegex(`Ep\.\d+`), "no capture group")
	assert.Error(t, ValidateEpisodeRegex(`Ep\.(\d+`), "does not compile")
}

func TestEpisodeNumber(t *testing.T) {
	pattern := `Ep\.(\d+)`

	number, ok := EpisodeNumber(pattern, "Some Title | Ep.18 | Show")
	assert.True(t, ok)
	assert.Equal(t, 18, number)

	number, ok = EpisodeNumber(pattern, "A | Ep.007 | B")
	assert.True(t, ok)
	assert.Equal(t, 7, number, "leading zeros are dropped")

	_, ok = EpisodeNumber(pattern, "Some Title | Special | Show")
	assert.False(t, ok, "no match")

	_, ok = EpisodeNumber(pattern, "A | Ep.0 | B")
	assert.False(t, ok, "zero is not a valid episode number")

	_, ok = EpisodeNumber("", "Ep.5")
	assert.False(t, ok, "empty pattern disables numbering")

	_, ok = EpisodeNumber(`Ep\.\d+`, "Ep.5")
	assert.False(t, ok, "pattern without a capture group")

	_, ok = EpisodeNumber(`(Ep\.\d+)`, "Ep.5")
	assert.False(t, ok, "capture group is not a number")
}

func TestRenderXMLEpisodeNumbers(t *testing.T) {
	feed := model.Feed{
		Episodes: []*model.Episode{
			{ID: "aaa", Status: model.EpisodeDownloaded, Title: "ONE | Ep.18 | Show", Description: "d"},
			{ID: "bbb", Status: model.EpisodeDownloaded, Title: "TWO | Especial | Show", Description: "d"},
			{ID: "ccc", Status: model.EpisodeNew, Title: "THREE | Ep.19 | Show", Description: "d"},
		},
	}
	cfg := Config{ID: "test", EpisodeRegex: `Ep\.(\d+)`}

	podcast, err := Build(context.Background(), &feed, &cfg, "http://localhost/")
	require.NoError(t, err)

	out := RenderXML(podcast, &feed, &cfg)

	assert.Contains(t, out, "<guid>aaa</guid>\n      <itunes:episode>18</itunes:episode>")
	assert.Equal(t, 1, strings.Count(out, "<itunes:episode>"), "only the matching downloaded episode is numbered")
	assert.NotContains(t, out, "<guid>ccc</guid>", "episodes that are not downloaded are not in the feed")
}

func TestRenderXMLWithoutEpisodeRegex(t *testing.T) {
	feed := model.Feed{
		Episodes: []*model.Episode{
			{ID: "aaa", Status: model.EpisodeDownloaded, Title: "ONE | Ep.18 | Show", Description: "d"},
		},
	}
	cfg := Config{ID: "test"}

	podcast, err := Build(context.Background(), &feed, &cfg, "http://localhost/")
	require.NoError(t, err)

	assert.Equal(t, podcast.String(), RenderXML(podcast, &feed, &cfg))
	assert.NotContains(t, RenderXML(podcast, &feed, &cfg), "itunes:episode")
}

func TestValidateSeasonRules(t *testing.T) {
	assert.NoError(t, ValidateSeasonRules(nil))
	assert.NoError(t, ValidateSeasonRules([]SeasonRule{{Title: `Ep\.\d+`, Season: 1}}))
	assert.Error(t, ValidateSeasonRules([]SeasonRule{{Title: "", Season: 1}}), "empty title")
	assert.Error(t, ValidateSeasonRules([]SeasonRule{{Title: `Ep\.(\d+`, Season: 1}}), "does not compile")
	assert.Error(t, ValidateSeasonRules([]SeasonRule{{Title: "x", Season: 0}}), "season 0 is not allowed")
}

func TestSeasonFor(t *testing.T) {
	rules := []SeasonRule{
		{Title: "RECAP", Season: 1, Bonus: true},
		{Title: `Ep\.(2[2-9]|[3-9]\d)`, Season: 2},
		{Title: `Ep\.\d+`, Season: 1},
	}

	rule := SeasonFor(rules, "RECAP | Ep.22 | Show")
	require.NotNil(t, rule)
	assert.True(t, rule.Bonus, "the first matching rule wins")

	rule = SeasonFor(rules, "A | Ep.22 | Show")
	require.NotNil(t, rule)
	assert.Equal(t, 2, rule.Season)

	rule = SeasonFor(rules, "A | Ep.21 | Show")
	require.NotNil(t, rule)
	assert.Equal(t, 1, rule.Season)

	assert.Nil(t, SeasonFor(rules, "Something else"))
}

func TestSeasonRulesFromTOML(t *testing.T) {
	var cfg Config
	require.NoError(t, toml.Unmarshal([]byte(`
seasons = [
  { title = 'RECAP', season = 1, bonus = true },
  { title = 'Ep\.2\d', season = 2, name = "Second" },
]
`), &cfg))

	require.Len(t, cfg.Seasons, 2)
	assert.Equal(t, SeasonRule{Title: "RECAP", Season: 1, Bonus: true}, cfg.Seasons[0])
	assert.Equal(t, SeasonRule{Title: `Ep\.2\d`, Season: 2, Name: "Second"}, cfg.Seasons[1])
}

func TestRenderXMLSeasons(t *testing.T) {
	feed := model.Feed{
		Episodes: []*model.Episode{
			{ID: "aaa", Status: model.EpisodeDownloaded, Title: "ONE | Ep.21 | Show", Description: "d"},
			{ID: "bbb", Status: model.EpisodeDownloaded, Title: "RECAP | Show", Description: "d"},
			{ID: "ccc", Status: model.EpisodeDownloaded, Title: "THREE | Ep.22 | Show", Description: "d"},
			{ID: "ddd", Status: model.EpisodeDownloaded, Title: "Unrelated", Description: "d"},
		},
	}
	cfg := Config{
		ID:           "test",
		EpisodeRegex: `Ep\.(\d+)`,
		Seasons: []SeasonRule{
			{Title: "RECAP", Season: 1, Bonus: true},
			{Title: `Ep\.(2[2-9]|[3-9]\d)`, Season: 2, Name: `Season "2"`},
			{Title: `Ep\.\d+`, Season: 1},
		},
	}

	podcast, err := Build(context.Background(), &feed, &cfg, "http://localhost/")
	require.NoError(t, err)

	out := RenderXML(podcast, &feed, &cfg)

	assert.Contains(t, out, "<guid>aaa</guid>\n      <itunes:episode>21</itunes:episode>\n      <itunes:season>1</itunes:season>\n")
	assert.Contains(t, out, "<guid>bbb</guid>\n      <itunes:season>1</itunes:season>\n      <itunes:episodeType>bonus</itunes:episodeType>\n")
	assert.Equal(t, 2, strings.Count(out, "<itunes:episode>"), "the bonus has no episode number")
	assert.Contains(t, out, `<podcast:season name="Season &#34;2&#34;">2</podcast:season>`)
	assert.Contains(t, out, `<rss xmlns:podcast="https://podcastindex.org/namespace/1.0" `)
	assert.NotContains(t, out, "<guid>ddd</guid>\n      <itunes:")
	assert.Equal(t, 3, strings.Count(out, "<itunes:season>"))
}

func TestRenderXMLSeasonsWithoutNames(t *testing.T) {
	feed := model.Feed{
		Episodes: []*model.Episode{
			{ID: "aaa", Status: model.EpisodeDownloaded, Title: "ONE | Ep.1 | Show", Description: "d"},
		},
	}
	cfg := Config{ID: "test", Seasons: []SeasonRule{{Title: `Ep\.\d+`, Season: 1}}}

	podcast, err := Build(context.Background(), &feed, &cfg, "http://localhost/")
	require.NoError(t, err)

	out := RenderXML(podcast, &feed, &cfg)
	assert.Contains(t, out, "<itunes:season>1</itunes:season>")
	assert.NotContains(t, out, "podcast:season", "the namespace is only declared when a season has a name")
	assert.NotContains(t, out, "xmlns:podcast")
}

func TestValidateTitleReplacements(t *testing.T) {
	assert.NoError(t, ValidateTitleReplacements(nil))
	assert.NoError(t, ValidateTitleReplacements([]TitleReplacement{{Regex: `\s*\|\s*Ep\.\d+`}}))
	assert.Error(t, ValidateTitleReplacements([]TitleReplacement{{Regex: ""}}), "empty regex")
	assert.Error(t, ValidateTitleReplacements([]TitleReplacement{{Regex: `(`}}), "does not compile")
}

func TestDisplayTitle(t *testing.T) {
	rules := []TitleReplacement{
		{Regex: `\s*\|\s*Ep\.\d+`, With: ""},
		{Regex: `\s*\|\s*Show$`, With: ""},
	}

	assert.Equal(t, "Some Title", DisplayTitle(rules, "Some Title | Ep.18 | Show"))
	assert.Equal(t, "Some Title", DisplayTitle(rules, "Some Title | Show"))
	assert.Equal(t, "Some Title | Special", DisplayTitle(rules, "Some Title | Special | Show"))
	assert.Equal(t, "Title", DisplayTitle(nil, "Title"), "no rules leaves the title alone")
	assert.Equal(t, "| Show", DisplayTitle([]TitleReplacement{{Regex: `.*`}}, "| Show"), "an empty result keeps the original")
	assert.Equal(t, "B A", DisplayTitle([]TitleReplacement{{Regex: `(\w) (\w)`, With: "$2 $1"}}, "A B"), "group references")
}

func TestBuildXMLTitleReplace(t *testing.T) {
	feed := model.Feed{
		Episodes: []*model.Episode{
			{ID: "1", Status: model.EpisodeDownloaded, Title: "Some Title | Ep.18 | Show", Description: "d"},
		},
	}
	cfg := Config{
		ID:           "test",
		EpisodeRegex: `Ep\.(\d+)`,
		TitleReplace: []TitleReplacement{{Regex: `\s*\|\s*Ep\.\d+`}, {Regex: `\s*\|\s*Show$`}},
	}

	podcast, err := Build(context.Background(), &feed, &cfg, "http://localhost/")
	require.NoError(t, err)
	require.Len(t, podcast.Items, 1)
	assert.Equal(t, "Some Title", podcast.Items[0].Title)

	out := RenderXML(podcast, &feed, &cfg)
	assert.Contains(t, out, "<itunes:episode>18</itunes:episode>", "episode_regex still sees the original title")
	assert.Equal(t, "Some Title | Ep.18 | Show", feed.Episodes[0].Title, "the stored title is not modified")
}

func TestEpisodeNameWithCustomExtensionNormalization(t *testing.T) {
	cfg := &Config{
		ID:     "test",
		Format: model.FormatCustom,
		CustomFormat: CustomFormat{
			Extension: ".M4A",
		},
	}
	episode := &model.Episode{ID: "abc123", Title: "Title"}
	assert.Equal(t, "abc123.m4a", EpisodeName(cfg, episode))

	cfg.CustomFormat.Extension = "../bad"
	assert.Equal(t, "abc123.mp4", EpisodeName(cfg, episode))
}
