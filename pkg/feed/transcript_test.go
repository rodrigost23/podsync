package feed

import (
	"context"
	"strings"
	"testing"

	"github.com/mxpv/podsync/pkg/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// rollingCaptions mimics YouTube's automatic captions: every line shows up in two or three
// cues, and the typed line carries per-word timing tags. <SP> stands for a line holding a single
// space, which real files have inside cues and editors like to strip.
const rollingCaptions = `WEBVTT
Kind: captions
Language: en

00:00:00.000 --> 00:00:04.280 align:start position:0%
<SP>
hello<00:00:01.909><c> and</c><00:00:02.909><c> welcome</c>

00:00:04.280 --> 00:00:04.290 align:start position:0%
hello and welcome
<SP>

00:00:04.290 --> 00:00:07.130 align:start position:0%
hello and welcome
to<00:00:04.710><c> the</c><00:00:04.799><c> show</c>

00:00:07.130 --> 00:00:07.140 align:start position:0%
to the show
<SP>

00:00:07.140 --> 00:00:11.060 align:start position:0%
to the show
today<00:00:07.620><c> we</c><00:00:07.770><c> play</c>
`

func TestCleanVTT(t *testing.T) {
	out, err := CleanVTT(strings.NewReader(strings.ReplaceAll(rollingCaptions, "<SP>", " ")))
	require.NoError(t, err)

	assert.Equal(t, "WEBVTT\n\n"+
		"00:00:00.000 --> 00:00:04.280\nhello and welcome\n\n"+
		"00:00:04.290 --> 00:00:07.130\nto the show\n\n"+
		"00:00:07.140 --> 00:00:11.060\ntoday we play\n\n", string(out))
}

func TestCleanVTTEmpty(t *testing.T) {
	out, err := CleanVTT(strings.NewReader("WEBVTT\n\n"))
	require.NoError(t, err)
	assert.Equal(t, "WEBVTT\n\n", string(out))
}

func TestValidateTranscriptLang(t *testing.T) {
	assert.NoError(t, ValidateTranscriptLang(""))
	assert.NoError(t, ValidateTranscriptLang("pt"))
	assert.NoError(t, ValidateTranscriptLang("pt-orig"))
	assert.NoError(t, ValidateTranscriptLang("zh-Hans"))
	assert.Error(t, ValidateTranscriptLang("../pt"))
	assert.Error(t, ValidateTranscriptLang("p"))
	assert.Error(t, ValidateTranscriptLang("pt,en"))
}

func TestTranscriptName(t *testing.T) {
	cfg := &Config{ID: "test", TranscriptLang: "pt", FilenameTemplate: "{{pub_date}}_{{id}}"}
	episode := &model.Episode{ID: "abc"}
	assert.Equal(t, "0000-00-00_abc.pt.vtt", TranscriptName(cfg, episode))
}

func TestRenderXMLTranscripts(t *testing.T) {
	feed := model.Feed{
		Episodes: []*model.Episode{
			{ID: "aaa", Status: model.EpisodeDownloaded, Title: "ONE", Description: "d"},
			{ID: "bbb", Status: model.EpisodeDownloaded, Title: "TWO", Description: "d"},
		},
	}
	cfg := Config{ID: "test", TranscriptLang: "pt"}

	podcast, err := Build(context.Background(), &feed, &cfg, "http://localhost/")
	require.NoError(t, err)

	out := RenderXMLWith(podcast, &feed, &cfg, RenderOptions{
		Hostname:    "https://example.com/",
		Transcripts: map[string]bool{"aaa": true},
	})

	assert.Contains(t, out, `<guid>aaa</guid>`+"\n      "+`<podcast:transcript url="https://example.com/test/aaa.pt.vtt" type="text/vtt" language="pt"/>`)
	assert.Equal(t, 1, strings.Count(out, "<podcast:transcript"), "only episodes with a transcript get the tag")
	assert.Contains(t, out, `<rss xmlns:podcast="https://podcastindex.org/namespace/1.0" `)
}

func TestRenderXMLTranscriptsDisabled(t *testing.T) {
	feed := model.Feed{
		Episodes: []*model.Episode{
			{ID: "aaa", Status: model.EpisodeDownloaded, Title: "ONE", Description: "d"},
		},
	}
	cfg := Config{ID: "test"}

	podcast, err := Build(context.Background(), &feed, &cfg, "http://localhost/")
	require.NoError(t, err)

	out := RenderXMLWith(podcast, &feed, &cfg, RenderOptions{Hostname: "https://example.com", Transcripts: map[string]bool{"aaa": true}})
	assert.NotContains(t, out, "podcast:transcript", "no transcript_lang means no tags")
	assert.Equal(t, podcast.String(), out)
}
