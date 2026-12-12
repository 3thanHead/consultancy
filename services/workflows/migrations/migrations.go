// Package migrations holds the workflows service's schema migrations: SQL
// files named NNNNN_<what>.sql, applied in order by `workflows migrate`
// (make migrate-workflows). Every table lives in the service's own schema,
// workflows, and is named with it (workflows.<table>), because a connection
// pooler such as Neon's doesn't keep search_path.
//
// Never edit a migration once it has merged: add a new one.
package migrations

import "embed"

// FS holds every migration.
//
//go:embed *.sql
var FS embed.FS
