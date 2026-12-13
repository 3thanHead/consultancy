package agentkit

import (
	"testing"
	"testing/fstest"
)

func TestPrompts(t *testing.T) {
	p, err := LoadPrompts(fstest.MapFS{
		"prompts/greet.md":       {Data: []byte("Hello, {{.Name}}. You like {{join .Likes \" and \"}}.\n")},
		"prompts/tools/plain.md": {Data: []byte("  Just text.\n")},
		"prompts/notes.txt":      {Data: []byte("{{ not a prompt")},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.Render("greet.md", map[string]any{"Name": "Ada", "Likes": []string{"tea", "maths"}})
	if err != nil || got != "Hello, Ada. You like tea and maths." {
		t.Errorf("Render = %q, %v", got, err)
	}
	if got, err := p.Text("tools/plain.md"); err != nil || got != "Just text." {
		t.Errorf("Text = %q, %v", got, err)
	}
	if _, err := p.Render("greet.md", map[string]any{"Likes": []string{}}); err == nil {
		t.Error("a missing field rendered")
	}
	if _, err := p.Text("nope.md"); err == nil {
		t.Error("an unknown prompt rendered")
	}
}

func TestLoadPromptsRefusesABadTemplate(t *testing.T) {
	if _, err := LoadPrompts(fstest.MapFS{"prompts/bad.md": {Data: []byte("{{.Unclosed")}}); err == nil {
		t.Error("loaded a bad template")
	}
	defer func() {
		if recover() == nil {
			t.Error("MustLoadPrompts didn't panic")
		}
	}()
	MustLoadPrompts(fstest.MapFS{"prompts/bad.md": {Data: []byte("{{.Unclosed")}})
}
