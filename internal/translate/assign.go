package translate

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Windows of the line assignment; the already assigned lines before a window
// are given as context.
const (
	AssignWindow  = 60
	AssignContext = 12
)

// Role is one character as the LLM sees it.
type Role struct {
	Name   string
	Gender string
	Notes  string
}

// AssignLine is one spoken line with the character the voice suggests.
type AssignLine struct {
	ID    int     `json:"id"`
	Start float64 `json:"start"`
	Guess string  `json:"voice_guess"`
	EN    string  `json:"en"`
}

const assignPrompt = `You get consecutive lines of an automatic transcript of a children's animated series and the list of characters. Decide WHO SPEAKS each line.
Rules:
- voice_guess comes from automatic speaker recognition. It is right most of the time, but it mixes up characters, mostly when they shout, whisper, change their voice or speak over music. Keep it unless the dialogue clearly says otherwise.
- Use the logic of the dialogue: who is addressed (a character does not address themselves by name), who answers whom, who knows what, which of them is in the scene, typical phrases.
- A sentence split over several lines belongs to one speaker.
- Use only names from the list, written exactly the same way.
Answer only with JSON that has every id from the input: {"lines":[{"id":<id>,"character":"<name>"}]}`

func roleSheet(roles []Role) string {
	var b strings.Builder
	for _, r := range roles {
		fmt.Fprintf(&b, "- %s", r.Name)
		var info []string
		for _, s := range []string{r.Gender, r.Notes} {
			if s != "" {
				info = append(info, s)
			}
		}
		if len(info) > 0 {
			fmt.Fprintf(&b, " (%s)", strings.Join(info, "; "))
		}
		b.WriteByte('\n')
	}
	return strings.TrimRight(b.String(), "\n")
}

// AssignLines returns the character of every line by the story. A line the LLM
// leaves out or gives an unknown name keeps its guess.
func (t *Translator) AssignLines(ctx context.Context, lines []AssignLine) (map[int]string, error) {
	known := map[string]bool{}
	for _, r := range t.Roles {
		known[r.Name] = true
	}
	out := map[int]string{}
	var prev []string
	for lo := 0; lo < len(lines); lo += AssignWindow {
		win := lines[lo:min(lo+AssignWindow, len(lines))]
		var user strings.Builder
		fmt.Fprintf(&user, "Series: %s\n\nCharacters:\n%s\n\n", t.Series, roleSheet(t.Roles))
		if len(prev) > 0 {
			fmt.Fprintf(&user, "Previous lines, already decided:\n%s\n\n", strings.Join(prev, "\n"))
		}
		user.WriteString("Lines:\n")
		for _, l := range win {
			b, _ := json.Marshal(l)
			user.Write(b)
			user.WriteByte('\n')
		}
		var ans struct {
			Lines []struct {
				ID        int    `json:"id"`
				Character string `json:"character"`
			} `json:"lines"`
		}
		err := t.askJSON(ctx, t.LLM, []Message{{Role: "system", Content: assignPrompt}, {Role: "user", Content: user.String()}}, &ans, func() error {
			if len(ans.Lines) == 0 {
				return fmt.Errorf("llm: žádná replika v odpovědi")
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("přiřazení postav: %w", err)
		}
		got := map[int]string{}
		for _, l := range ans.Lines {
			if known[l.Character] {
				got[l.ID] = l.Character
			}
		}
		for _, l := range win {
			name := got[l.ID]
			if name == "" {
				name = l.Guess
			}
			out[l.ID] = name
			prev = append(prev, name+": "+l.EN)
		}
		prev = prev[max(0, len(prev)-AssignContext):]
	}
	return out, nil
}

// askJSON decodes the answer of llm into ans and validates it; one retry.
func (t *Translator) askJSON(ctx context.Context, llm LLM, msgs []Message, ans any, valid func() error) error {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		text, model, err := llm.Complete(ctx, msgs)
		if err == nil && t.CheckModel != nil {
			err = t.CheckModel(model)
		}
		if err == nil {
			if err = json.Unmarshal([]byte(extractJSON(text)), ans); err != nil {
				err = fmt.Errorf("llm: odpověď není JSON: %w", err)
			} else if err = valid(); err == nil {
				return nil
			}
		}
		lastErr = err
		if ctx.Err() != nil {
			break
		}
	}
	return lastErr
}
