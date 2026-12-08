// Package database embeds the SQL migrations and demo seed used by the IAM service.
package database

import "embed"

// Migrations contains the ordered SQL migration files.
//
//go:embed migrations/*.sql
var Migrations embed.FS

// Seed contains optional demo data for local development.
//
//go:embed seed/*.sql
var Seed embed.FS
