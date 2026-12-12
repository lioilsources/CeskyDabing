package pipeline

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/lioilsources/CeskyDabing/internal/media"
	"github.com/lioilsources/CeskyDabing/internal/store/db"
	"github.com/lioilsources/CeskyDabing/internal/translate"
	"github.com/lioilsources/CeskyDabing/internal/workers/asr"
)

type fixedLLM string

func (f fixedLLM) Complete(context.Context, []translate.Message) (string, string, error) {
	return string(f), "qwen36-agent", nil
}

func TestSongsStepAndIdentifySkipsSingers(t *testing.T) {
	r, ep, _ := setup(t)
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := os.MkdirAll(ep.WorkDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{FileVocals, FileBackground} {
		if err := media.WriteWAV(filepath.Join(ep.WorkDir, f), &media.Audio{Rate: 100, Channels: 1, Samples: make([]float32, 2000)}); err != nil {
			t.Fatal(err)
		}
	}
	for i, spk := range []string{"SPK_00", "SPK_01", "SPK_01", "SPK_00"} {
		if err := r.Store.InsertSegment(ctx, db.InsertSegmentParams{EpisodeID: ep.ID, Idx: int64(i), StartS: float64(i) * 4, EndS: float64(i)*4 + 3, Speaker: spk, TextEn: "x"}); err != nil {
			t.Fatal(err)
		}
	}
	songs := Songs{Store: r.Store, LLM: fixedLLM(`{"songs":[{"from":1,"to":2}]}`), Log: log}
	if _, err := songs.Run(ctx, ep); err != nil {
		t.Fatal(err)
	}
	segs, _ := r.Store.ListSegments(ctx, ep.ID)
	if segs[0].IsSong != 0 || segs[1].IsSong != 1 || segs[2].IsSong != 1 || segs[3].IsSong != 0 {
		t.Fatalf("%+v", segs)
	}

	writeTranscript(t, ep.WorkDir, asr.Transcript{Speakers: []asr.Speaker{
		{Id: "SPK_00", Embedding: []float32{1, 0}}, {Id: "SPK_01", Embedding: []float32{0, 1}},
	}})
	if _, err := (Identify{Store: r.Store, Root: t.TempDir(), Log: log}).Run(ctx, ep); err != nil {
		t.Fatal(err)
	}
	if chars, _ := r.Store.ListCharacters(ctx, ep.SeriesID); len(chars) != 1 {
		t.Fatalf("a speaker who only sings must not become a character: %+v", chars)
	}

	// A rerun that finds no song clears the old marks.
	songs.LLM = fixedLLM(`{"songs":[]}`)
	if _, err := songs.Run(ctx, ep); err != nil {
		t.Fatal(err)
	}
	if segs, _ = r.Store.ListSegments(ctx, ep.ID); segs[1].IsSong != 0 {
		t.Fatal("old song mark kept")
	}
}
