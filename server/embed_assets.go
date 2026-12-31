package main

import "embed"

//go:embed embedded/vocab.json all:embedded/audio
var embeddedAssets embed.FS

//go:embed all:embedded/web
var embeddedWeb embed.FS
