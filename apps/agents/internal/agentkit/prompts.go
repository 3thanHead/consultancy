package agentkit

import (
	"bytes"
	"fmt"
	"io/fs"
	"strings"
	"text/template"
)

// Prompts are an agent's prompts, kept out of its code: Markdown files in
// the agent's prompts/ folder, embedded in the binary. Each file is a Go
// text/template, named by its path in that folder ("instruction.md",
// "tools/search_web.md"); a prompt without {{ }} is plain text. A field a
// template names that the data lacks is an error, not an empty string.
type Prompts struct{ t *template.Template }

// LoadPrompts parses every .md file under prompts/ in fsys, which is
// usually the agent's embed.FS (//go:embed prompts).
func LoadPrompts(fsys fs.FS) (Prompts, error) {
	root := template.New("").Option("missingkey=error").Funcs(template.FuncMap{"join": strings.Join})
	err := fs.WalkDir(fsys, "prompts", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".md") {
			return err
		}
		b, err := fs.ReadFile(fsys, path)
		if err != nil {
			return err
		}
		name := strings.TrimPrefix(path, "prompts/")
		if _, err := root.New(name).Parse(string(b)); err != nil {
			return fmt.Errorf("prompt %s: %w", name, err)
		}
		return nil
	})
	if err != nil {
		return Prompts{}, err
	}
	return Prompts{t: root}, nil
}

// MustLoadPrompts is LoadPrompts for a package variable: the prompts are
// embedded, so a bad one is a build mistake, and the tests catch it.
func MustLoadPrompts(fsys fs.FS) Prompts {
	p, err := LoadPrompts(fsys)
	if err != nil {
		panic(err)
	}
	return p
}

// Render fills the prompt called name with data.
func (p Prompts) Render(name string, data any) (string, error) {
	t := p.t.Lookup(name)
	if t == nil {
		return "", fmt.Errorf("no prompt %s", name)
	}
	var b bytes.Buffer
	if err := t.Execute(&b, data); err != nil {
		return "", fmt.Errorf("prompt %s: %w", name, err)
	}
	return strings.TrimSpace(b.String()), nil
}

// Text returns a prompt that takes no data, such as a tool's description.
func (p Prompts) Text(name string) (string, error) { return p.Render(name, nil) }
