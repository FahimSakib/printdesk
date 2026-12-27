package web

import "embed"

// Assets bundles all HTML, CSS, and JS directly into the single PrintDesk executable.
//
//go:embed upload.html admin.html css/* js/*
var Assets embed.FS
