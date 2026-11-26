// Package migrations вбудовує SQL-міграції в бінарник.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
