// Package static serves the built web app (web/dist), so one port is enough
// for a playtest: the page and /play come from the same game server.
package static

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// Handler serves the files in fsys. Paths that are not files and have no
// file extension are app routes (the Vue router uses history mode): they get
// index.html. A missing file is a 404, and folders are never listed.
func Handler(fsys fs.FS) http.Handler {
	files := http.FileServerFS(fsys)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// "/assets/a.js" → "assets/a.js"; "/" → "." (the root folder in an fs.FS).
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" {
			name = "."
		}

		info, err := fs.Stat(fsys, name)
		switch {
		case err != nil && path.Ext(name) == "":
			// Not a file, no extension: an app route like /arena/local.
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFileFS(w, r, fsys, "index.html")
			return
		case err == nil && info.IsDir() && name != ".":
			http.NotFound(w, r) // no folder listings
			return
		}

		// A real file, the root (index.html), or a missing file (the file server answers 404).
		if strings.HasPrefix(name, "assets/") {
			// Vite puts a content hash in every asset name: a new build means new names.
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache") // ask again every time: index.html keeps its name
		}
		files.ServeHTTP(w, r)
	})
}
