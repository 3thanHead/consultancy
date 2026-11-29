package workflow

import (
	"fmt"
	"regexp"
	"strings"
)

// A value in `with` or `outputs` can refer to the workflow's inputs and to
// earlier steps' outputs, the way a GitHub Actions workflow does:
//
//	${{ inputs.NAME }}
//	${{ steps.ID.outputs.NAME }}
var (
	exprPattern = regexp.MustCompile(`\$\{\{\s*(.*?)\s*\}\}`)
	inputRef    = regexp.MustCompile(`^inputs\.([A-Za-z_][A-Za-z0-9_-]*)$`)
	outputRef   = regexp.MustCompile(`^steps\.([A-Za-z_][A-Za-z0-9_-]*)\.outputs\.([A-Za-z_][A-Za-z0-9_-]*)$`)
)

// ref is one ${{ ... }} reference.
type ref struct {
	step string // "" for an input
	name string
}

// parseRefs returns the references in s, or an error for one it can't read.
func parseRefs(s string) ([]ref, error) {
	var refs []ref
	for _, m := range exprPattern.FindAllStringSubmatch(s, -1) {
		if g := inputRef.FindStringSubmatch(m[1]); g != nil {
			refs = append(refs, ref{name: g[1]})
		} else if g := outputRef.FindStringSubmatch(m[1]); g != nil {
			refs = append(refs, ref{step: g[1], name: g[2]})
		} else {
			return nil, fmt.Errorf("%q: use ${{ inputs.NAME }} or ${{ steps.ID.outputs.NAME }}", m[0])
		}
	}
	if strings.Contains(exprPattern.ReplaceAllString(s, ""), "${{") {
		return nil, fmt.Errorf("%q: unclosed ${{", s)
	}
	return refs, nil
}

// expand replaces the references in s with their values. Definitions are
// validated when they load, so every reference resolves.
func expand(s string, inputs map[string]string, steps map[string]map[string]string) string {
	return exprPattern.ReplaceAllStringFunc(s, func(m string) string {
		inner := exprPattern.FindStringSubmatch(m)[1]
		if g := inputRef.FindStringSubmatch(inner); g != nil {
			return inputs[g[1]]
		}
		if g := outputRef.FindStringSubmatch(inner); g != nil {
			return steps[g[1]][g[2]]
		}
		return ""
	})
}
