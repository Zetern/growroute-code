package core

import (
	"math/rand"
	"sync"
	"testing"
)

func deckFor(v *villain) []string {
	return fillDeck(v, nil)
}

var villainLife = map[string]int{"The Firebug": 8, "Jimmy Snow": 8, "Big Bertha": 8, "Shockinator": 8, "Generic Thug": 10, "Professor Pummel": 10,
	"Dragon Hand": 10, "Kat 5": 10, "Ms. Terry": 14, "Z. Everett Koop": 12, "Dr. Destructo": 16, "Almighty Seth": 18, "Devil Ham": 18, "The Harvester": 20}

// fight plays a whole fight and reports a win. The guide's way alternates the first two cards.
func fight(rng *rand.Rand, v *villain, deck []string, guide bool) bool {
	life := villainLife[v.name]
	if life == 0 {
		life = 15
	}
	a, b := newFighter(8, deck), newFighter(life, v.hand)
	for turn := range 60 {
		var buf [handMax]int
		theirs := b.choices(&buf)
		j := theirs[rng.Intn(len(theirs))]
		known := int8(noCard)
		if a.sees && j >= 0 {
			known = b.hand[j]
		}
		i := -1
		if guide {
			if i = turn % 2; !a.can(i) {
				var mine [handMax]int
				c := a.choices(&mine)
				i = c[rng.Intn(len(c))]
			}
		} else {
			i = bestCard(&a, &b, known, 2)
		}
		play(&a, &b, i, j)
		if a.life <= 0 || b.life <= 0 {
			return a.life > 0
		}
	}
	return false
}

// The advice must win at least as often as the wiki's way of alternating two cards.
func TestFightWins(t *testing.T) {
	const fights = 400
	var wg sync.WaitGroup
	for i := range villains {
		v := &villains[i]
		wg.Go(func() {
			rng := rand.New(rand.NewSource(int64(i)))
			mine, guide := 0, 0
			deck := deckFor(v)
			for range fights {
				if fight(rng, v, deck, false) {
					mine++
				}
				if fight(rng, v, deck, true) {
					guide++
				}
			}
			t.Logf("%-18s %3d%% of fights won, alternating %3d%%   %v", v.name, mine*100/fights, guide*100/fights, deck)
			if mine < guide-fights/20 {
				t.Errorf("%s: worse than alternating", v.name)
			}
		})
	}
	wg.Wait()
}
