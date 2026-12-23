// Package web встраивает HTML-шаблоны и статические файлы в исполняемый файл,
// поэтому приложение можно запускать из любой папки.
package web

import (
	"embed"
	"io/fs"
)

//go:embed templates static
var files embed.FS

// Templates — папка web/templates, Static — папка web/static.
var (
	Templates = sub("templates")
	Static    = sub("static")
)

func sub(dir string) fs.FS {
	f, err := fs.Sub(files, dir)
	if err != nil {
		panic(err)
	}
	return f
}
