// Package migrations embeds the forward-only SQL schema migrations.
//
// Naming: NNNNNN_short_description.sql (zero-padded, applied in lexical order).
// Never edit a migration that has been released; add a new one instead.
package migrations

import "embed"

// FS contains every *.sql migration.
//
//go:embed *.sql
var FS embed.FS
