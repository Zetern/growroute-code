package core

// The superpower cards, from the Growtopia Wiki.

type element uint8

const (
	noElement element = iota
	fire
	ice
	muscle
	lightning
	cosmic
)

func (e element) String() string {
	return [...]string{"", "Fire", "Ice", "Muscle", "Lightning", "Cosmic"}[e]
}

// beats: the winner of the two is the only card that has an effect in that turn.
func (e element) beats(o element) bool {
	return e == fire && o == muscle || e == muscle && o == lightning || e == lightning && o == ice || e == ice && o == fire
}

type cardInfo struct {
	name string
	el   element
	hurt int8 // plain damage
}

var cardList = []cardInfo{
	{"Heat Vision", fire, 1}, {"Incinerate", fire, 1}, {"Flame On!", fire, 0}, {"Liquify", fire, 1}, {"Overheat", fire, 0},
	{"Ice Shards", ice, 1}, {"Frost Breath", ice, 0}, {"Ice Barrier", ice, 0}, {"Puddle", ice, 0}, {"Frozen Mirror", ice, 1},
	{"Super Strength", muscle, 1}, {"Super Speed", muscle, 1}, {"Enrage", muscle, 0}, {"Crush", muscle, 0}, {"Regeneration", muscle, 0},
	{"Shocking Fist", lightning, 1}, {"Thunderstorm", lightning, 0}, {"Overcharge", lightning, 0}, {"Megawatt Pulse", lightning, 2}, {"Resuscitate", lightning, 0},
	{"Comet Strike", cosmic, 0}, {"Star Burst", cosmic, 0}, {"Lunar Barrier", cosmic, 0}, {"Nebula Gas", cosmic, 0}, {"Life Harvest", cosmic, 0},
	{"Death Ray", fire, 3}, {"Ban Hammer", ice, 0}, {"g-Virus", muscle, 0}, {"Duct Tape", lightning, 0}, {"Alien Egg", ice, 0},
	{"Lucky Shot", cosmic, 2}, {"Egg Shield", ice, 0}, {"Atomic Backbreaker", fire, 2}, {"Pineapple Spear", lightning, 3},
}

var cardKeys = func() map[string]string {
	m := map[string]string{}
	for _, c := range cardList {
		m[c.name] = letters(c.name)
	}
	return m
}()

// villain is an opponent with the cards it plays and the cards that beat it.
type villain struct {
	name string
	hand []string
	deck []string // bring these; the first two are the ones to alternate
	fill element  // the other cards should be of this element, noElement for any
}

var villains = []villain{
	{"The Firebug", []string{"Flame On!", "Incinerate", "Overheat", "Liquify", "Heat Vision"}, []string{"Frozen Mirror", "Ice Shards"}, noElement},
	{"Jimmy Snow", []string{"Ice Shards", "Ice Barrier", "Puddle", "Frost Breath", "Frozen Mirror"}, []string{"Thunderstorm", "Shocking Fist"}, noElement},
	{"Big Bertha", []string{"Super Strength", "Crush", "Enrage", "Super Speed", "Regeneration"}, []string{"Overheat", "Incinerate"}, noElement},
	{"Shockinator", []string{"Shocking Fist", "Thunderstorm", "Overcharge", "Megawatt Pulse", "Resuscitate"}, []string{"Enrage", "Crush"}, noElement},
	{"Generic Thug", []string{"Super Strength", "Super Strength", "Enrage", "Puddle", "Frozen Mirror"}, []string{"Incinerate", "Flame On!"}, lightning},
	{"Professor Pummel", []string{"Incinerate", "Liquify", "Super Speed", "Regeneration", "Enrage"}, []string{"Incinerate", "Flame On!"}, noElement},
	{"Dragon Hand", []string{"Incinerate", "Incinerate", "Megawatt Pulse", "Megawatt Pulse", "Overcharge"}, []string{"Crush", "Regeneration"}, ice},
	{"Kat 5", []string{"Thunderstorm", "Megawatt Pulse", "Ice Barrier", "Ice Shards", "Frost Breath"}, []string{"Overcharge", "Shocking Fist", "Thunderstorm"}, noElement},
	{"Ms. Terry", []string{"Incinerate", "Liquify", "Ice Shards", "Frost Breath", "Super Strength", "Enrage", "Shocking Fist", "Thunderstorm"}, []string{"Super Speed", "Regeneration", "Incinerate", "Megawatt Pulse", "Frozen Mirror"}, noElement},
	{"Z. Everett Koop", []string{"g-Virus", "g-Virus", "Ice Shards", "Ice Barrier", "Shocking Fist"}, []string{"Incinerate", "Flame On!"}, lightning},
	{"Dr. Destructo", []string{"Death Ray", "Overheat", "Frozen Mirror", "Enrage", "Megawatt Pulse"}, []string{"Frost Breath", "Frozen Mirror"}, muscle},
	{"Almighty Seth", []string{"Duct Tape", "Incinerate", "Flame On!", "Frost Breath", "Thunderstorm"}, []string{"Crush", "Regeneration"}, ice},
	{"Devil Ham", []string{"Ban Hammer", "Incinerate", "Frozen Mirror", "Crush", "Resuscitate"}, []string{"Frost Breath", "Frozen Mirror"}, lightning},
	{"H.R. Geiger", []string{"Alien Egg", "Liquify", "Regeneration", "Thunderstorm", "Star Burst"}, []string{"Overcharge", "Thunderstorm", "Megawatt Pulse", "Regeneration", "Flame On!"}, noElement},
	{"Paddy O'Malice", []string{"Lucky Shot", "Liquify", "Frost Breath", "Enrage", "Thunderstorm"}, []string{"Regeneration", "Incinerate", "Overheat", "Frozen Mirror", "Megawatt Pulse"}, noElement},
	{"Bunny Barko", []string{"Egg Shield", "Frost Breath", "Frozen Mirror", "Crush", "Super Speed"}, []string{"Incinerate", "Overheat"}, lightning},
	{"El Peligro", []string{"Atomic Backbreaker", "Frozen Mirror", "Super Strength", "Super Speed", "Shocking Fist"}, []string{"Frost Breath", "Frozen Mirror"}, muscle},
	{"Pine-Fresh", []string{"Pineapple Spear", "Flame On!", "Frost Breath", "Super Speed", "Overcharge"}, []string{"Crush", "Regeneration"}, ice},
	{"The Harvester", []string{"Life Harvest", "Incinerate", "Frozen Mirror", "Crush", "Megawatt Pulse"}, []string{"Frost Breath", "Frozen Mirror", "Super Speed", "Crush", "Super Strength"}, noElement},
}

// fillOrder are the cards that help most as the last ones of a deck.
var fillOrder = []string{"Regeneration", "Super Speed", "Frozen Mirror", "Megawatt Pulse", "Flame On!", "Incinerate", "Frost Breath", "Ice Barrier",
	"Shocking Fist", "Crush", "Ice Shards", "Super Strength", "Resuscitate", "Liquify", "Enrage", "Thunderstorm", "Heat Vision", "Overcharge", "Puddle", "Overheat"}

// fillDeck picks five cards against a villain. has says what the player owns, nil for everything.
func fillDeck(v *villain, has func(string) bool) []string {
	var deck []string
	add := func(name string) {
		if len(deck) == 5 || has != nil && !has(name) {
			return
		}
		for _, d := range deck {
			if d == name {
				return
			}
		}
		deck = append(deck, name)
	}
	for _, name := range v.deck {
		add(name)
	}
	for _, name := range fillOrder {
		if v.fill != noElement && cardEl(cardIndex(name)) == v.fill {
			add(name)
		}
	}
	for _, name := range fillOrder {
		add(name)
	}
	return deck
}
