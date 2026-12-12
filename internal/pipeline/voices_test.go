package pipeline

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lioilsources/CeskyDabing/internal/media"
	"github.com/lioilsources/CeskyDabing/internal/store/db"
)

func TestAddVoice(t *testing.T) {
	root := t.TempDir()
	in := filepath.Join(t.TempDir(), "in.wav")
	rec := func(s int) {
		a := &media.Audio{Rate: 1000, Channels: 2, Samples: make([]float32, 2000*s)}
		for i := range a.Samples {
			a.Samples[i] = 0.01
		}
		if err := media.WriteWAV(in, a); err != nil {
			t.Fatal(err)
		}
	}
	rec(3)
	if _, err := AddVoice(root, "olin", in, false); err == nil {
		t.Fatal("a 3 s recording must be refused")
	}
	rec(40)
	if s, err := AddVoice(root, "olin", in, false); err != nil || s != VoiceMaxS {
		t.Fatalf("%v %v", s, err)
	}
	if _, err := AddVoice(root, "olin", in, false); err == nil {
		t.Fatal("an existing voice must not be overwritten silently")
	}
	if _, err := AddVoice(root, "../x", in, false); err == nil {
		t.Fatal("a name outside voices/ must be refused")
	}
}

func TestRecordedVoiceAndOwnRights(t *testing.T) {
	root := t.TempDir()
	dir := SeriesDir(root, "s")
	os.MkdirAll(dir, 0o755)
	write := func(y string) {
		if err := os.WriteFile(filepath.Join(dir, FileCast), []byte(y), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	segs := []db.ListSegmentsForTTSRow{{CharacterName: "Sandy", RefPath: "refs/Sandy.wav"}, {CharacterName: "Patrik"}}
	ep := &Episode{Series: "s"}
	f := &fakeTTS{}
	step := Synthesize{Root: root, TTS: f, Rights: RightsOwn}

	// Declared as the owner's voice, yet Sandy would use the original actor.
	write("characters:\n- {name: Sandy, strategy: A}\n- {name: Patrik, strategy: B, voice: olin}\n")
	if _, err := step.voices(context.Background(), ep, segs); err == nil || !strings.Contains(err.Error(), "Sandy") || len(f.voices) != 0 {
		t.Fatalf("nothing may be uploaded: %v %v", err, f.voices)
	}

	write("default_voice: olin\ncharacters:\n- {name: Sandy, strategy: B, voice: olin-sandy}\n- {name: Patrik, strategy: B}\n")
	got, err := step.voices(context.Background(), ep, segs)
	if err != nil || len(got) != 2 {
		t.Fatalf("%v %v", got, err)
	}
	if f.voices[0].RefPath != filepath.Join(root, "voices", "olin-sandy", "ref.wav") || f.voices[1].RefPath != filepath.Join(root, "voices", "olin", "ref.wav") {
		t.Fatalf("%+v", f.voices)
	}
}
