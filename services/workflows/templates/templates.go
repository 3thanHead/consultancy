// Package templates holds the workflow definitions, built into the binary.
// Add a workflow by adding a .yml file here.
package templates

import "embed"

// FS holds every *.yml and *.yaml file in this directory.
//
//go:embed *.yml
var FS embed.FS
