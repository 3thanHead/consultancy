// Package knowledge is what agents know about the consultancy: its own docs,
// read from the repo's docs/ folder. services.md is the one every agent
// that sells needs: what we sell, who it's for, and the signs a business
// needs each service; its "##" headings name the services.
package knowledge

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DefaultDocs are the docs agents read, from the repo's docs/ folder: what
// we sell. The services doc comes first and is required; its "##" headings are
// the services. Add others with AGENTS_DOCS, but a small model judges worse
// with more to read: see the README.
var DefaultDocs = []string{"services.md"}

const (
	servicesDoc = "services.md"
	maxDocBytes = 64 << 10
	// notAService is a heading in services.md that describes who we work
	// with rather than a service.
	notAService = "who we work with"
)

// Base is what agents know about the consultancy: the docs they work from
// and the services named in them.
type Base struct {
	Docs     []Doc
	Services []string
}

// Doc is one doc, by file name.
type Doc struct {
	Name string
	Text string
}

// Load reads the named docs from dir. The services doc must be one
// of them and must name at least one service.
func Load(dir string, names []string) (Base, error) {
	var k Base
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if name != filepath.Base(name) {
			return k, fmt.Errorf("doc %q: give a file name in %s, not a path", name, dir)
		}
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return k, fmt.Errorf("read the agents' docs: %w", err)
		}
		if len(b) > maxDocBytes {
			return k, fmt.Errorf("doc %s is over %d KiB: agents send it with every model request", name, maxDocBytes>>10)
		}
		k.Docs = append(k.Docs, Doc{Name: name, Text: string(b)})
		if name == servicesDoc {
			k.Services = serviceNames(string(b))
		}
	}
	if k.Services == nil {
		return k, errors.New("the agents' docs must include " + servicesDoc + " with a \"## \" heading per service")
	}
	return k, nil
}

// FindDocsDir finds the repo's docs folder from the working directory, by
// walking up to the folder that holds go.work. The service runs from its
// own folder (make run-agents) or the repo root (make dev).
func FindDocsDir() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.work")); err == nil {
			return filepath.Join(dir, "docs"), nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("can't find the repo's docs folder: set AGENTS_DOCS_DIR")
		}
		dir = parent
	}
}

func serviceNames(doc string) []string {
	var names []string
	for _, line := range strings.Split(doc, "\n") {
		name, ok := strings.CutPrefix(line, "## ")
		name = strings.TrimSpace(name)
		if ok && name != "" && !strings.EqualFold(name, notAService) {
			names = append(names, name)
		}
	}
	return names
}

// Service returns the service called name, ignoring case, as services.md
// spells it.
func (k Base) Service(name string) (string, bool) {
	for _, s := range k.Services {
		if strings.EqualFold(s, strings.TrimSpace(name)) {
			return s, true
		}
	}
	return "", false
}
