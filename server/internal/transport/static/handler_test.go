package static

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"
)

// dist is a tiny built web app: what `npm run build` puts in web/dist.
var dist = fstest.MapFS{
	"index.html":         {Data: []byte("<!doctype html><div id=app></div>")},
	"favicon.ico":        {Data: []byte("icon")},
	"assets/index-a1.js": {Data: []byte("console.log(1)")},
}

func get(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	Handler(dist).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestHandler(t *testing.T) {
	const index = "<!doctype html><div id=app></div>"
	cases := []struct {
		name     string
		path     string
		wantCode int
		wantBody string
	}{
		{"the root is the app", "/", http.StatusOK, index},
		{"a file at the top", "/favicon.ico", http.StatusOK, "icon"},
		{"a built asset", "/assets/index-a1.js", http.StatusOK, "console.log(1)"},
		// History-mode routes: a reload of /arena/local asks the server for
		// it, and the app's router then shows the page.
		{"an app route", "/arena/local", http.StatusOK, index},
		{"a nested app route", "/a/b/c", http.StatusOK, index},
		// A missing file is a 404, not the app: the browser expects
		// JavaScript there, and HTML would fail with a confusing error.
		{"a missing asset", "/assets/gone-b2.js", http.StatusNotFound, ""},
		{"a missing file at the top", "/robots.txt", http.StatusNotFound, ""},
		// The file server would list a folder's files: nobody needs that.
		{"a folder is not listed", "/assets/", http.StatusNotFound, ""},
		{"a folder without the slash", "/assets", http.StatusNotFound, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := get(t, c.path)

			require.Equal(t, c.wantCode, rec.Code)
			if c.wantBody != "" {
				require.Equal(t, c.wantBody, rec.Body.String())
			}
		})
	}
}

func TestHandler_CacheHeaders(t *testing.T) {
	// Built assets have a content hash in their name, so a new build gets new
	// names: they can be cached for good. index.html keeps its name and points
	// at the current assets, so the browser must always ask for it again.
	cases := []struct {
		path string
		want string
	}{
		{"/", "no-cache"},
		{"/arena/local", "no-cache"},
		{"/favicon.ico", "no-cache"},
		{"/assets/index-a1.js", "public, max-age=31536000, immutable"},
	}
	for _, c := range cases {
		t.Run(c.path, func(t *testing.T) {
			require.Equal(t, c.want, get(t, c.path).Header().Get("Cache-Control"))
		})
	}
}

func TestHandler_IndexHTMLRedirectsToRoot(t *testing.T) {
	// The standard file server sends /index.html to /, so the app has one URL.
	rec := get(t, "/index.html")

	require.Equal(t, http.StatusMovedPermanently, rec.Code)
	require.Equal(t, "./", rec.Header().Get("Location"))
}
