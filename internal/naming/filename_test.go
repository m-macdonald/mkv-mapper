package naming

import (
	"fmt"
	"testing"

	"m-macdonald/mkv-mapper/internal/discdb"
	"m-macdonald/mkv-mapper/internal/makemkv"
	"m-macdonald/mkv-mapper/internal/makemkv/lines"
	"m-macdonald/mkv-mapper/internal/model"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
)

// stubGenerator returns a fixed result so tests don't rely on real templates
// and have full control over behavior.
func stubGenerator(name string, err error) Generator[FilenameContext] {
	return func(FilenameContext) (string, error) { return name, err }
}

func TestResolveFilename(t *testing.T) {
	filenameContext := FilenameContext{
		DiscDbMedia: discdb.Media{
			Title: "Test Media",
			Year:  2026,
			Type:  "Episode",
		},
		DiscDbTitle: discdb.Title{
			Duration:       "Duration",
			DisplaySize:    "DisplaySize",
			SourceFilename: "sourceFile.mpls",
			Item: &discdb.Item{
				Title:   "Test Title",
				Season:  "1",
				Episode: "1",
				Type:    discdb.ItemTypeEpisode,
			},
		},
		DiscDbDisc: discdb.Disc{},
		MakeMkvTitle: makemkv.Title{
			Identity:       model.NewTitleIdentity("sourceFilename.mpls", nil),
			OutputFilename: "outputFilename.mkv",
			OutputFileSize: 123456789,
			TitleId:        1,
		},
	}

	tests := []struct {
		name           string
		mutate         func(*FilenameContext)
		used           map[string]struct{}
		resolver       Generator[FilenameContext]
		wantResolution FilenameResolution
		wantErr        bool
	}{
		{
			name:     "successful, no events",
			used:     map[string]struct{}{},
			resolver: stubGenerator(filenameContext.DiscDbMedia.Title, nil),
			wantResolution: FilenameResolution{
				FinalName: fmt.Sprintf("%s.mkv", filenameContext.DiscDbMedia.Title),
				Events:    nil,
			},
			wantErr: false,
		},
		{
			name:     "fallback to makemkv filename",
			used:     map[string]struct{}{},
			resolver: stubGenerator("", fmt.Errorf("")),
			wantResolution: FilenameResolution{
				FinalName: filenameContext.MakeMkvTitle.OutputFilename,
				Events: []FilenameEvent{
					{
						Code: WarningNamingFallback,
					},
				},
			},
			wantErr: false,
		},
		{
			name: "warns on unrecognized item type",
			mutate: func(ctx *FilenameContext) {
				item := *ctx.DiscDbTitle.Item
				item.Type = discdb.ItemType("NotAType")
				ctx.DiscDbTitle.Item = &item
			},
			used:     map[string]struct{}{},
			resolver: stubGenerator("outputFilename", nil),
			wantResolution: FilenameResolution{
				FinalName: filenameContext.MakeMkvTitle.OutputFilename,
				Events: []FilenameEvent{
					{
						Code: WarningUnknownItemType,
					},
				},
			},
		},
		{
			name: "no item type warning when title is unmatched",
			mutate: func(ctx *FilenameContext) {
				ctx.DiscDbTitle.Item = nil
			},
			used:     map[string]struct{}{},
			resolver: stubGenerator("outputFilename", nil),
			wantResolution: FilenameResolution{
				FinalName: filenameContext.MakeMkvTitle.OutputFilename,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := filenameContext
			if test.mutate != nil {
				test.mutate(&ctx)
			}

			resolution, err := ResolveFilename(test.resolver, ctx, test.used)
			if (err != nil) != test.wantErr {
				t.Fatalf("err = %v, want %v", err, test.wantErr)
			}

			if diff := cmp.Diff(test.wantResolution, resolution, cmpopts.IgnoreFields(FilenameEvent{}, "Cause", "Message")); diff != "" {
				t.Fatalf("FilnameResolution mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestEnsureUniqueFilename(t *testing.T) {
	tests := []struct {
		name                  string
		base                  string
		ext                   string
		titleId               lines.TitleId
		used                  map[string]struct{}
		wantFilename          string
		wantCollisionResolved bool
		wantErr               bool
	}{
		{
			name:                  "no collisions",
			base:                  "movie",
			ext:                   ".mkv",
			titleId:               1,
			used:                  map[string]struct{}{},
			wantFilename:          "movie.mkv",
			wantCollisionResolved: false,
			wantErr:               false,
		},
		{
			name:    "collision",
			base:    "movie",
			ext:     ".mkv",
			titleId: 1,
			used: map[string]struct{}{
				"movie.mkv": {},
			},
			wantFilename:          "movie_t1.mkv",
			wantCollisionResolved: true,
			wantErr:               false,
		},
		{
			name:    "multiple collisions",
			base:    "movie",
			ext:     ".mkv",
			titleId: 1,
			used: map[string]struct{}{
				"movie.mkv":    {},
				"movie_t1.mkv": {},
			},
			wantFilename:          "movie_t1_1.mkv",
			wantCollisionResolved: true,
			wantErr:               false,
		},
		{
			name:    "exhaust maxUniqueFilenameAttempts",
			base:    "movie",
			ext:     ".mkv",
			titleId: 1,
			used: func() map[string]struct{} {
				m := map[string]struct{}{
					"movie.mkv":    {},
					"movie_t1.mkv": {},
				}
				for i := 1; i <= maxUniqueFilenameAttempts; i++ {
					m[fmt.Sprintf("movie_t1_%d.mkv", i)] = struct{}{}
				}
				return m
			}(),
			wantFilename:          "",
			wantCollisionResolved: false,
			wantErr:               true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, collisionResolved, err := ensureUniqueFilename(test.base, test.ext, test.titleId, test.used)
			if (err != nil) != test.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, test.wantErr)
			}
			if got != test.wantFilename {
				t.Fatalf("got filename %q, want %q", got, test.wantFilename)
			}
			if collisionResolved != test.wantCollisionResolved {
				t.Fatalf("got collision resolved %v, want %v", collisionResolved, test.wantCollisionResolved)
			}
		})
	}
}
