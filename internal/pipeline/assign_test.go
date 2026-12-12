package pipeline

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lioilsources/CeskyDabing/internal/store/db"
	"github.com/lioilsources/CeskyDabing/internal/workers/asr"
)

func TestAssignStep(t *testing.T) {
	r, ep, _ := setup(t)
	ctx := context.Background()
	root := t.TempDir()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	writeTranscript(t, ep.WorkDir, asr.Transcript{Speakers: []asr.Speaker{
		{Id: "SPK_00", Embedding: []float32{1, 0, 0}}, {Id: "SPK_01", Embedding: []float32{0, 1, 0}}, {Id: "SPK_02", Embedding: []float32{0, 0, 1}},
	}})
	for i, spk := range []string{"SPK_00", "SPK_01", "SPK_02"} {
		if err := r.Store.InsertSegment(ctx, db.InsertSegmentParams{EpisodeID: ep.ID, Idx: int64(i), Speaker: spk, TextEn: "x"}); err != nil {
			t.Fatal(err)
		}
	}
	ident := Identify{Store: r.Store, Root: root, Log: log}
	if _, err := ident.Run(ctx, ep); err != nil {
		t.Fatal(err)
	}
	step := Assign{Store: r.Store, Root: root, LLM: fixedLLM(`{"lines":[{"id":1,"character":"Sandy"}]}`), Log: log}

	// Only UNKNOWN_n: the voices decide, the LLM is not asked.
	if _, err := (Assign{Store: r.Store, Root: root, Log: log}).Run(ctx, ep); err != nil {
		t.Fatal(err)
	}

	castPath := filepath.Join(SeriesDir(root, "s"), FileCast)
	b, _ := os.ReadFile(castPath)
	s := strings.NewReplacer("name: UNKNOWN_1", "name: Sandy", "name: UNKNOWN_2", "name: Patrik",
		"name: UNKNOWN_3", "name: Sandy (křik)\n      same_as: Sandy").Replace(string(b))
	if err := os.WriteFile(castPath, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ident.Run(ctx, ep); err != nil {
		t.Fatal(err)
	}
	chars, _ := r.Store.ListCharacters(ctx, ep.SeriesID)
	if len(chars) != 2 {
		t.Fatalf("same_as must not be a character of its own: %+v", chars)
	}
	names := func() (out []string) {
		segs, _ := r.Store.ListSegmentsWithCharacter(ctx, ep.ID)
		for _, sg := range segs {
			out = append(out, sg.CharacterName)
		}
		return
	}
	if got := names(); !equal(got, []string{"Sandy", "Patrik", "Sandy"}) {
		t.Fatalf("by voice: %v", got)
	}
	if _, err := step.Run(ctx, ep); err != nil {
		t.Fatal(err)
	}
	if got := names(); !equal(got, []string{"Sandy", "Sandy", "Sandy"}) {
		t.Fatalf("by story: %v", got)
	}
}
