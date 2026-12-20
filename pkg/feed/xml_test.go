package feed

import (
	"context"
	"strings"
	"testing"
	"time"

	itunes "github.com/eduncan911/podcast"
	"github.com/mxpv/podsync/pkg/model"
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
