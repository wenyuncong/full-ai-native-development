package console

import (
	"embed"
	"io/fs"
)

//go:embed index.html styles.css app.js
var files embed.FS

func Files() fs.FS {
	return files
}
