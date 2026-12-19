package adminui

import (
	"embed"
	"io/fs"
)

//go:embed static/*
var AdminAssets embed.FS

func StaticFS() (fs.FS, error) {
	return fs.Sub(AdminAssets, "static")
}
