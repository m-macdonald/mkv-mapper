package config

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/spf13/viper"
)

// fullUserConfig sets every field to a non-default value, so a merge that drops any field shows up as a diff.
func fullUserConfig() Config {
	return Config{
		CachePath:   "/user/cache.sqlite",
		LogLevel:    "debug",
		MakeMkvPath: "/user/makemkvcon",
		Templates: TemplateConfig{
			Episode: "user-episode",
			Extra:   "user-extra",
			Movie:   "user-movie",
			Unknown: "user-unknown",
		},
		Disc: DiscConfig{
			Backup: BackupConfig{OutputDirTemplate: "/user/backup"},
			Rip: RipConfig{
				Backup:            true,
				KeepBackup:        true,
				Mode:              ModeManual,
				OutputDirTemplate: "/user/rips",
			},
			Root: "/dev/sr1",
		},
	}
}

// Fails on any zero-valued leaf field, so adding a field to Config forces fullUserConfig to cover it.
func requireNoZeroFields(t *testing.T, v reflect.Value, path string) {
	t.Helper()
	if v.Kind() == reflect.Struct {
		for i := range v.NumField() {
			requireNoZeroFields(t, v.Field(i), path+"."+v.Type().Field(i).Name)
		}
		return
	}
	if v.IsZero() {
		t.Fatalf("fullUserConfig leaves %s unset; give it a non-default value", path)
	}
}

func TestMergeConfig(t *testing.T) {
	base := DefaultConfig()
	requireNoZeroFields(t, reflect.ValueOf(fullUserConfig()), "Config")

	tests := []struct {
		name string
		user Config
		want Config
	}{
		{
			name: "empty user config keeps defaults",
			user: Config{},
			want: base,
		},
		{
			name: "every user value overrides defaults",
			user: fullUserConfig(),
			want: fullUserConfig(),
		},
		{
			name: "partial user config only overrides what is set",
			user: Config{
				LogLevel:  "debug",
				Templates: TemplateConfig{Movie: "user-movie"},
				Disc:      DiscConfig{Root: "/dev/sr1"},
			},
			want: func() Config {
				want := base
				want.LogLevel = "debug"
				want.Templates.Movie = "user-movie"
				want.Disc.Root = "/dev/sr1"
				return want
			}(),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := mergeConfig(base, test.user)
			if diff := cmp.Diff(test.want, got); diff != "" {
				t.Fatalf("merged Config mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestMergeRip(t *testing.T) {
	base := DefaultConfig().Disc.Rip

	tests := []struct {
		name string
		base RipConfig
		user RipConfig
		want RipConfig
	}{
		{
			name: "empty user config keeps defaults",
			base: base,
			user: RipConfig{},
			want: base,
		},
		{
			name: "user values override defaults",
			base: base,
			user: RipConfig{
				Backup:            true,
				KeepBackup:        true,
				Mode:              ModeManual,
				OutputDirTemplate: "/rips/{{.Media.Title}}",
			},
			want: RipConfig{
				Backup:            true,
				KeepBackup:        true,
				Mode:              ModeManual,
				OutputDirTemplate: "/rips/{{.Media.Title}}",
			},
		},
		{
			// Bools are copied unconditionally, as false is indistinguishable from unset.
			name: "user false overrides base true",
			base: RipConfig{Backup: true, KeepBackup: true, Mode: ModeFullAuto},
			user: RipConfig{},
			want: RipConfig{Backup: false, KeepBackup: false, Mode: ModeFullAuto},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := mergeRip(test.base, test.user)
			if diff := cmp.Diff(test.want, got); diff != "" {
				t.Fatalf("merged RipConfig mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// Collects the viper key for every leaf field, following mapstructure tags.
func configKeys(typ reflect.Type, prefix string) []string {
	var keys []string
	for i := range typ.NumField() {
		field := typ.Field(i)
		key := prefix + field.Tag.Get("mapstructure")
		if field.Type.Kind() == reflect.Struct {
			keys = append(keys, configKeys(field.Type, key+".")...)
			continue
		}
		keys = append(keys, key)
	}
	return keys
}

// Keys is maintained by hand; a field missing from it silently can't be set from the environment.
func TestKeysMatchConfigFields(t *testing.T) {
	want := configKeys(reflect.TypeFor[Config](), "")
	got := slices.Clone(Keys)
	slices.Sort(want)
	slices.Sort(got)

	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("Keys does not match Config's fields (-fields +Keys):\n%s", diff)
	}
}

type testEnv struct {
	home       string
	cacheDir   string
	binDir     string
	makemkvcon string
}

// Isolates the process environment that finalizeConfig depends on: home dir, cache dir, and PATH.
func setupTestEnv(t *testing.T) testEnv {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("relies on unix home, cache dir, and executable lookup semantics")
	}

	root := t.TempDir()
	env := testEnv{
		home:     filepath.Join(root, "home"),
		cacheDir: filepath.Join(root, "cache"),
		binDir:   filepath.Join(root, "bin"),
	}
	env.makemkvcon = filepath.Join(env.binDir, "makemkvcon")

	for _, dir := range []string{env.home, env.cacheDir, env.binDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(env.makemkvcon, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("HOME", env.home)
	t.Setenv("XDG_CACHE_HOME", env.cacheDir)
	t.Setenv("PATH", env.binDir)
	return env
}

func TestResolveHomePath(t *testing.T) {
	env := setupTestEnv(t)
	t.Setenv("MKVMAP_TEST_DIR", "/from/env")

	tests := []struct {
		name string
		path string
		want string
	}{
		{name: "empty", path: "", want: ""},
		{name: "absolute path unchanged", path: "/srv/media", want: "/srv/media"},
		{name: "expands tilde prefix", path: "~/Videos", want: filepath.Join(env.home, "Videos")},
		{name: "expands bare tilde", path: "~", want: env.home},
		{name: "expands tilde with trailing separator", path: "~/", want: env.home},
		{name: "tilde not at start unchanged", path: "/srv/~/Videos", want: "/srv/~/Videos"},
		{name: "tilde prefixed name unchanged", path: "~Videos", want: "~Videos"},
		{name: "tilde user form unchanged", path: "~other/Videos", want: "~other/Videos"},
		{name: "expands env var", path: "$MKVMAP_TEST_DIR/Videos", want: "/from/env/Videos"},
		{name: "expands braced env var", path: "${MKVMAP_TEST_DIR}/Videos", want: "/from/env/Videos"},
		{name: "expands env var to home", path: "$HOME/Videos", want: filepath.Join(env.home, "Videos")},
		{name: "unset env var becomes empty", path: "$MKVMAP_TEST_UNSET/Videos", want: "/Videos"},
		{name: "leaves template actions intact", path: "~/Videos/{{.Media.Title}}", want: filepath.Join(env.home, "Videos", "{{.Media.Title}}")},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := resolveHomePath(test.path)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != test.want {
				t.Fatalf("want %q, got %q", test.want, got)
			}
		})
	}
}

func TestResolveAbsPath(t *testing.T) {
	env := setupTestEnv(t)
	workDir := t.TempDir()
	t.Chdir(workDir)

	tests := []struct {
		name string
		path string
		want string
	}{
		{name: "empty stays empty", path: "", want: ""},
		{name: "absolute path unchanged", path: "/srv/media", want: "/srv/media"},
		{name: "relative path joined to working dir", path: "rips", want: filepath.Join(workDir, "rips")},
		{name: "expands tilde", path: "~/Videos", want: filepath.Join(env.home, "Videos")},
		{name: "expands bare tilde", path: "~", want: env.home},
		{name: "cleans path", path: "/srv/./media/../rips/", want: "/srv/rips"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := resolveAbsPath(test.path)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != test.want {
				t.Fatalf("want %q, got %q", test.want, got)
			}
		})
	}
}

func TestResolveExecutable(t *testing.T) {
	env := setupTestEnv(t)
	homeBin := filepath.Join(env.home, "bin", "makemkvcon")
	if err := os.MkdirAll(filepath.Dir(homeBin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(homeBin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	notExecutable := filepath.Join(env.binDir, "notexec")
	if err := os.WriteFile(notExecutable, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		value   string
		want    string
		wantErr bool
	}{
		{name: "empty stays empty", value: "", want: ""},
		{name: "bare name found on PATH", value: "makemkvcon", want: env.makemkvcon},
		{name: "absolute path", value: env.makemkvcon, want: env.makemkvcon},
		{name: "expands tilde", value: "~/bin/makemkvcon", want: homeBin},
		{name: "bare name not on PATH", value: "missing", wantErr: true},
		{name: "absolute path does not exist", value: "/nonexistent/makemkvcon", wantErr: true},
		{name: "file is not executable", value: notExecutable, wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := resolveExecutable(test.value)
			if (err != nil) != test.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, test.wantErr)
			}
			if got != test.want {
				t.Fatalf("want %q, got %q", test.want, got)
			}
		})
	}
}

func TestFinalizeConfig(t *testing.T) {
	env := setupTestEnv(t)

	tests := []struct {
		name    string
		config  Config
		want    func(Config) Config
		wantErr bool
	}{
		{
			name:   "defaults resolve against the environment",
			config: DefaultConfig(),
			want: func(cfg Config) Config {
				cfg.CachePath = filepath.Join(env.cacheDir, ProgramDirname, "cache.sqlite")
				cfg.MakeMkvPath = env.makemkvcon
				cfg.Disc.Rip.OutputDirTemplate = filepath.Join(env.home, "Videos", "{{.Media.Title}} ({{.Media.Year}})")
				cfg.Disc.Backup.OutputDirTemplate = filepath.Join(env.home, "Videos", "backup", "{{.Disc.Label}}")
				return cfg
			},
		},
		{
			name: "user paths are expanded",
			config: func() Config {
				cfg := DefaultConfig()
				cfg.CachePath = "~/cache.sqlite"
				cfg.Disc.Root = "~/disc"
				return cfg
			}(),
			want: func(cfg Config) Config {
				cfg.CachePath = filepath.Join(env.home, "cache.sqlite")
				cfg.Disc.Root = filepath.Join(env.home, "disc")
				cfg.MakeMkvPath = env.makemkvcon
				cfg.Disc.Rip.OutputDirTemplate = filepath.Join(env.home, "Videos", "{{.Media.Title}} ({{.Media.Year}})")
				cfg.Disc.Backup.OutputDirTemplate = filepath.Join(env.home, "Videos", "backup", "{{.Disc.Label}}")
				return cfg
			},
		},
		{
			name: "templates and other settings pass through untouched",
			config: func() Config {
				cfg := fullUserConfig()
				cfg.MakeMkvPath = env.makemkvcon
				return cfg
			}(),
			want: func(cfg Config) Config { return cfg },
		},
		{
			name: "missing executable is an error",
			config: func() Config {
				cfg := DefaultConfig()
				cfg.MakeMkvPath = "missing"
				return cfg
			}(),
			wantErr: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := finalizeConfig(test.config)
			if (err != nil) != test.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, test.wantErr)
			}
			if test.wantErr {
				return
			}
			if diff := cmp.Diff(test.want(test.config), got); diff != "" {
				t.Fatalf("finalized Config mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestLoad(t *testing.T) {
	setupTestEnv(t)

	tests := []struct {
		name    string
		values  map[string]any
		want    func(Config) Config
		wantErr bool
	}{
		{
			name:   "no values loads defaults",
			values: map[string]any{},
			want:   func(cfg Config) Config { return cfg },
		},
		{
			name: "viper values override defaults",
			values: map[string]any{
				DiscRipMode:       "manual",
				DiscRipBackup:     true,
				DiscRoot:          "/dev/sr1",
				TemplateMovie:     "user-movie",
				TemplateExtra:     "user-extra",
				LogLevel:          "debug",
				DiscRipBackupKeep: true,
			},
			want: func(cfg Config) Config {
				cfg.Disc.Rip.Mode = ModeManual
				cfg.Disc.Rip.Backup = true
				cfg.Disc.Rip.KeepBackup = true
				cfg.Disc.Root = "/dev/sr1"
				cfg.Templates.Movie = "user-movie"
				cfg.Templates.Extra = "user-extra"
				cfg.LogLevel = "debug"
				return cfg
			},
		},
		{
			// Environment variables and flags reach viper as strings.
			name:   "string bool is decoded",
			values: map[string]any{DiscRipBackup: "true"},
			want: func(cfg Config) Config {
				cfg.Disc.Rip.Backup = true
				return cfg
			},
		},
		{
			name:    "undecodable value is an error",
			values:  map[string]any{DiscRipBackup: "notabool"},
			wantErr: true,
		},
		{
			name:    "unresolvable executable is an error",
			values:  map[string]any{MakeMkvPath: "missing"},
			wantErr: true,
		},
	}

	defaults, err := finalizeConfig(DefaultConfig())
	if err != nil {
		t.Fatalf("finalizing defaults: %v", err)
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			viper.Reset()
			t.Cleanup(viper.Reset)
			for key, value := range test.values {
				viper.Set(key, value)
			}

			got, err := Load()
			if (err != nil) != test.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, test.wantErr)
			}
			if test.wantErr {
				return
			}
			if diff := cmp.Diff(test.want(defaults), got); diff != "" {
				t.Fatalf("loaded Config mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// Guards the JSON key names documented in the README against the mapstructure tags.
func TestLoadFromConfigFile(t *testing.T) {
	setupTestEnv(t)
	configFile := filepath.Join(t.TempDir(), "config.json")
	contents := `{
		"logLevel": "debug",
		"disc": {
			"root": "/dev/sr1",
			"rip": {"mode": "trimmed-auto", "backup": true, "keepBackup": true, "outputDirTemplate": "/rips"},
			"backup": {"outputDirTemplate": "/backups"}
		},
		"templates": {"movie": "m", "episode": "e", "extra": "x", "unknown": "u"}
	}`
	if err := os.WriteFile(configFile, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}

	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.SetConfigFile(configFile)
	if err := viper.ReadInConfig(); err != nil {
		t.Fatalf("reading config file: %v", err)
	}

	got, err := Load()
	if err != nil {
		t.Fatalf("loading config: %v", err)
	}

	want, err := finalizeConfig(DefaultConfig())
	if err != nil {
		t.Fatalf("finalizing defaults: %v", err)
	}
	want.LogLevel = "debug"
	want.Disc.Root = "/dev/sr1"
	want.Disc.Rip = RipConfig{Mode: ModeTrimmedAuto, Backup: true, KeepBackup: true, OutputDirTemplate: "/rips"}
	want.Disc.Backup.OutputDirTemplate = "/backups"
	want.Templates = TemplateConfig{Movie: "m", Episode: "e", Extra: "x", Unknown: "u"}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("loaded Config mismatch (-want +got):\n%s", diff)
	}
}
