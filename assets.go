package main

import (
	"embed"
	"encoding/json"
)

//go:embed game/catalog.json README.md index.html game/app.mjs game/style.css features/*.md
var assets embed.FS

func init() {
	data, err := assets.ReadFile("game/catalog.json")
	if err != nil {
		panic(err)
	}
	catalog.MapSizes = append([]int{}, supportedMapSizes[:]...)
	if err = json.Unmarshal(data, &catalog); err != nil {
		panic(err)
	}
}
