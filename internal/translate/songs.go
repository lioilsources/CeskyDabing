package translate

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Song detection windows: long enough to see a whole song with the dialogue
// around it; the overlap keeps a song on the boundary visible in one piece.
const (
	SongWindow  = 120
	SongOverlap = 30
	MinSongS    = 5.0 // a shorter range is a shout or a hummed word, not a song
)

// SongLine is one transcribed segment offered to the song detector.
type SongLine struct {
	ID    int     `json:"id"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	EN    string  `json:"en"`
	// VoiceOverMusic is the level of the voice above the background in dB; low
	// or negative values mean loud music (or noise) under the voice.
	VoiceOverMusic int `json:"voice_over_background_db"`
}

// SongRange is a sung passage, both ids inclusive.
type SongRange struct {
	From int `json:"from"`
	To   int `json:"to"`
}

const songPrompt = `You get consecutive lines of an automatic transcript of a children's animated series. Find the passages that are SUNG: the opening or closing theme and songs with lyrics.
Rules:
- A song is a run of neighbouring lines that reads as lyrics (verse, rhyme, chorus). Answer with ranges of ids, both ends included, covering the whole song including its first and last sung line.
- Spoken dialogue is not a song, even when it repeats (a character chanting or panicking "I'm ready!", "I don't need it!", cheering "Hip hip!"), and even when loud music plays under it.
- Spoken call and response right before a theme song is not part of the song.
- voice_over_background_db is only a hint: songs have music under the voice, but so does a lot of dialogue.
- The transcript may contain errors, mostly in lyrics.
- No songs is a common and valid answer.
Answer only with JSON: {"songs":[{"from":<id>,"to":<id>}]}`

// FindSongs returns the ids of sung lines. Lines must be in time order.
func (t *Translator) FindSongs(ctx context.Context, lines []SongLine) (map[int]bool, error) {
	out := map[int]bool{}
	for lo := 0; lo < len(lines); lo += SongWindow - SongOverlap {
		hi := min(lo+SongWindow, len(lines))
		if err := t.songWindow(ctx, lines[lo:hi], out); err != nil {
			return nil, err
		}
		if hi == len(lines) {
			break
		}
	}
	return out, nil
}

func (t *Translator) songWindow(ctx context.Context, win []SongLine, out map[int]bool) error {
	var user strings.Builder
	for _, l := range win {
		b, _ := json.Marshal(l)
		user.Write(b)
		user.WriteByte('\n')
	}
	msgs := []Message{{Role: "system", Content: songPrompt}, {Role: "user", Content: user.String()}}
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		ranges, err := t.askSongs(ctx, msgs, win)
		if err == nil {
			for _, r := range ranges {
				markSong(win, r, out)
			}
			return nil
		}
		lastErr = err
		if ctx.Err() != nil {
			break
		}
	}
	return fmt.Errorf("písničky: %w", lastErr)
}

func (t *Translator) askSongs(ctx context.Context, msgs []Message, win []SongLine) ([]SongRange, error) {
	text, model, err := t.LLM.Complete(ctx, msgs)
	if err == nil && t.CheckModel != nil {
		err = t.CheckModel(model)
	}
	if err != nil {
		return nil, err
	}
	var ans struct {
		Songs *[]SongRange `json:"songs"`
	}
	if err := json.Unmarshal([]byte(extractJSON(text)), &ans); err != nil {
		return nil, fmt.Errorf("llm: odpověď není JSON: %w", err)
	}
	if ans.Songs == nil {
		return nil, fmt.Errorf("llm: v odpovědi chybí songs")
	}
	first, last := win[0].ID, win[len(win)-1].ID
	for _, r := range *ans.Songs {
		if r.From > r.To || r.From < first || r.To > last {
			return nil, fmt.Errorf("llm: neplatný rozsah písničky %d–%d", r.From, r.To)
		}
	}
	return *ans.Songs, nil
}

func markSong(win []SongLine, r SongRange, out map[int]bool) {
	var ids []int
	var start, end float64
	for _, l := range win {
		if l.ID < r.From || l.ID > r.To {
			continue
		}
		if len(ids) == 0 {
			start = l.Start
		}
		end = l.End
		ids = append(ids, l.ID)
	}
	if end-start < MinSongS {
		return
	}
	for _, id := range ids {
		out[id] = true
	}
}
