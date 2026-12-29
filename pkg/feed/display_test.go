package feed

import (
	"context"
	"testing"
	"time"

	"github.com/mxpv/podsync/pkg/model"
	"github.com/pelletier/go-toml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidatePubDates(t *testing.T) {
	assert.NoError(t, ValidatePubDates(nil))
	assert.NoError(t, ValidatePubDates(map[string]string{"a": "2019-11-12"}))
	assert.Error(t, ValidatePubDates(map[string]string{"a": "12/11/2019"}))
	assert.Error(t, ValidatePubDates(map[string]string{"a": "2019-13-01"}))
}

func TestValidateDescriptionTemplate(t *testing.T) {
	assert.NoError(t, ValidateDescriptionTemplate(""))
	assert.NoError(t, ValidateDescriptionTemplate("{{video_url}}\n{{ description }}"))
	assert.Error(t, ValidateDescriptionTemplate("{{url}}"))
}

func TestDisplayDescription(t *testing.T) {
	episode := &model.Episode{Description: "About {{video_url}}", VideoURL: "https://youtube.com/watch?v=abc"}

	assert.Equal(t, "About {{video_url}}", DisplayDescription("", episode))
	assert.Equal(t, "Watch: https://youtube.com/watch?v=abc\n\nAbout {{video_url}}",
		DisplayDescription("Watch: {{video_url}}\n\n{{description}}", episode), "tokens inside the description stay as they are")
}

func TestPubDatesFromTOML(t *testing.T) {
	var cfg Config
	require.NoError(t, toml.Unmarshal([]byte(`
[pub_dates]
abc-DEF_1 = "2019-11-12"
47-pqQsNed4 = "2020-02-18"
`), &cfg))

	assert.Equal(t, map[string]string{"abc-DEF_1": "2019-11-12", "47-pqQsNed4": "2020-02-18"}, cfg.PubDates)
}

func TestBuildXMLWithPubDatesAndDescription(t *testing.T) {
	upload := time.Date(2023, 2, 10, 21, 0, 0, 0, time.UTC)
	feed := model.Feed{
		Episodes: []*model.Episode{
			{ID: "old", Status: model.EpisodeDownloaded, Title: "Old", Description: "d", PubDate: upload, VideoURL: "https://youtube.com/watch?v=old"},
			{ID: "new", Status: model.EpisodeDownloaded, Title: "New", Description: "d", PubDate: upload.Add(-time.Hour), VideoURL: "https://youtube.com/watch?v=new"},
		},
	}
	cfg := Config{
		ID:                  "test",
		FilenameTemplate:    "{{pub_date}}_{{id}}",
		PubDates:            map[string]string{"old": "2019-11-12"},
		DescriptionTemplate: "Watch: {{video_url}}\n\n{{description}}",
	}

	podcast, err := Build(context.Background(), &feed, &cfg, "http://localhost/")
	require.NoError(t, err)
	require.Len(t, podcast.Items, 2)

	assert.Equal(t, "new", podcast.Items[0].GUID, "sorted by the shown date")
	assert.Equal(t, "old", podcast.Items[1].GUID)
	assert.Contains(t, podcast.Items[1].PubDateFormatted, "12 Nov 2019 12:00:00")
	assert.Contains(t, podcast.Items[1].Description, "Watch: https://youtube.com/watch?v=old\n\nd")
	assert.Contains(t, podcast.Items[1].Enclosure.URL, "2023-02-10_old", "file names keep the original date")
	assert.Equal(t, upload, feed.Episodes[1].PubDate, "the stored date is not modified")
}
