package knowledge

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestTheRepoDocsLoad(t *testing.T) {
	dir, err := FindDocsDir()
	if err != nil {
		t.Fatal(err)
	}
	k, err := Load(dir, DefaultDocs)
	if err != nil {
		t.Fatalf("the leads agent can't load the repo's docs: %v", err)
	}
	if len(k.Docs) != len(DefaultDocs) || len(k.Services) == 0 {
		t.Errorf("docs = %d, services = %q", len(k.Docs), k.Services)
	}
	if slices.ContainsFunc(k.Services, func(s string) bool { return strings.EqualFold(s, notAService) }) {
		t.Errorf("%q counted as a service", notAService)
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("services.md", "# Services\n\n## Who we work with\n\nSmall firms.\n\n## Portals \n\n### Signs\n\n## Apps\n")
	write("other.md", "## Not a service\n")

	k, err := Load(dir, []string{"services.md", " other.md", ""})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(k.Services, []string{"Portals", "Apps"}) || len(k.Docs) != 2 {
		t.Errorf("services = %q, docs = %d", k.Services, len(k.Docs))
	}
	if s, ok := k.Service(" portals"); !ok || s != "Portals" {
		t.Errorf("service(portals) = %q, %v", s, ok)
	}

	for name, docs := range map[string][]string{
		"no services doc": {"other.md"},
		"missing doc":     {"services.md", "nope.md"},
		"a path":          {"../services.md"},
	} {
		if _, err := Load(dir, docs); err == nil {
			t.Errorf("%s: loaded", name)
		}
	}
	write("big.md", strings.Repeat("x", maxDocBytes+1))
	if _, err := Load(dir, []string{"services.md", "big.md"}); err == nil {
		t.Error("loaded a doc over the size limit")
	}
}
