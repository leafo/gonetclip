package main

import "embed"

//go:embed index.html app.js styles.css favicon.svg
var embeddedFiles embed.FS

var (
	indexHTML  = mustReadAsset("index.html")
	appJS      = mustReadAsset("app.js")
	stylesCSS  = mustReadAsset("styles.css")
	faviconSVG = mustReadAsset("favicon.svg")
)

func mustReadAsset(path string) []byte {
	data, err := embeddedFiles.ReadFile(path)
	if err != nil {
		panic(err)
	}
	return data
}
