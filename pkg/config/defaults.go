package config

import (
	"embed"
	"fmt"
	"io/fs"
)

//go:embed defaults/*
var embeddedDefaults embed.FS

// EmbeddedFS returns the embedded defaults filesystem for use by --init.
func EmbeddedFS() fs.FS {
	sub, err := fs.Sub(embeddedDefaults, "defaults")
	if err != nil {
		panic(fmt.Sprintf("embedded defaults missing 'defaults' directory: %v", err))
	}
	return sub
}
