// Package web embeds the phone/editor web app served by the agent.
package web

import "embed"

// Files holds the static web app.
//
//go:embed *.html *.css *.js *.svg *.png *.webmanifest *.mp4
var Files embed.FS
