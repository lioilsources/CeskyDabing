package pipeline

import (
	"context"
	"log/slog"
	"math"
	"path/filepath"

	"github.com/lioilsources/CeskyDabing/internal/media"
	"github.com/lioilsources/CeskyDabing/internal/store"
	"github.com/lioilsources/CeskyDabing/internal/store/db"
	"github.com/lioilsources/CeskyDabing/internal/translate"
)

const FileSongs = "songs.json"

// Songs marks sung segments (segments.is_song). Later steps leave them in the
// original: no character, no voice reference, no translation, no synthesis.
type Songs struct {
	Store *store.Store
	LLM   translate.LLM
	Log   *slog.Logger
}

// SongSegment is one entry of songs.json.
type SongSegment struct {
	Idx   int     `json:"idx"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	EN    string  `json:"en"`
}

func (s Songs) Run(ctx context.Context, ep *Episode) (Outputs, error) {
	segs, err := s.Store.ListSegments(ctx, ep.ID)
	if err != nil {
		return nil, err
	}
	vocals, err := media.ReadWAV(filepath.Join(ep.WorkDir, FileVocals))
	if err != nil {
		return nil, err
	}
	background, err := media.ReadWAV(filepath.Join(ep.WorkDir, FileBackground))
	if err != nil {
		return nil, err
	}
	vocals, background = vocals.Mono(), background.Mono()

	lines := make([]translate.SongLine, 0, len(segs))
	for _, sg := range segs {
		lines = append(lines, translate.SongLine{
			ID: int(sg.Idx), Start: math.Round(sg.StartS*10) / 10, End: math.Round(sg.EndS*10) / 10, EN: sg.TextEn,
			VoiceOverMusic: int(math.Round(snr(vocals.Slice(sg.StartS, sg.EndS), background.Slice(sg.StartS, sg.EndS)))),
		})
	}
	tr := &translate.Translator{LLM: loggedLLM{LLM: s.LLM, store: s.Store, ep: ep, step: "songs"}, CheckModel: RejectFallback}
	songs, err := tr.FindSongs(ctx, lines)
	if err != nil {
		return nil, err
	}

	out := []SongSegment{}
	err = s.Store.Tx(ctx, func(q *db.Queries) error {
		for _, sg := range segs {
			var v int64
			if songs[int(sg.Idx)] {
				v = 1
				out = append(out, SongSegment{Idx: int(sg.Idx), Start: sg.StartS, End: sg.EndS, EN: sg.TextEn})
			}
			if err := q.SetSegmentSong(ctx, db.SetSegmentSongParams{IsSong: v, EpisodeID: ep.ID, Idx: sg.Idx}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.Log.Info("písničky zůstanou v originále", "segments", len(out))
	if err := media.WriteJSON(filepath.Join(ep.WorkDir, FileSongs), out); err != nil {
		return nil, err
	}
	return Outputs{"songs": FileSongs}, nil
}
