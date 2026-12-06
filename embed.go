package assets

import "embed"

// FrontendDist holds the compiled Vue 3 frontend bundle embedded into both
// the Desktop portable binary and the headless Docker/Web server binary.
//
//go:embed all:frontend/dist
var FrontendDist embed.FS
