package pipeline

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/lioilsources/CeskyDabing/internal/cast"
	"github.com/lioilsources/CeskyDabing/internal/media"
)

// DirVoices holds recorded voices shared by all series: voices/<name>/ref.wav.
const DirVoices = "voices"

// RightsOwn declares "I am the speaker". It can never be true for a reference
// cut out of an episode.
const RightsOwn = "own"

var reVoiceName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// VoicePath is the reference of a recorded voice under the storage root.
func VoicePath(root, name string) (string, error) {
	if !reVoiceName.MatchString(name) {
		return "", fmt.Errorf("hlas %q: povolená jsou malá písmena bez diakritiky, číslice, - a _", name)
	}
	return filepath.Join(root, DirVoices, name, "ref.wav"), nil
}

// recordedVoice returns the recorded voice of a strategy B character, or ""
// when the character uses the clip from the episode.
func recordedVoice(c *cast.Cast, name string) (string, error) {
	for _, ch := range c.Characters {
		if ch.Name != name || ch.Strategy != "B" {
			continue
		}
		v := ch.Voice
		if v == "" {
			v = c.DefaultVoice
		}
		if v == "" {
			return "", fmt.Errorf("%s má strategii B, ale v cast.yaml chybí voice i default_voice", name)
		}
		return v, nil
	}
	return "", nil
}

// Limits of a recorded reference.
const (
	VoiceMinS = 6.0
	VoiceMaxS = 30.0
)

// AddVoice turns a 48 kHz WAV of a recording into voices/<name>/ref.wav: mono,
// fixed loudness, at most VoiceMaxS. It returns the reference length.
func AddVoice(root, name, wav string, replace bool) (float64, error) {
	out, err := VoicePath(root, name)
	if err != nil {
		return 0, err
	}
	if _, err := os.Stat(out); err == nil && !replace {
		return 0, fmt.Errorf("hlas %s už existuje, přepíše ho --replace", name)
	}
	a, err := media.ReadWAV(wav)
	if err != nil {
		return 0, err
	}
	a = a.Mono()
	length := float64(a.Frames()) / float64(a.Rate)
	if length < VoiceMinS {
		return 0, fmt.Errorf("nahrávka má %.1f s, potřeba je aspoň %.0f s, nejlépe 20–30 s", length, VoiceMinS)
	}
	ref := JoinRef(a, []RefSegment{{Start: 0, End: min(length, VoiceMaxS)}})
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return 0, err
	}
	if err := media.WriteWAV(out, ref); err != nil {
		return 0, err
	}
	return float64(ref.Frames()) / float64(ref.Rate), nil
}
