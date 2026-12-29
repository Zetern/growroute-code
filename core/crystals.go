package core

// The harmonic crystals, from the Growtopia Wiki.

type crystalRecipe struct {
	name  string
	gives int64
	need  [5]int64 // in the order of crystalNames
}

var crystalNames = [5]string{"Red Crystal", "Green Crystal", "Blue Crystal", "White Crystal", "Black Crystal"}

var crystalRecipes = []crystalRecipe{
	{"Red Crystal Wings", 1, [5]int64{2, 0, 0, 3, 0}},
	{"Golden Crystal Wings", 1, [5]int64{1, 1, 0, 3, 0}},
	{"Golden Crystal Skirt", 1, [5]int64{2, 3, 0, 0, 0}},
	{"Green Crystal Wings", 1, [5]int64{0, 0, 2, 3, 0}},
	{"Aqua Crystal Wings", 1, [5]int64{0, 1, 1, 3, 0}},
	{"Aqua Crystal Skirt", 1, [5]int64{0, 3, 2, 0, 0}},
	{"Blue Crystal Wings", 1, [5]int64{0, 2, 0, 3, 0}},
	{"Purple Crystal Wings", 1, [5]int64{1, 0, 1, 3, 0}},
	{"Purple Crystal Skirt", 1, [5]int64{3, 0, 2, 0, 0}},
	{"Black Crystal Dragon", 1, [5]int64{0, 0, 0, 0, 5}},
	{"Spikey Anime Hair", 1, [5]int64{2, 0, 2, 1, 0}},
	{"Crystal Skull", 1, [5]int64{2, 1, 2, 0, 0}},
	{"Crystal Glaive", 1, [5]int64{0, 2, 0, 1, 2}},
	{"Demonic Arm", 1, [5]int64{2, 0, 0, 0, 3}},
	{"The Gungnir", 1, [5]int64{1, 0, 0, 3, 1}},
	{"Emerald Choker", 1, [5]int64{0, 3, 0, 2, 0}},
	{"Crystal Smithing Tools", 1, [5]int64{1, 1, 1, 0, 2}},
	{"DNA Extractor", 1, [5]int64{0, 0, 0, 2, 3}},
	{"Amethyst Choker", 1, [5]int64{3, 0, 0, 2, 0}},
	{"Static Hair", 1, [5]int64{3, 1, 0, 1, 0}},
	{"Luminous Eyes", 1, [5]int64{0, 0, 0, 1, 4}},
	{"Crystal Shard Necklace", 1, [5]int64{0, 0, 3, 2, 0}},
	{"Crystal Tree", 3, [5]int64{0, 2, 3, 0, 0}},
	{"Crystal Spikes", 5, [5]int64{2, 0, 3, 0, 0}},
	{"Crystal Clock", 1, [5]int64{0, 2, 1, 2, 0}},
	{"Crystal Gate", 1, [5]int64{3, 0, 1, 1, 0}},
	{"Stained Glass", 10, [5]int64{1, 2, 2, 0, 0}},
	{"Shifty Block", 5, [5]int64{2, 1, 1, 1, 0}},
	{"Sapphire Block", 1, [5]int64{0, 0, 5, 0, 0}},
	{"Yellow Diamond", 1, [5]int64{2, 2, 0, 1, 0}},
	{"Steam Lamp", 3, [5]int64{2, 2, 1, 0, 0}},
	{"Gilded Frame", 20, [5]int64{3, 2, 0, 0, 0}},
	{"Golden Cave Crystal", 1, [5]int64{2, 2, 0, 0, 1}},
	{"Amethyst Block", 1, [5]int64{2, 0, 2, 0, 1}},
	{"Plasma Globe", 1, [5]int64{2, 1, 0, 2, 0}},
	{"Harmonic Chimes", 1, [5]int64{1, 0, 2, 2, 0}},
	{"Celestial Kaleidoscope", 1, [5]int64{1, 1, 1, 2, 0}},
	{"Kaleidoscopic Wallpaper", 10, [5]int64{1, 2, 1, 1, 0}},
	{"Demon Crystal", 1, [5]int64{3, 1, 0, 0, 1}},
	{"Opal Block", 1, [5]int64{1, 1, 3, 0, 0}},
	{"Celestial Frame", 10, [5]int64{1, 3, 1, 0, 0}},
	{"Heartstone", 1, [5]int64{3, 0, 0, 1, 1}},
}
