package translate

import (
	"context"
	"testing"
)

func songLines(n int) []SongLine {
	out := make([]SongLine, n)
	for i := range out {
		out[i] = SongLine{ID: i, Start: float64(i) * 2, End: float64(i)*2 + 1.5, EN: "la"}
	}
	return out
}

func TestFindSongs(t *testing.T) {
	f := &fakeLLM{replies: []string{
		`{"songs":[{"from":2,"to":5},{"from":9,"to":9}]}`,       // the second range is too short
		`{"songs":[{"from":1,"to":100}]}`,                       // outside the window: retried
		"```json\n{\"songs\":[{\"from\":100,\"to\":103}]}\n```", // second window
	}}
	got, err := (&Translator{LLM: f}).FindSongs(context.Background(), songLines(SongWindow+10))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 3 || len(got) != 8 || !got[2] || !got[5] || !got[103] || got[9] || got[1] {
		t.Fatalf("calls %d, songs %v", len(f.calls), got)
	}
}

func TestFindSongsNoneAndBadAnswer(t *testing.T) {
	got, err := (&Translator{LLM: &fakeLLM{replies: []string{`{"songs":[]}`}}}).FindSongs(context.Background(), songLines(3))
	if err != nil || len(got) != 0 {
		t.Fatalf("%v %v", got, err)
	}
	if _, err := (&Translator{LLM: &fakeLLM{replies: []string{`{}`, `{"lines":[]}`}}}).FindSongs(context.Background(), songLines(3)); err == nil {
		t.Fatal("an answer without songs must fail, not mean no songs")
	}
}
