//go:build spa_embed

package consolespa

import (
	"embed"
	"io/fs"
)

// embedReal embeds the built dist/ tree. This file is only compiled when
// the build includes `-tags spa_embed` (typically combined with `-tags saas`
// for the full commercial gateway). Run `npm run build` in console-spa/
// before invoking go build with this tag.

//go:embed dist
var distFS embed.FS

func init() {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		panic("consolespa: cannot open embedded dist/: " + err.Error())
	}
	spaFS = sub
}
