package cmd

import (
	"slices"
	"testing"

	"m-macdonald/mkv-mapper/internal/config"
	"m-macdonald/mkv-mapper/internal/util"

	"github.com/google/go-cmp/cmp"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func TestEveryConfigKeyHasFlag(t *testing.T) {
	var flagKeys []string
	var visit func(cmd *cobra.Command)
	visit = func(cmd *cobra.Command) {
		collect := func(flag *pflag.Flag) {
			flagKeys = append(flagKeys, flag.Annotations[util.ViperKeyAnnotation]...)
		}
		cmd.LocalFlags().VisitAll(collect)
		cmd.PersistentFlags().VisitAll(collect)
		for _, child := range cmd.Commands() {
			visit(child)
		}
	}
	visit(rootCmd)

	slices.Sort(flagKeys)
	flagKeys = slices.Compact(flagKeys)
	want := slices.Clone(config.Keys)
	slices.Sort(want)

	if diff := cmp.Diff(want, flagKeys); diff != "" {
		t.Fatalf("config keys without a flag, or flags without a key (-Keys +flags):\n%s", diff)
	}
}
