package translate

import (
	"context"
	"strings"
	"testing"
)

func TestAssignLines(t *testing.T) {
	f := &fakeLLM{replies: []string{
		"nonsense", // retried
		`{"lines":[{"id":0,"character":"Sandy"},{"id":1,"character":"Nikdo"}]}`,
	}}
	tr := &Translator{LLM: f, Series: "s", Roles: []Role{{Name: "Sandy", Gender: "žena", Notes: "veverka"}, {Name: "Patrik"}}}
	got, err := tr.AssignLines(context.Background(), []AssignLine{
		{ID: 0, Guess: "Patrik", EN: "a"}, {ID: 1, Guess: "Patrik", EN: "b"}, {ID: 2, Guess: "", EN: "c"},
	})
	if err != nil {
		t.Fatal(err)
	}
	// An unknown name and a missing line keep the guess.
	if got[0] != "Sandy" || got[1] != "Patrik" || got[2] != "" || len(f.calls) != 2 {
		t.Fatalf("%v, calls %d", got, len(f.calls))
	}
	if !strings.Contains(f.calls[0], "- Sandy (žena; veverka)") {
		t.Fatalf("role sheet missing: %s", f.calls[0])
	}
}

func TestTranslateReview(t *testing.T) {
	rev := &fakeLLM{replies: []string{`{"lines":[{"id":1,"cs":"Oprava"},{"id":99,"cs":"cizí"},{"id":0,"cs":""}]}`}}
	tr := &Translator{LLM: &fakeLLM{}, Reviewer: rev, Roles: []Role{{Name: "Bandit", Gender: "muž"}}}
	got, err := tr.Translate(context.Background(), lines([2]float64{0, 1}, [2]float64{1, 2}))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "cs-0" || got[1] != "Oprava" {
		t.Fatalf("%v", got)
	}
	if !strings.Contains(rev.calls[0], "Bandit (muž)") || !strings.Contains(rev.calls[0], `"cs": "cs-0"`) {
		t.Fatalf("review prompt: %s", rev.calls[0])
	}
	tr.Reviewer = &fakeLLM{replies: []string{"x", "y"}}
	if _, err := tr.Translate(context.Background(), lines([2]float64{0, 1})); err == nil {
		t.Fatal("a broken review must not pass silently")
	}
}

func TestReviewBatchesAndLength(t *testing.T) {
	var spans [][2]float64
	for i := range ReviewBatch + 2 {
		spans = append(spans, [2]float64{float64(i), float64(i + 1)})
	}
	rev := &fakeLLM{replies: []string{`{"lines":[{"id":1,"cs":"` + strings.Repeat("x", 40) + `"},{"id":2,"cs":"Ok"}]}`}}
	tr := &Translator{LLM: &fakeLLM{}, Reviewer: rev}
	got, err := tr.Translate(context.Background(), lines(spans...))
	if err != nil {
		t.Fatal(err)
	}
	// An over-long correction is dropped, a short one kept.
	if got[1] != "cs-1" || got[2] != "Ok" || len(rev.calls) != 2 {
		t.Fatalf("%v, calls %d", got, len(rev.calls))
	}
	if !strings.Contains(rev.calls[1], "Bandit: cs-9") {
		t.Fatalf("second batch lacks the first one as context: %s", rev.calls[1])
	}
}
