package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/lioilsources/CeskyDabing/internal/media"
	"github.com/lioilsources/CeskyDabing/internal/pipeline"
)

func (a *app) voiceCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "voice", Short: "Nahrané hlasy (strategie B v cast.yaml)"}
	var replace bool
	add := &cobra.Command{
		Use:   "add <jméno> <nahrávka>",
		Short: "Uloží nahrávku (wav, m4a, mp3…) jako hlas voices/<jméno>/ref.wav",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := os.MkdirTemp("", "dub-voice")
			if err != nil {
				return err
			}
			defer os.RemoveAll(dir)
			wav := filepath.Join(dir, "in.wav")
			ff := media.FFmpeg{FFmpeg: a.cfg.FFmpeg, FFprobe: a.cfg.FFprobe}
			if err := ff.ExtractAudio(cmd.Context(), args[1], 0, wav); err != nil {
				return err
			}
			s, err := pipeline.AddVoice(a.cfg.Root, args[0], wav, replace)
			if err != nil {
				return err
			}
			fmt.Printf("hlas %s uložen (%.1f s)\n", args[0], s)
			return nil
		},
	}
	add.Flags().BoolVar(&replace, "replace", false, "přepsat existující hlas")
	cmd.AddCommand(add)
	return cmd
}
