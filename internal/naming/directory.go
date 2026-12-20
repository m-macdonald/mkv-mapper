package naming

import (
	"m-macdonald/mkv-mapper/internal/discdb"
)

type RipDirContext struct {
	Media discdb.Media
	Disc  discdb.Disc
}

type BackupDirContext struct {
	Label string
}

type outputDirVars struct {
	Media TemplateMedia
	Disc  TemplateDisc
}

type backupOutputDirVars struct {
	Disc templateDiscIdentity
}

type templateDiscIdentity struct {
	Label string
}

func NewRipOutputDirGenerator(tmplText string) (Generator[RipDirContext], error) {
	return newGenerator("ripOutputDir", tmplText, func(ctx RipDirContext) outputDirVars {
		return outputDirVars{
			Media: TemplateMedia{
				Title: sanitizeSegment(ctx.Media.Title),
				Year:  ctx.Media.Year,
				Type:  ctx.Media.Type,
			},
			Disc: TemplateDisc{
				ContentHash: ctx.Disc.ContentHash,
				Format:      ctx.Disc.Format,
				Name:        sanitizeSegment(ctx.Disc.Name),
				Slug:        ctx.Disc.Slug,
			},
		}
	})
}

func NewBackupOutputDirGenerator(tmplText string) (Generator[BackupDirContext], error) {
	return newGenerator("backupOutputDir", tmplText, func(ctx BackupDirContext) backupOutputDirVars {
		return backupOutputDirVars{
			Disc: templateDiscIdentity{Label: sanitizeSegment(ctx.Label)},
		}
	})
}
