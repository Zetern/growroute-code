package main

import "embed"

// files holds everything the app needs at run time: the bundled data and the UI.
//
//go:embed data/items.json data/recipes.json ui
var files embed.FS
