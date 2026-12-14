package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/lioilsources/CeskyDabing/internal/cast"
	"github.com/lioilsources/CeskyDabing/internal/media"
	"github.com/lioilsources/CeskyDabing/internal/store"
	"github.com/lioilsources/CeskyDabing/internal/store/db"
	"github.com/lioilsources/CeskyDabing/internal/translate"
)

const FileAssign = "assign.json"

// Assign corrects who speaks each line by the story: diarization mixes up
// characters that shout or change their voice. It needs named characters, so
// with only UNKNOWN_n in cast.yaml the voices decide alone.
type Assign struct {
	Store *store.Store
	Root  string
	LLM   translate.LLM
	Log   *slog.Logger
}

// AssignChange is one entry of assign.json: a line moved to another character.
type AssignChange struct {
	Idx  int     `json:"idx"`
	At   float64 `json:"start"`
	From string  `json:"from"`
	To   string  `json:"to"`
	EN   string  `json:"en"`
}

func (s Assign) Run(ctx context.Context, ep *Episode) (Outputs, error) {
	c, err := cast.Load(filepath.Join(SeriesDir(s.Root, ep.Series), FileCast))
	if err != nil {
		return nil, err
	}
	changes := []AssignChange{}
	if named := namedCharacters(c); named < 2 {
		s.Log.Warn("postavy nejsou pojmenované, mluvčí zůstanou podle hlasu; pojmenuj je v cast.yaml a pusť --from identify")
	} else if changes, err = s.assign(ctx, ep, c); err != nil {
		return nil, err
	}
	if err := media.WriteJSON(filepath.Join(ep.WorkDir, FileAssign), changes); err != nil {
		return nil, err
	}
	return Outputs{"assign": FileAssign}, nil
}

func namedCharacters(c *cast.Cast) int {
	n := 0
	for _, ch := range c.Characters {
		if ch.SameAs == "" && !strings.HasPrefix(ch.Name, cast.UnknownPrefix) {
			n++
		}
	}
	return n
}

// Roles lists the characters of cast.yaml for the prompts.
func Roles(c *cast.Cast) []translate.Role {
	var out []translate.Role
	for _, ch := range c.Characters {
		if ch.SameAs == "" {
			out = append(out, translate.Role{Name: ch.Name, Gender: ch.Gender, Notes: ch.Notes})
		}
	}
	return out
}

func (s Assign) assign(ctx context.Context, ep *Episode, c *cast.Cast) ([]AssignChange, error) {
	segs, err := s.Store.ListSegments(ctx, ep.ID)
	if err != nil {
		return nil, err
	}
	// The guess comes from identify.json, not from the DB, so a rerun starts
	// from the voices again.
	b, err := os.ReadFile(filepath.Join(ep.WorkDir, FileIdentify))
	if err != nil {
		return nil, err
	}
	var ident []cast.Assignment
	if err := json.Unmarshal(b, &ident); err != nil {
		return nil, fmt.Errorf("%s: %w", FileIdentify, err)
	}
	guess := map[string]string{}
	for _, a := range ident {
		guess[a.Speaker] = a.Character
	}
	rows, err := s.Store.ListCharacters(ctx, ep.SeriesID)
	if err != nil {
		return nil, err
	}
	charID := map[string]int64{}
	for _, r := range rows {
		charID[r.Name] = r.ID
	}

	var lines []translate.AssignLine
	for _, sg := range segs {
		if sg.IsSong == 0 {
			lines = append(lines, translate.AssignLine{ID: int(sg.Idx), Start: math.Round(sg.StartS*10) / 10, Guess: guess[sg.Speaker], EN: sg.TextEn})
		}
	}
	tr := &translate.Translator{
		LLM: loggedLLM{LLM: s.LLM, store: s.Store, ep: ep, step: "assign"}, CheckModel: RejectFallback,
		Series: ep.Series, Roles: Roles(c),
	}
	who, err := tr.AssignLines(ctx, lines)
	if err != nil {
		return nil, err
	}
	changes := []AssignChange{}
	err = s.Store.Tx(ctx, func(q *db.Queries) error {
		for _, l := range lines {
			name := who[l.ID]
			var id *int64
			if v, ok := charID[name]; ok {
				id = &v
			}
			if err := q.SetSegmentCharacter(ctx, db.SetSegmentCharacterParams{CharacterID: id, EpisodeID: ep.ID, Idx: int64(l.ID)}); err != nil {
				return err
			}
			if name != l.Guess {
				changes = append(changes, AssignChange{Idx: l.ID, At: l.Start, From: l.Guess, To: name, EN: l.EN})
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.Log.Info("mluvčí opravení podle děje", "lines", len(lines), "changed", len(changes))
	return changes, nil
}
