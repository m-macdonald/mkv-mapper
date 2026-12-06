package disc

import (
	"fmt"

	"m-macdonald/mkv-mapper/internal/config"
	"m-macdonald/mkv-mapper/internal/util"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

const (
	cachePath       = "cache-path"
	discRoot        = "disc-root"
	episodeTemplate = "episode-template"
	extraTemplate   = "extra-template"
	makemkvPath     = "makemkv-path"
	mode            = "mode"
	movieTemplate   = "movie-template"
	outputDir       = "output-dir"
	unknownTemplate = "unknown-template"
)

var dfltMode = config.DefaultConfig().Disc.Rip.Mode

func registerRipFlags(cmd *cobra.Command) {
	registerBackupFlags(cmd)
	registerRipOutputDirFlag(cmd)
	registerModeFlag(cmd)
	registerTemplateFlags(cmd)
}

func registerBackupFlags(cmd *cobra.Command) {
	util.RegisterBoolFlag(
		cmd.Flags(),
		backup,
		config.DiscRipBackup,
		false,
		"Include a disc backup in this operation")
	util.RegisterStringFlag(
		cmd.Flags(),
		backupDir,
		config.DiscBackupOutputDirTemplate,
		"",
		fmt.Sprintf("template for the backup directory, e.g. ~/Videos/backup/{{.Disc.Label}}. Requires --%s", backup))
	util.AppendPreRunE(cmd, requireBackup)
}

// Checks the resolved config rather than the --backup flag, so a config-enabled backup also satisfies it.
func requireBackup(cmd *cobra.Command, args []string) error {
	if viper.GetBool(config.DiscRipBackup) {
		return nil
	}
	for _, name := range []string{backupDir, keepBackup} {
		if cmd.Flags().Changed(name) {
			return util.WithUsageHint(cmd, fmt.Errorf("--%s requires --%s", name, backup))
		}
	}
	return nil
}

func registerTemplateFlags(cmd *cobra.Command) {
	util.RegisterStringFlag(cmd.Flags(), movieTemplate, config.TemplateMovie, "", "File naming template for movies")
	util.RegisterStringFlag(cmd.Flags(), episodeTemplate, config.TemplateEpisode, "", "File naming template for TV episodes")
	util.RegisterStringFlag(cmd.Flags(), extraTemplate, config.TemplateExtra, "", "File naming template for extras, trailers, deleted scenes, etc.")
	util.RegisterStringFlag(cmd.Flags(), unknownTemplate, config.TemplateUnknown, "", "File naming template for titles not identified by TheDiscDB")
}

func registerRipOutputDirFlag(cmd *cobra.Command) {
	util.RegisterStringFlag(
		cmd.Flags(),
		outputDir,
		config.DiscRipOutputDirTemplate,
		"",
		"template for the output directory, e.g. ~/Videos/{{.Media.Title}} ({{.Media.Year}})")
}

func registerModeFlag(cmd *cobra.Command) {
	util.RegisterVarFlag(
		cmd.Flags(),
		&dfltMode,
		mode,
		config.DiscRipMode,
		"Mode to execute in")
}
