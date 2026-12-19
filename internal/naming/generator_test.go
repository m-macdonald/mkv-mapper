package naming

import (
	"testing"

	"m-macdonald/mkv-mapper/internal/config"
	"m-macdonald/mkv-mapper/internal/discdb"
	"m-macdonald/mkv-mapper/internal/makemkv"
	"m-macdonald/mkv-mapper/internal/model"

	"github.com/google/go-cmp/cmp"
)

func TestFilenameGeneratorGenerate(t *testing.T) {
	tests := []struct {
		name      string
		titleCtx  TitleContext
		templates Templates
		want      string
	}{
		{
			name: "uses unknown when title has no item",
			titleCtx: TitleContext{
				DiscDbTitle: discdb.Title{},
			},
			templates: Templates{
				Unknown: "unknown",
			},
			want: "unknown",
		},
		{
			name: "uses mapped template when item exists",
			templates: Templates{
				Episode: "episode",
				Unknown: "unknown",
			},
			titleCtx: TitleContext{
				DiscDbTitle: discdb.Title{
					Item: &discdb.Item{
						Type: "Episode",
					},
				},
			},
			want: "episode",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			filenameGen, err := NewFilenameGenerator(test.templates)
			if err != nil {
				t.Fatalf("constructing FilenameGenerator: %v", err)
			}
			got, err := filenameGen.Generate(test.titleCtx)
			if err != nil {
				t.Fatalf("generating filename: %v", err)
			}

			if test.want != got {
				t.Fatalf("want %q, got %q", test.want, got)
			}
		})
	}
}

func TestNewGeneratorRejectsUnknownFields(t *testing.T) {
	tests := []struct {
		name      string
		construct func() error
	}{
		{
			name: "filename template referencing removed field",
			construct: func() error {
				_, err := NewFilenameGenerator(Templates{
					Extra: "{{ .Media.Title }} - {{ .EpisodeTitle }}",
				})
				return err
			},
		},
		{
			name: "filename template referencing unknown nested field",
			construct: func() error {
				_, err := NewFilenameGenerator(Templates{
					Movie: "{{ .Media.Name }}",
				})
				return err
			},
		},
		{
			name: "rip output dir template referencing unknown field",
			construct: func() error {
				_, err := NewRipOutputDirGenerator("{{ .DoesNotExist }}")
				return err
			},
		},
		{
			name: "backup output dir template referencing unknown field",
			construct: func() error {
				_, err := NewBackupOutputDirGenerator("{{ .DoesNotExist }}")
				return err
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := test.construct(); err == nil {
				t.Fatal("expected construction error, got nil")
			}
		})
	}
}

func TestNewGenerators(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Templates)
		wantErr bool
	}{
		{
			name:   "defaults are valid",
			mutate: func(*Templates) {},
		},
		{
			name:    "invalid filename template",
			mutate:  func(t *Templates) { t.Extra = "{{ .EpisodeTitle }}" },
			wantErr: true,
		},
		{
			name:    "invalid rip output dir template",
			mutate:  func(t *Templates) { t.RipDir = "{{ .DoesNotExist }}" },
			wantErr: true,
		},
		{
			name:    "invalid backup output dir template",
			mutate:  func(t *Templates) { t.BackupDir = "{{ .DoesNotExist }}" },
			wantErr: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			templates := defaultTemplates()
			test.mutate(&templates)

			_, err := NewGenerators(templates)
			if (err != nil) != test.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, test.wantErr)
			}
		})
	}
}

// Construction only proves the defaults reference real fields; this guards what they actually produce.
func TestDefaultTemplatesRender(t *testing.T) {
	media := discdb.Media{Title: "Show", Year: 2010}

	titleCtx := func(item *discdb.Item) TitleContext {
		return TitleContext{
			DiscDbMedia:  media,
			DiscDbTitle:  discdb.Title{Item: item},
			MakeMkvTitle: makemkv.Title{OutputFilename: "title_t00.mkv"},
		}
	}
	item := func(itemType discdb.ItemType) *discdb.Item {
		return &discdb.Item{Type: itemType, Season: "1", Episode: "2", Title: "Pilot"}
	}

	tests := []struct {
		name     string
		titleCtx TitleContext
		want     string
	}{
		{
			name:     "movie",
			titleCtx: titleCtx(item(discdb.ItemTypeMovie)),
			want:     "Show (2010)",
		},
		{
			name:     "episode",
			titleCtx: titleCtx(item(discdb.ItemTypeEpisode)),
			want:     "Show - S01E02 - Pilot",
		},
		{
			name:     "extra",
			titleCtx: titleCtx(item(discdb.ItemTypeExtra)),
			want:     "Show - Pilot",
		},
		{
			name:     "other",
			titleCtx: titleCtx(item(discdb.ItemTypeOther)),
			want:     "Show - Pilot",
		},
		{
			name:     "unrecognized item type",
			titleCtx: titleCtx(item(discdb.ItemType("NotAType"))),
			want:     "title_t00",
		},
		{
			name:     "unknown",
			titleCtx: titleCtx(nil),
			want:     "title_t00",
		},
	}

	filenameGen, err := NewFilenameGenerator(defaultTemplates())
	if err != nil {
		t.Fatalf("constructing FilenameGenerator: %v", err)
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := filenameGen.Generate(test.titleCtx)
			if err != nil {
				t.Fatalf("rendering default template: %v", err)
			}
			if got != test.want {
				t.Fatalf("want %q, got %q", test.want, got)
			}
		})
	}
}

func TestDefaultOutputDirTemplatesRender(t *testing.T) {
	defaults := config.DefaultConfig()

	tests := []struct {
		name     string
		generate func() (string, error)
		want     string
	}{
		{
			name: "rip output dir",
			generate: func() (string, error) {
				gen, err := NewRipOutputDirGenerator(defaults.Disc.Rip.OutputDirTemplate)
				if err != nil {
					return "", err
				}
				return gen.Generate(DirectoryContext{Media: discdb.Media{Title: "Show", Year: 2010}})
			},
			want: "~/Videos/Show (2010)",
		},
		{
			name: "backup output dir",
			generate: func() (string, error) {
				gen, err := NewBackupOutputDirGenerator(defaults.Disc.Backup.OutputDirTemplate)
				if err != nil {
					return "", err
				}
				return gen.Generate(BackupDirectoryContext{Label: "SHOW_DISC_1"})
			},
			want: "~/Videos/backup/SHOW_DISC_1",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := test.generate()
			if err != nil {
				t.Fatalf("rendering default template: %v", err)
			}
			if got != test.want {
				t.Fatalf("want %q, got %q", test.want, got)
			}
		})
	}
}

func TestBuildTemplateVars(t *testing.T) {
	titleCtx := titleContext()
	want := TemplateVars{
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
			SourceFilename: string(titleCtx.DiscDbTitle.SourceFilename),
		},
		MakeMkv: TemplateMakeMkvTitle{
			TitleId:        titleCtx.MakeMkvTitle.TitleId,
			OutputFilename: titleCtx.MakeMkvTitle.OutputFilename,
			SourceFilename: string(titleCtx.MakeMkvTitle.Identity.Primary),
			OutputFileSize: titleCtx.MakeMkvTitle.OutputFileSize,
		},
		Season:    titleCtx.DiscDbTitle.Item.Season,
		Episode:   titleCtx.DiscDbTitle.Item.Episode,
		ItemTitle: titleCtx.DiscDbTitle.Item.Title,
	}

	got := buildTemplateVars(titleCtx)

	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("template variables not equal (-want +got)\n%s", diff)
	}
}

func TestPad(t *testing.T) {
	tests := []struct {
		name   string
		padCnt int
		val    string
		want   string
	}{
		{
			name:   "pads string",
			padCnt: 6,
			val:    "test",
			want:   "00test",
		},
		{
			name:   "does not pad",
			padCnt: 3,
			val:    "5",
			want:   "005",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := pad(test.padCnt, test.val)

			if got != test.want {
				t.Fatalf("want %q, got %q", test.want, got)
			}
		})
	}
}

func TestDflt(t *testing.T) {
	tests := []struct {
		name  string
		deflt string
		val   string
		want  string
	}{
		{
			name:  "returns value",
			deflt: "default",
			val:   " value ",
			want:  " value ",
		},
		{
			name:  "returns default",
			deflt: "default",
			val:   "",
			want:  "default",
		},
		{
			name:  "value is empty tring, returns default",
			deflt: "default",
			val:   "   ",
			want:  "default",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := dflt(test.deflt, test.val)

			if got != test.want {
				t.Fatalf("want %q, got %q", test.want, got)
			}
		})
	}
}

// Mirrors the config → naming mapping in app.BuildServices so tests exercise the shipped defaults.
func defaultTemplates() Templates {
	defaults := config.DefaultConfig()
	return Templates{
		Movie:     defaults.Templates.Movie,
		Episode:   defaults.Templates.Episode,
		Extra:     defaults.Templates.Extra,
		Unknown:   defaults.Templates.Unknown,
		RipDir:    defaults.Disc.Rip.OutputDirTemplate,
		BackupDir: defaults.Disc.Backup.OutputDirTemplate,
	}
}

func titleContext() TitleContext {
	return TitleContext{
		DiscDbMedia: discdb.Media{
			Title: "MediaTitle",
			Year:  0,
			Type:  "MediaType",
		},
		DiscDbDisc: discdb.Disc{
			ContentHash: "DiscContentHash",
			Format:      "DiscFormat",
			Name:        "DiscName",
			Slug:        "DiscSlug",
		},
		DiscDbTitle: discdb.Title{
			DisplaySize:    "TitleDisplaySize",
			Duration:       "TitleDuration",
			Size:           1,
			SourceFilename: "TitleSourceFile",
			Item: &discdb.Item{
				Title:   "ItemTitle",
				Season:  "ItemSeason",
				Episode: "ItemEpisode",
				Type:    "ItemType",
			},
		},
		MakeMkvTitle: makemkv.Title{
			TitleId:        2,
			OutputFilename: "MakeMkvOutputFilename",
			Identity:       model.NewTitleIdentity("MakeMkvSourceFilename", nil),
			OutputFileSize: 3,
		},
	}
}
