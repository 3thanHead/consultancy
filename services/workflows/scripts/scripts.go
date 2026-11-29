// Package scripts holds the Go scripts workflow steps call with
// `uses: go/<name>`. Each script is one file in this directory that calls
// add from an init function. Scripts are compiled into the service, so they
// run the same locally and in the cloud, and CI builds and tests them.
//
// A script is an adapter.Action: it declares its inputs and outputs, and
// workflows are checked against them when they load. Its error is stored on
// the run, so it must not include input values.
package scripts

import (
	"fmt"
	"maps"

	"github.com/3thanHead/consultancy/services/workflows/internal/adapter"
)

// Script is one Go script.
type Script = adapter.Action

var all = map[string]Script{}

// add registers a script. It's called from init, so a duplicate name stops
// the service at startup.
func add(name string, s Script) {
	if _, dup := all[name]; dup {
		panic(fmt.Sprintf("go script %q is added twice", name))
	}
	all[name] = s
}

// Adapter returns every script, as the "go" adapter.
func Adapter() adapter.Adapter {
	return adapter.Adapter{Name: "go", Actions: maps.Clone(all)}
}
