package web

import "embed"

//go:embed index.html styles.css app.js favicon.png
var FS embed.FS
