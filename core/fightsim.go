package core

// Weighs the cards of a fight: every card the player can play against every card the villain can play, a few
// turns ahead. The effects follow the card texts. What the villain picks is chance.

const (
	cHeat = iota
	cIncinerate
	cFlame
	cLiquify
	cOverheat
	cShards
	cFrost
	cBarrier
	cPuddle
	cMirror
	cStrength
	cSpeed
	cEnrage
	cCrush
	cRegen
	cFist
	cStorm
	cOvercharge
	cPulse
	cResus
	cComet
	cBurst
	cLunar
	cNebula
	cHarvest
	cRay
	cBan
	cVirus
	cTape
	cEgg
	cLucky
	cEggShield
	cBackbreaker
	cSpear
	noCard = -1
)

const handMax = 8

type fighter struct {
	life, max int8
	n         int8
	hand      [handMax]int8 // cards
	cool      [handMax]int8 // turns until it can be played
	hot       bool          // Overheat: this turn's Fire cards are stronger
	flames    int8          // turns in which hitting this one hurts
	barrier   bool
	shell     int8 // Egg Shield
	puddle    int8 // turns in which own Lightning hurts
	storm     int8 // turns of lightning damage to come
	enraged   bool
	charged   bool
	revive    int8
	regen     bool
	frozen    bool // only Fire
	sees      bool // knows the other's card
	taped     element
	tapedFor  int8
	warned    int8
	zombies   int8 // gnawing on this one
	egg       int8
	eggOn     element
	tired     bool // only Lightning
}

func (f *fighter) can(i int) bool {
	el := cardList[f.hand[i]].el
	return f.cool[i] == 0 && !(f.frozen && el != fire) && !(f.tapedFor > 0 && el == f.taped) && !(f.tired && el != lightning)
}

func cardEl(c int8) element {
	if c < 0 {
		return noElement
	}
	return cardList[c].el
}

// hit works out what x's card does to y in this turn.
func hit(x, y *fighter, cx, cy int8, yWorks, backfire bool) (damage int8) {
	if cx < 0 {
		return 0
	}
	damage = cardList[cx].hurt
	switch {
	case cx == cIncinerate && cardEl(cy) == muscle:
		damage = 2
	case cx == cCrush && cardEl(cy) == lightning:
		damage = 3
	}
	if damage == 0 {
		return 0
	}
	el := cardEl(cx)
	if x.hot && el == fire {
		damage++
	}
	if x.charged && el == lightning {
		damage++
	}
	if x.enraged {
		damage++
		x.enraged = false
	}
	if backfire {
		return damage
	}
	if yWorks && cy == cEnrage {
		damage--
	}
	if (y.barrier || yWorks && cy == cBarrier) && damage > 0 {
		y.barrier = false
		if el != lightning {
			return 0
		}
	}
	if (y.shell > 0 || yWorks && cy == cEggShield) && damage > 0 {
		if damage == 1 {
			return 0
		}
		y.shell = 0
	}
	return max(damage, 0)
}

func (f *fighter) hurt(n int8) { f.life -= n }

// play carries out one turn; i and j are places in the hands, -1 for no card.
func play(a, b *fighter, i, j int) {
	ca, cb := int8(noCard), int8(noCard)
	if i >= 0 {
		ca = a.hand[i]
	}
	if j >= 0 {
		cb = b.hand[j]
	}
	ea, eb := cardEl(ca), cardEl(cb)
	aBack, bBack := cb == cMirror && ea == fire, ca == cMirror && eb == fire
	aWorks := ca >= 0 && !(eb.beats(ea) && !(a.hot && ea == fire && eb == ice))
	bWorks := cb >= 0 && !(ea.beats(eb) && !(b.hot && eb == fire && ea == ice))
	toB, toA := int8(0), int8(0)
	aOld, bOld := *a, *b
	if aWorks || aBack {
		if n := hit(a, b, ca, cb, bWorks, aBack); aBack {
			toA += n
		} else {
			toB += n
		}
	} else if ca == cSpear {
		toB++
	}
	if bWorks || bBack {
		if n := hit(b, a, cb, ca, aWorks, bBack); bBack {
			toB += n
		} else {
			toA += n
		}
	} else if cb == cSpear {
		toA++
	}
	struck := func(x, y *fighter, old *fighter, cx, cy int8, xWorks, yWorks bool, n int8) { // x's card hurt y
		if n <= 0 || !xWorks {
			return
		}
		if old.flames > 0 || yWorks && cy == cFlame {
			x.hurt(1)
		}
		if cardEl(cx) == muscle {
			y.charged, x.storm = false, 0
		}
		x.zombies = max(x.zombies-n, 0) // each hit kills one of y's zombies
	}
	b.hurt(toB)
	a.hurt(toA)
	struck(a, b, &bOld, ca, cb, aWorks && !aBack, bWorks, toB)
	struck(b, a, &aOld, cb, ca, bWorks && !bBack, aWorks, toA)
	for n := range 2 { // what lasts
		x, cx := a, ca
		if n == 1 {
			x, cx = b, cb
		}
		if cardEl(cx) == lightning && x.puddle > 0 {
			x.hurt(1)
		}
		if x.egg > 0 && cx >= 0 {
			if x.eggOn == cardEl(cx) {
				x.hurt(5)
				x.egg = 0
			}
			x.eggOn = cardEl(cx)
		}
		x.regenTick()
		if x.storm > 0 {
			x.hurt(1)
			x.storm--
		}
		if x.zombies > 0 {
			x.hurt(x.zombies)
		}
		tick(&x.flames)
		tick(&x.shell)
		tick(&x.puddle)
		tick(&x.tapedFor)
		tick(&x.egg)
	}
	a.hot, a.frozen, a.sees, a.tired = false, false, false, false
	b.hot, b.frozen, b.sees, b.tired = false, false, false, false
	if aWorks && !aBack {
		lasting(a, b, ca, cb, j, bWorks)
	}
	if bWorks && !bBack {
		lasting(b, a, cb, ca, i, aWorks)
	}
	for _, x := range []*fighter{a, b} {
		if x.life <= 0 && x.revive > 0 {
			x.life, x.revive = 1, 0
		}
		tick(&x.revive)
		x.life = min(x.life, x.max)
	}
	rest(a, i, ca)
	rest(b, j, cb)
}

func (f *fighter) regenTick() {
	if f.regen {
		f.life++
		f.regen = false
	}
}

func tick(n *int8) {
	if *n > 0 {
		*n--
	}
}

// rest makes the cards wait: one turn, or two for the slow ones.
func rest(f *fighter, i int, c int8) {
	for n := range f.n {
		tick(&f.cool[n])
	}
	if i >= 0 {
		f.cool[i] = max(f.cool[i], 1)
		if c == cPulse || c == cSpeed {
			f.cool[i] = 2
		}
	}
}

// lasting adds the effects of x's card that begin now.
func lasting(x, y *fighter, cx, cy int8, yPlace int, yWorks bool) {
	switch cx {
	case cFlame:
		x.flames = 3
		x.life++
	case cLiquify:
		if yPlace >= 0 {
			y.cool[yPlace] = 100
		}
	case cOverheat:
		x.hot = true
	case cFrost:
		y.frozen = true
	case cBarrier:
		x.barrier = x.barrier || !yWorks || cy < 0 || cardList[cy].hurt == 0
	case cPuddle:
		y.puddle = 3
	case cSpeed:
		x.sees = true
	case cEnrage:
		x.enraged = true
	case cRegen:
		x.life++
		x.regen = true
	case cStorm:
		y.storm = 2
	case cOvercharge:
		x.charged = true
	case cResus:
		x.revive = 3
	case cBan:
		if y.warned++; y.warned >= 3 {
			y.life, y.revive = 0, 0
		}
	case cVirus:
		y.zombies++
	case cTape:
		if cy >= 0 {
			y.taped, y.tapedFor = cardEl(cy), 3
		}
	case cEgg:
		y.egg, y.eggOn = 4, cardEl(cy)
	case cEggShield:
		x.shell = 4
	case cSpear:
		x.tired = true
	}
}

func worth(a, b *fighter) (float64, bool) {
	switch {
	case a.life <= 0 && b.life <= 0:
		return -300, true
	case b.life <= 0:
		return 1000 + float64(a.life), true
	case a.life <= 0:
		return -1000, true
	}
	v := 13*float64(a.life) - 10*float64(b.life) - 60/float64(a.life) - 6*float64(a.warned*a.warned) - 45*float64(a.zombies) + 25*float64(b.zombies) + 5*float64(a.flames) - 5*float64(b.flames)
	if a.charged {
		v += 6
	}
	if b.charged {
		v -= 6
	}
	if a.revive > 0 {
		v += 5
	}
	return v, false
}

// choices fills in the places that can be played. Without any, the only choice is to do nothing.
func (f *fighter) choices(buf *[handMax]int) []int {
	n := 0
	for i := range int(f.n) {
		if f.can(i) {
			buf[n] = i
			n++
		}
	}
	if n == 0 {
		buf[0], n = -1, 1
	}
	return buf[:n]
}

func lookAhead(a, b *fighter, depth int) float64 {
	v, over := worth(a, b)
	if over && v > 0 {
		v += 40 * float64(depth) // win now rather than later
	}
	if over || depth == 0 {
		return v
	}
	var ba, bb [handMax]int
	mine, theirs := a.choices(&ba), b.choices(&bb)
	if a.sees {
		sum := 0.0
		for _, j := range theirs {
			best := -1e9
			for _, i := range mine {
				x, y := *a, *b
				play(&x, &y, i, j)
				best = max(best, lookAhead(&x, &y, depth-1))
			}
			sum += best
		}
		return sum / float64(len(theirs))
	}
	best := -1e9
	for _, i := range mine {
		sum := 0.0
		for _, j := range theirs {
			x, y := *a, *b
			play(&x, &y, i, j)
			sum += lookAhead(&x, &y, depth-1)
		}
		best = max(best, sum/float64(len(theirs)))
	}
	return best
}

// bestCard returns the place of the card to play now, -1 for none. known is the villain's next card if the
// player can see it, otherwise noCard.
func bestCard(a, b *fighter, known int8, depth int) int {
	var ba, bb [handMax]int
	theirs := b.choices(&bb)
	if known >= 0 {
		for i := range int(b.n) {
			if b.hand[i] == known {
				bb[0] = i
				theirs = bb[:1]
				break
			}
		}
	}
	best, pick := -1e9, -1
	for _, i := range a.choices(&ba) {
		sum := 0.0
		for _, j := range theirs {
			x, y := *a, *b
			play(&x, &y, i, j)
			sum += lookAhead(&x, &y, depth-1)
		}
		if v := sum / float64(len(theirs)); v > best {
			best, pick = v, i
		}
	}
	return pick
}

func cardIndex(name string) int8 {
	for i, c := range cardList {
		if c.name == name {
			return int8(i)
		}
	}
	return noCard
}

func newFighter(life int, hand []string) fighter {
	f := fighter{life: int8(life), max: int8(life)}
	for _, name := range hand {
		if c := cardIndex(name); c >= 0 && f.n < handMax {
			f.hand[f.n] = c
			f.n++
		}
	}
	return f
}
