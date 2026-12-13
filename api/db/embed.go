// Package schema embeds the goose SQL migrations into the binaries.
package schema

import "embed"

// Migrations holds the goose migration files under migrations/.
//
//go:embed migrations/*.sql
var Migrations embed.FS
