package server

import (
	"io/fs"
	"net/http"

	"specview/web"
)

// staticHandler serves the user interface embedded in the binary.
func staticHandler() http.Handler {
	static, err := fs.Sub(web.Static, "static")
	if err != nil {
		panic(err) // the directory is embedded at build time
	}
	return http.FileServerFS(static)
}
