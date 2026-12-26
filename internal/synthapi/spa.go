package synthapi

import (
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
)

const hashedAssetsPrefix = "assets/"

func spaHandler(webDir string) http.Handler {
	if webDir == "" {
		return http.NotFoundHandler()
	}
	fsys := os.DirFS(webDir)
	files := http.FileServerFS(fsys)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		info, err := fs.Stat(fsys, name)
		isFile := name != "" && err == nil && !info.IsDir()
		if !isFile || !strings.HasPrefix(name, hashedAssetsPrefix) {
			w.Header().Set("Cache-Control", "no-store")
		}
		if !isFile {
			index := r.Clone(r.Context())
			index.URL.Path = "/"
			files.ServeHTTP(w, index)
			return
		}
		files.ServeHTTP(w, r)
	})
}
