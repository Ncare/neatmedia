package web

import "embed"

//go:embed index.html styles.css app.js favicon.png favicon.ico
var FS embed.FS
