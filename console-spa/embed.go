// Package consolespa embeds the console SPA (dist/) as a static file tree.
// The frontend code is owned by a separate frontend agent; this package only
// provides the Go embed mount point controlled by the AI_KERNEL_UI env var
// (value "spa" serves the SPA, any other value keeps the legacy console).
//
// Default build (no tags): the package compiles without any frontend build
// output. spaFS is a tiny in-memory placeholder so `go build ./...` works on
// a fresh checkout with no `npm run build` step. Add `-tags spa_embed` after
// `npm run build` to override spaFS with the real dist/ tree (see
// embed_spa.go).
package consolespa

import (
	"io"
	"io/fs"
	"time"
)

// spaFS is the file system served by Files(). The default build points it
// at a placeholder; the spa_embed build overrides it at init time with the
// real embedded dist/.
var spaFS fs.FS = placeholderFS{}

// Files returns the embedded SPA file system. In the default build this is a
// single placeholder index.html; in the spa_embed build it is the real
// dist/ tree rooted at dist/.
func Files() (fs.FS, error) {
	return spaFS, nil
}

// placeholderFS is a minimal in-memory FS used when the real dist is not
// embedded. It satisfies fs.FS so callers can Walk/Stat it without
// special-casing the OSS build.
type placeholderFS struct{}

func (placeholderFS) Open(name string) (fs.File, error) {
	if name != "index.html" {
		return nil, fs.ErrNotExist
	}
	return &placeholderFile{
		contents: []byte("<!doctype html><title>AI Development Kernel</title><p>SPA build not embedded. Use -tags spa_embed after npm run build.</p>"),
		modTime:  time.Unix(0, 0).UTC(),
	}, nil
}

type placeholderFile struct {
	contents []byte
	offset   int
	modTime  time.Time
}

func (f *placeholderFile) Stat() (fs.FileInfo, error) { return f, nil }
func (f *placeholderFile) Read(p []byte) (int, error) {
	if f.offset >= len(f.contents) {
		return 0, io.EOF
	}
	n := copy(p, f.contents[f.offset:])
	f.offset += n
	return n, nil
}
func (f *placeholderFile) Close() error     { return nil }
func (f *placeholderFile) Name() string     { return "index.html" }
func (f *placeholderFile) Size() int64      { return int64(len(f.contents)) }
func (f *placeholderFile) Mode() fs.FileMode { return 0o644 }
func (f *placeholderFile) ModTime() time.Time { return f.modTime }
func (f *placeholderFile) IsDir() bool       { return false }
func (f *placeholderFile) Sys() any           { return nil }
