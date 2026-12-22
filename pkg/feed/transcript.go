package feed

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/pkg/errors"

	"github.com/mxpv/podsync/pkg/model"
)

var (
	transcriptLangPattern = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]+)*$`)
	vttInlineTagPattern   = regexp.MustCompile(`<[^>]*>`)
)

// ValidateTranscriptLang checks a transcript_lang value such as "pt", "en" or "pt-orig".
// An empty value is valid and disables transcripts.
func ValidateTranscriptLang(lang string) error {
	if lang == "" {
		return nil
	}
	if !transcriptLangPattern.MatchString(lang) {
		return errors.Errorf("transcript_lang %q must be a language code such as \"en\", \"pt\" or \"pt-orig\"", lang)
	}
	return nil
}

// TranscriptName is the file name (without the feed directory) of an episode's transcript.
func TranscriptName(feedConfig *Config, episode *model.Episode) string {
	return fmt.Sprintf("%s.%s.vtt", EpisodeBaseName(feedConfig, episode), feedConfig.TranscriptLang)
}

// CleanVTT turns a WebVTT file with YouTube's rolling automatic captions into a readable one.
//
// YouTube's automatic captions repeat each line in two or three consecutive cues (the previous
// line stays on screen while the next one is typed) and carry per-word timing tags such as
// <00:00:01.909><c>. CleanVTT drops the tags and the cue settings, and keeps in each cue only the
// lines that were not already in the cue before it. Cues left without text are removed.
func CleanVTT(r io.Reader) ([]byte, error) {
	var (
		out       bytes.Buffer
		scanner   = bufio.NewScanner(r)
		block     []string
		prevLines = map[string]struct{}{}
	)

	// Captions for a long episode have long lines of text, raise the default 64 KiB limit.
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	out.WriteString("WEBVTT\n\n")

	flush := func() {
		defer func() { block = block[:0] }()

		timing := -1
		for i, line := range block {
			if strings.Contains(line, "-->") {
				timing = i
				break
			}
		}
		if timing < 0 {
			return // header, NOTE or STYLE block
		}

		fields := strings.Fields(block[timing])
		if len(fields) < 3 {
			return
		}

		var (
			lines   []string
			current = map[string]struct{}{}
		)
		for _, raw := range block[timing+1:] {
			line := strings.TrimSpace(vttInlineTagPattern.ReplaceAllString(raw, ""))
			if line == "" {
				continue
			}
			current[line] = struct{}{}
			if _, seen := prevLines[line]; !seen {
				lines = append(lines, line)
			}
		}
		prevLines = current

		if len(lines) == 0 {
			return
		}

		fmt.Fprintf(&out, "%s --> %s\n%s\n\n", fields[0], fields[2], strings.Join(lines, "\n"))
	}

	for scanner.Scan() {
		line := strings.TrimRight(strings.TrimPrefix(scanner.Text(), "\ufeff"), "\r")
		// Only a truly empty line ends a cue: YouTube puts lines holding a single space inside cues.
		if line == "" {
			flush()
			continue
		}
		block = append(block, line)
	}
	flush()

	if err := scanner.Err(); err != nil {
		return nil, errors.Wrap(err, "failed to read captions")
	}

	return out.Bytes(), nil
}
