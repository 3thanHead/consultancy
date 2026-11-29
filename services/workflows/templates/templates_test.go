package templates

import (
	"os"
	"path/filepath"
	"testing"
)

// Only *.yml files are embedded, so any other file here (a .yaml template,
// say) would be silently left out of the binary.
func TestOnlyYMLTemplates(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		switch ext := filepath.Ext(e.Name()); {
		case ext == ".yml", ext == ".go":
		default:
			t.Errorf("%s: workflow templates must be named *.yml (only those are embedded)", e.Name())
		}
	}
}
