package naming

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"text/template"
)

// Templates holds the raw template text for every naming generator.
type Templates struct {
	Movie     string
	Episode   string
	Extra     string
	Unknown   string
	RipDir    string
	BackupDir string
}

// Generator renders a string from context type C.
type Generator[C any] func(ctx C) (string, error)

// Generators holds every naming generator.
type Generators struct {
	Filename  Generator[FilenameContext]
	RipDir    Generator[RipDirContext]
	BackupDir Generator[BackupDirContext]
}

// NewGenerators builds and validates every naming generator, returning the first template error.
func NewGenerators(templates Templates) (Generators, error) {
	filename, err := NewFilenameGenerator(templates)
	if err != nil {
		return Generators{}, err
	}
	ripDir, err := NewRipOutputDirGenerator(templates.RipDir)
	if err != nil {
		return Generators{}, err
	}
	backupDir, err := NewBackupOutputDirGenerator(templates.BackupDir)
	if err != nil {
		return Generators{}, err
	}
	return Generators{Filename: filename, RipDir: ripDir, BackupDir: backupDir}, nil
}

func newGenerator[C any, V any](
	name string,
	tmplText string,
	buildVars func(C) V,
) (Generator[C], error) {
	tmpl, err := template.New(name).
		Funcs(templateFuncs()).
		Option("missingkey=error").
		Parse(tmplText)
	if err != nil {
		return nil, fmt.Errorf("parsing %s to template: %w", name, err)
	}
	// By rendering against a zero-valued instance of V, we can
	// catch any typo'd or invalid variables before ResolveFilename hides
	// them with its fallback behavior.
	var zeroVars V
	if err := tmpl.Execute(io.Discard, zeroVars); err != nil {
		return nil, fmt.Errorf("validating %s template: %w", name, err)
	}

	return func(ctx C) (string, error) {
		var buf bytes.Buffer
		if err := tmpl.Execute(&buf, buildVars(ctx)); err != nil {
			return "", fmt.Errorf("rendering %s template: %w", name, err)
		}
		return buf.String(), nil
	}, nil
}

func templateFuncs() template.FuncMap {
	return template.FuncMap{
		"pad":   pad,
		"upper": strings.ToUpper,
		"lower": strings.ToLower,
		"dflt":  dflt,
	}
}

func pad(padCnt int, val string) string {
	return fmt.Sprintf("%0*s", padCnt, val)
}

func dflt(dflt string, val string) string {
	if strings.TrimSpace(val) == "" {
		return dflt
	}

	return val
}
