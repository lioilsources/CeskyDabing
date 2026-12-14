package translate

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

const reviewPrompt = `Jsi přísný redaktor českého dabingu dětského seriálu. Dostaneš anglické repliky a jejich hrubý český překlad. Oprav ho tak, aby zněl jako z profesionálního dabingu.
U každé repliky zkontroluj:
- smysl: překlad říká totéž co originál v téhle scéně; doslovně přeložené idiomy a slovní hříčky nahraď přirozeným českým ekvivalentem; přepis angličtiny může obsahovat chyby, řiď se dějem;
- rod: tvary sloves a přídavných jmen odpovídají pohlaví toho, kdo mluví (pole postava), a toho, o kom nebo ke komu mluví;
- čeština: správný pád, 5. pád v oslovení, žádná neexistující slova, žádná ponechaná angličtina;
- návaznost: věta rozdělená do více replik dává dohromady jednu správnou českou větu; stejné výrazy překládej stejně;
- tykání a vykání mezi postavami se v průběhu scény nemění;
- jména a výrazy z glosáře přesně podle glosáře;
- délka: cs nesmí mít víc znaků než max_znaku; delší repliku zkrať, ale zachovej smysl.
Dobré repliky neměň. Když si opravou nejsi jistý, nech původní překlad; nevymýšlej slova ani tvary. Odpověz jen JSON objektem s opravenými replikami, beze změn vrať prázdný seznam: {"lines":[{"id":<id>,"cs":"<opravený překlad>"}]}`

type reviewLine struct {
	ID        int    `json:"id"`
	Character string `json:"postava"`
	EN        string `json:"en"`
	CS        string `json:"cs"`
	Chars     int    `json:"znaku"`
	MaxChars  int    `json:"max_znaku"`
}

// ReviewBatch keeps one review call short; smaller batches also get more
// careful corrections.
const ReviewBatch = 10

// review lets the reviewer model correct a translated scene in place, in
// batches of ReviewBatch lines; the lines before a batch are its context.
func (t *Translator) review(ctx context.Context, scene []Line, prev []string, got map[int]string) error {
	ctxLines := append([]string(nil), prev...)
	for len(scene) > 0 {
		n := min(ReviewBatch, len(scene))
		if err := t.reviewBatch(ctx, scene[:n], ctxLines, got); err != nil {
			return err
		}
		for _, l := range scene[:n] {
			ctxLines = append(ctxLines, fmt.Sprintf("%s: %s", l.Character, got[l.ID]))
		}
		if len(ctxLines) > ContextLines {
			ctxLines = ctxLines[len(ctxLines)-ContextLines:]
		}
		scene = scene[n:]
	}
	return nil
}

func (t *Translator) reviewBatch(ctx context.Context, scene []Line, prev []string, got map[int]string) error {
	in := make([]reviewLine, len(scene))
	maxChars := map[int]int{}
	for i, l := range scene {
		in[i] = reviewLine{ID: l.ID, Character: l.Character, EN: l.EN, CS: got[l.ID],
			Chars: utf8.RuneCountInString(got[l.ID]), MaxChars: l.MaxChars}
		maxChars[l.ID] = l.MaxChars
	}
	task, _ := json.MarshalIndent(in, "", " ")
	var ans struct {
		Lines *[]struct {
			ID int    `json:"id"`
			CS string `json:"cs"`
		} `json:"lines"`
	}
	msgs := []Message{{Role: "system", Content: reviewPrompt}, {Role: "user", Content: t.context(prev) + "Repliky ke kontrole:\n" + string(task)}}
	err := t.askJSON(ctx, t.Reviewer, msgs, &ans, func() error {
		if ans.Lines == nil {
			return fmt.Errorf("llm: v odpovědi chybí lines")
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("kontrola překladu: %w", err)
	}
	for _, l := range *ans.Lines {
		limit, ok := maxChars[l.ID]
		cs := strings.TrimSpace(l.CS)
		// A correction must not push a line over its limit, or further over it.
		if !ok || cs == "" || utf8.RuneCountInString(cs) > max(limit, utf8.RuneCountInString(got[l.ID])) {
			continue
		}
		got[l.ID] = cs
	}
	return nil
}
