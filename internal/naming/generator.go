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

// Generators holds every naming generator.
type Generators struct {
	Filename  *FilenameGenerator
	RipDir    *OutputDirGenerator
	BackupDir *BackupOutputDirGenerator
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

type generator[C any, V any] struct {
	templates      *template.Template
	buildVars      func(C) V
	selectTemplate func(C) string
}

func newGenerator[C any, V any](
	templates map[string]string,
	buildVars func(C) V,
	selectTemplate func(C) string,
) (*generator[C, V], error) {
	root := template.New("root").
		Funcs(templateFuncs()).
		Option("missingkey=error")

	var zeroVars V
	for name, tmplText := range templates {
		tmpl, err := root.New(name).Parse(tmplText)
		if err != nil {
			return nil, fmt.Errorf("parsing %s to template: %w", name, err)
		}
		// By rendering each template against a zero-valued instance of V, we can
		// catch any typo'd or invalid variables before ResolveFilename hides
		// them with its fallback behavior.
		if err := tmpl.Execute(io.Discard, zeroVars); err != nil {
			return nil, fmt.Errorf("validating %s template: %w", name, err)
		}
	}

	return &generator[C, V]{templates: root, buildVars: buildVars, selectTemplate: selectTemplate}, nil
}

func newSingleTemplateGenerator[C any, V any](
	name string,
	tmplText string,
	buildVars func(C) V,
) (*generator[C, V], error) {
	return newGenerator(
		map[string]string{name: tmplText},
		buildVars,
		func(C) string { return name },
	)
}

func (g *generator[C, V]) Generate(ctx C) (string, error) {
	name := g.selectTemplate(ctx)
	var buf bytes.Buffer
	if err := g.templates.ExecuteTemplate(&buf, name, g.buildVars(ctx)); err != nil {
		return "", fmt.Errorf("rendering %s template: %w", name, err)
	}
	return buf.String(), nil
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
