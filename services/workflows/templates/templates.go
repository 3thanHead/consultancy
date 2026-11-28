// Package templates holds the workflow definitions, built into the binary.
// Add a workflow by adding a .yml file here.
package templates

import "embed"

// FS holds every *.yml file in this directory. Use .yml, not .yaml: only
// .yml files are embedded (templates_test.go checks).
//
//go:embed *.yml
var FS embed.FS
