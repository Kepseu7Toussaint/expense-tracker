// Package migrations встраивает SQL-файлы миграций в исполняемый файл.
package migrations

import "embed"

// FS содержит все миграции; они применяются в порядке имён файлов.
//
//go:embed *.sql
var FS embed.FS
