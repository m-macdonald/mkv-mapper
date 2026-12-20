package naming

import (
	"fmt"
	"path/filepath"
	"strings"

	"m-macdonald/mkv-mapper/internal/discdb"
	"m-macdonald/mkv-mapper/internal/makemkv"
	"m-macdonald/mkv-mapper/internal/makemkv/lines"
)

const maxUniqueFilenameAttempts = 1000

type FilenameResolution struct {
	FinalName string
	Events    []FilenameEvent
}

type FilenameEvent struct {
	Code    WarningCode
	Message string
	Cause   error
}

type WarningCode string

const (
	WarningNamingFallback   WarningCode = "naming_fallback"
	WarningFilenameSuffixed WarningCode = "filename_suffixed"
	WarningUnknownItemType  WarningCode = "unknown_item_type"
)

func ResolveFilename(
	filenameGen Generator[FilenameContext],
	filenameContext FilenameContext,
	used map[string]struct{},
) (FilenameResolution, error) {
	var events []FilenameEvent

	// Without this, a matched title with an unrecognized type is indistinguishable from an unmatched one,
	// since both render with the unknown template.
	if item, ok := filenameContext.DiscDbTitle.ItemValue(); ok && templateTypeFromItemType(item.Type) == templateTypeUnknown {
		events = append(events, FilenameEvent{
			Code:    WarningUnknownItemType,
			Message: fmt.Sprintf("unrecognized DiscDB item type %q; using unknown template", item.Type),
		})
	}

	ext := filepath.Ext(filenameContext.MakeMkvTitle.OutputFilename)
	baseName, err := filenameGen(filenameContext)
	if err != nil {
		baseName = strings.TrimSuffix(filenameContext.MakeMkvTitle.OutputFilename, ext)
		events = append(events, FilenameEvent{
			Code:    WarningNamingFallback,
			Message: "failed to resolve configured filename; using MakeMKV filename",
			Cause:   err,
		})
	}

	sanitizedName := sanitizeSegment(baseName)

	finalName, collisionResolved, err := ensureUniqueFilename(
		sanitizedName,
		ext,
		filenameContext.MakeMkvTitle.TitleId,
		used)
	if err != nil {
		return FilenameResolution{}, err
	}
	if collisionResolved {
		events = append(events, FilenameEvent{
			Code:    WarningFilenameSuffixed,
			Message: "generated filename was not unique; appended title suffix",
		})
	}

	return FilenameResolution{
		FinalName: finalName,
		Events:    events,
	}, nil
}

func ensureUniqueFilename(
	baseName string,
	ext string,
	titleId lines.TitleId,
	used map[string]struct{},
) (string, bool, error) {
	filename := baseName + ext
	if _, exists := used[filename]; !exists {
		used[filename] = struct{}{}

		return filename, false, nil
	}

	filename = fmt.Sprintf("%s_t%d%s", baseName, titleId, ext)
	if _, exists := used[filename]; !exists {
		used[filename] = struct{}{}

		return filename, true, nil
	}

	// This should realistically never be needed.
	// It's even less likely that we exhaust the maxAttempts
	// If we do, something has gone quite wrong and we should exit
	for n := 1; n <= maxUniqueFilenameAttempts; n++ {
		filename = fmt.Sprintf("%s_t%d_%d%s", baseName, titleId, n, ext)
		if _, exists := used[filename]; !exists {
			used[filename] = struct{}{}

			return filename, true, nil
		}
	}

	return "", false, fmt.Errorf(
		"could not resolve unique filename for title %s after %d attempts",
		baseName,
		maxUniqueFilenameAttempts)
}

type FilenameContext struct {
	DiscDbMedia  discdb.Media
	DiscDbTitle  discdb.Title
	DiscDbDisc   discdb.Disc
	MakeMkvTitle makemkv.Title
}

// NewFilenameGenerator uses only the per-item-type fields of templates; RipDir and BackupDir are ignored.
func NewFilenameGenerator(templates Templates) (Generator[FilenameContext], error) {
	tmplByType := map[templateType]string{
		templateTypeMovie:   templates.Movie,
		templateTypeEpisode: templates.Episode,
		templateTypeExtra:   templates.Extra,
		templateTypeUnknown: templates.Unknown,
	}

	genByType := make(map[templateType]Generator[FilenameContext], len(tmplByType))
	for typ, tmpl := range tmplByType {
		gen, err := newGenerator(string(typ), tmpl, buildTemplateVars)
		if err != nil {
			return nil, err
		}
		genByType[typ] = gen
	}

	return func(titleCtx FilenameContext) (string, error) {
		typ := templateTypeUnknown
		if item, ok := titleCtx.DiscDbTitle.ItemValue(); ok {
			typ = templateTypeFromItemType(item.Type)
		}
		return genByType[typ](titleCtx)
	}, nil
}

type TemplateVars struct {
	Media   TemplateMedia
	Disc    TemplateDisc
	Title   TemplateTitle
	MakeMkv TemplateMakeMkvTitle

	Season    string
	Episode   string
	ItemTitle string
}

type TemplateMedia struct {
	Title string
	Year  int
	Type  string
}

type TemplateDisc struct {
	ContentHash string
	Format      string
	Name        string
	Slug        string
}

type TemplateTitle struct {
	DisplaySize    string
	Duration       string
	Size           uint64
	SourceFilename string
}

type TemplateMakeMkvTitle struct {
	TitleId lines.TitleId
	// OutputFilename excludes the extension because ResolveFilename appends it to every rendered name.
	OutputFilename string
	SourceFilename string
	OutputFileSize uint64
}

func buildTemplateVars(titleCtx FilenameContext) TemplateVars {
	item, _ := titleCtx.DiscDbTitle.ItemValue()
	outputFilename := titleCtx.MakeMkvTitle.OutputFilename

	return TemplateVars{
		Media: TemplateMedia{
			Title: titleCtx.DiscDbMedia.Title,
			Year:  titleCtx.DiscDbMedia.Year,
			Type:  titleCtx.DiscDbMedia.Type,
		},
		Disc: TemplateDisc{
			ContentHash: titleCtx.DiscDbDisc.ContentHash,
			Format:      titleCtx.DiscDbDisc.Format,
			Name:        titleCtx.DiscDbDisc.Name,
			Slug:        titleCtx.DiscDbDisc.Slug,
		},
		Title: TemplateTitle{
			DisplaySize:    titleCtx.DiscDbTitle.DisplaySize,
			Duration:       titleCtx.DiscDbTitle.Duration,
			Size:           titleCtx.DiscDbTitle.Size,
			SourceFilename: string(titleCtx.DiscDbTitle.Identity().Primary),
		},
		MakeMkv: TemplateMakeMkvTitle{
			TitleId:        titleCtx.MakeMkvTitle.TitleId,
			OutputFilename: strings.TrimSuffix(outputFilename, filepath.Ext(outputFilename)),
			SourceFilename: string(titleCtx.MakeMkvTitle.Identity.Primary),
			OutputFileSize: titleCtx.MakeMkvTitle.OutputFileSize,
		},

		Season:    item.Season,
		Episode:   item.Episode,
		ItemTitle: item.Title,
	}
}
