package core

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// Chemsynth help: finds the ten tanks on the picture and shows the next tool. It only reads.

// ColorPicture gives the colours of a screenshot.
type ColorPicture struct {
	W, H int
	RGB  func(x, y int) (r, g, b uint8)
}

const synthTanks = 10

// synthRow holds the colours of the ten tanks: 0 red, 1 yellow, 2 green, 3 blue, 4 pink.
type synthRow [synthTanks]uint8

const synthUnknown = 9

var synthColors = [5]string{"red", "yellow", "green", "blue", "pink"}

type synthTool uint8

const (
	synthCatalyst synthTool = iota
	synthStirrer
	synthReplicator
	synthCentrifuge
	synthSolvent
)

var synthNames = [5]string{"Catalyst", "Stirrer", "Replicator", "Centrifuge", "Solvent"}

type synthMove struct {
	tool synthTool
	tank int // from 0
}

// synthRun gives the first and last tank of the group with one colour around tank i.
func synthRun(s synthRow, i int) (a, b int) {
	a, b = i, i
	for a > 0 && s[a-1] == s[i] {
		a--
	}
	for b < synthTanks-1 && s[b+1] == s[i] {
		b++
	}
	return a, b
}

// synthUse gives the row after a tool. ok is false if the tool changes nothing there. The new chemical
// of a solvent is random in the game, so it is unknown here.
func synthUse(s synthRow, m synthMove) (synthRow, bool) {
	was, i := s, m.tank
	switch m.tool {
	case synthCatalyst:
		a, b := synthRun(s, i)
		for k := a; k <= b; k++ {
			s[k] = (was[i] + 1) % 5
		}
	case synthStirrer:
		if i > 0 && i < synthTanks-1 {
			s[i-1], s[i+1] = s[i+1], s[i-1]
		}
	case synthReplicator:
		copy(s[i+1:], was[i:])
	case synthCentrifuge: // mirrors as many as there are on the shorter side
		for k := 1; k <= min(i, synthTanks-1-i); k++ {
			s[i-k], s[i+k] = s[i+k], s[i-k]
		}
	case synthSolvent:
		copy(s[i:], was[i+1:])
		s[synthTanks-1] = synthUnknown
	}
	return s, s != was
}

// synthNext calls add for every tool with a certain result.
func synthNext(s synthRow, lack uint8, add func(synthRow, synthMove)) {
	for tool := synthCatalyst; tool < synthSolvent; tool++ {
		if lack>>tool&1 != 0 {
			continue
		}
		for i := range synthTanks {
			if tool == synthCatalyst && i > 0 && s[i] == s[i-1] ||
				tool == synthCentrifuge && min(i, synthTanks-1-i) < 2 { // the same as another move
				continue
			}
			if to, ok := synthUse(s, synthMove{tool, i}); ok {
				add(to, synthMove{tool, i})
			}
		}
	}
}

// synthBefore calls add for every row from which one tool leads to s.
func synthBefore(s synthRow, lack uint8, add func(synthRow, synthMove)) {
	for _, tool := range []synthTool{synthStirrer, synthCentrifuge} { // these undo themselves
		for i := 1; i < synthTanks-1 && lack>>tool&1 == 0; i++ {
			if tool == synthCentrifuge && min(i, synthTanks-1-i) < 2 {
				continue
			}
			if from, ok := synthUse(s, synthMove{tool, i}); ok {
				add(from, synthMove{tool, i})
			}
		}
	}
	for i := 0; i < synthTanks-1 && lack>>synthReplicator&1 == 0; i++ {
		if s[i] != s[i+1] {
			continue
		}
		from := s
		copy(from[i+1:], s[i+2:])
		for c := range uint8(5) {
			from[synthTanks-1] = c
			if from != s {
				add(from, synthMove{synthReplicator, i})
			}
		}
	}
	for a := 0; a < synthTanks && lack>>synthCatalyst&1 == 0; a++ {
		c := (s[a] + 4) % 5
		if a > 0 && s[a-1] == c {
			continue
		}
		from := s
		for b := a; b < synthTanks && s[b] == s[a]; b++ {
			from[b] = c
			if b == synthTanks-1 || s[b+1] != c {
				add(from, synthMove{synthCatalyst, a})
			}
		}
	}
}

type synthStep struct {
	row  synthRow // the row on the other side of the move
	move synthMove
}

// synthSet is a set of rows: a bit for each of the 5^10.
type synthSet []uint64

func newSynthSet() synthSet { return make(synthSet, 9765625/64+1) }

// add tells if the row is new.
func (set synthSet) add(s synthRow) bool {
	n := 0
	for _, c := range s {
		n = n*5 + int(c)
	}
	old := set[n>>6]
	set[n>>6] |= 1 << (n & 63)
	return set[n>>6] != old
}

func (set synthSet) has(s synthRow) bool {
	n := 0
	for _, c := range s {
		n = n*5 + int(c)
	}
	return set[n>>6]>>(n&63)&1 != 0
}

// synthSolver finds ways to one target row.
type synthSolver struct {
	target synthRow
	lack   uint8                    // a bit for every tool the player does not have
	back   map[synthRow]synthStep   // every row at most synthBack moves before the target, with the next move
	near   synthSet                 // the same rows
	seen   synthSet                 // used by solve, kept to spare the memory
	plans  map[synthRow][]synthMove // solved rows, so a row seen again costs nothing
}

const (
	synthBack = 3
	synthFull = 3   // moves from the start that are searched completely
	synthBeam = 450 // rows kept after that
	synthDeep = 18
)

func newSynthSolver(target synthRow, lack uint8) *synthSolver {
	v := &synthSolver{target: target, lack: lack, back: map[synthRow]synthStep{target: {}}, near: newSynthSet(), seen: newSynthSet(), plans: map[synthRow][]synthMove{}}
	v.near.add(target)
	layer := []synthRow{target}
	for range synthBack {
		var next []synthRow
		for _, s := range layer {
			synthBefore(s, lack, func(from synthRow, m synthMove) {
				if v.near.add(from) {
					v.back[from] = synthStep{s, m}
					next = append(next, from)
				}
			})
		}
		layer = next
	}
	return v
}

// synthFar guesses the number of moves that are left, as if only the catalyst existed.
func synthFar(s, target synthRow) int {
	n, last := 0, 0
	for i := range s {
		d := int(target[i]+5-s[i]) % 5
		n += max(0, d-last)
		last = d
	}
	return n
}

// solve gives the moves to the target. Up to six moves the way is the shortest, after that a good one.
// It gives nil if it finds no certain way.
func (v *synthSolver) solve(start synthRow) []synthMove {
	if way, ok := v.plans[start]; ok {
		return slices.Clone(way)
	}
	if len(v.plans) > 256 {
		clear(v.plans)
	}
	way := v.search(start)
	v.plans[start] = slices.Clone(way)
	return way
}

func (v *synthSolver) search(start synthRow) []synthMove {
	type node struct {
		row  synthRow
		from int32
		move synthMove
	}
	nodes := []node{{row: start, from: -1}}
	seen := v.seen
	clear(seen)
	seen.add(start)
	hit := int32(-1)
	if v.near.has(start) {
		hit = 0
	}
	layer := []int32{0}
	for depth := 1; depth <= synthDeep && hit < 0 && len(layer) > 0; depth++ {
		first := len(nodes)
		for _, at := range layer {
			synthNext(nodes[at].row, v.lack, func(to synthRow, m synthMove) {
				if seen.add(to) {
					if hit < 0 && v.near.has(to) {
						hit = int32(len(nodes))
					}
					nodes = append(nodes, node{to, at, m})
				}
			})
			if hit >= 0 {
				break
			}
		}
		layer = layer[:0:0]
		var by [64][]int32
		for i := first; i < len(nodes); i++ {
			far := 0
			if depth >= synthFull {
				far = synthFar(nodes[i].row, v.target)
			}
			by[far] = append(by[far], int32(i))
		}
		for _, some := range by {
			if depth >= synthFull {
				some = some[:min(len(some), synthBeam-len(layer))]
			}
			layer = append(layer, some...)
		}
	}
	if hit < 0 {
		return nil
	}
	var way []synthMove
	for at := hit; nodes[at].from >= 0; at = nodes[at].from {
		way = append(way, nodes[at].move)
	}
	slices.Reverse(way)
	for at := nodes[hit].row; at != v.target; at = v.back[at].row {
		way = append(way, v.back[at].move)
	}
	return way
}

// synthRenew gives the next move if there is no certain way: it works from the left, and takes the
// solvent where the catalyst would spoil the tank before.
func synthRenew(s, target synthRow, lack uint8) (m synthMove, ok bool) {
	i := 0
	for i < synthTanks-1 && s[i] == target[i] {
		i++
	}
	reach := lack>>synthCatalyst&1 == 0
	for c := s[i]; i > 0 && c != target[i]; c = (c + 1) % 5 {
		reach = reach && c != s[i-1]
	}
	if reach {
		return synthMove{synthCatalyst, i}, true
	}
	return synthMove{synthSolvent, i}, lack>>synthSolvent&1 == 0
}

// Finding the tanks

type synthBoard struct {
	x, y, p float64 // the corner of the first tank and the size of a tank
	now     synthRow
	target  synthRow
}

func (b *synthBoard) spot(i int) Spot {
	return Spot{b.x + float64(i)*b.p, b.y, b.p, b.p}
}

// synthFrame tells if a colour is the light grey of the metal frame.
func synthFrame(r, g, b uint8) bool {
	lo, hi := min(r, g, b), max(r, g, b)
	return lo > 125 && hi < 236 && hi-lo < 42
}

// synthHue gives the chemical with this colour, or synthUnknown.
func synthHue(r, g, b uint8) uint8 {
	lo, hi := int(min(r, g, b)), int(max(r, g, b))
	if hi-lo < 38 || hi < 90 {
		return synthUnknown
	}
	R, G, B, d := float64(r), float64(g), float64(b), float64(hi-lo)
	h := 0.0
	switch hi {
	case int(r):
		h = math.Mod((G-B)/d+6, 6)
	case int(g):
		h = (B-R)/d + 2
	default:
		h = (R-G)/d + 4
	}
	switch h *= 60; {
	case h < 18 || h > 328:
		return 0
	case h > 34 && h < 91:
		return 1
	case h > 95 && h < 150:
		return 2
	case h > 193 && h < 228:
		return 3
	case h > 252 && h < 325:
		return 4
	}
	return synthUnknown
}

func (pic ColorPicture) synthAt(x, y float64) (r, g, b uint8) {
	return pic.RGB(min(max(int(x), 0), pic.W-1), min(max(int(y), 0), pic.H-1))
}

// synthArea gives the colour of most points in a part of a tank, and the share of the points that have it.
func (pic ColorPicture) synthArea(x0, y0, x1, y1 float64) (uint8, float64) {
	const n = 9
	var count [synthUnknown + 1]int
	for i := range n {
		for j := range n {
			count[synthHue(pic.synthAt(x0+(x1-x0)*float64(i)/(n-1), y0+(y1-y0)*float64(j)/(n-1)))]++
		}
	}
	best := uint8(0)
	for c := range uint8(5) {
		if count[c] > count[best] {
			best = c
		}
	}
	return best, float64(count[best]) / (n * n)
}

// synthTank reads one tank with its corner at x, y.
func (pic ColorPicture) synthTank(x, y, p float64) (now, target uint8, ok bool) {
	now, share := pic.synthArea(x+0.2*p, y+0.22*p, x+0.8*p, y+0.78*p)
	if share < 0.62 {
		now = synthUnknown
	}
	target, part := pic.synthArea(x+0.42*p, y+0.89*p, x+0.58*p, y+0.93*p)
	if part < 0.6 {
		target = synthUnknown
	}
	return now, target, now != synthUnknown && target != synthUnknown
}

// synthLevel finds the top of the tanks: grey frame above, left and right of the targets, colour between.
func (pic ColorPicture) synthLevel(x, row, p float64) (y float64, ok bool) {
	best, sum, n := 0, 0.0, 0.0
	for t := row - 0.86*p; t < row-0.1*p; t += max(1, p/45) {
		if t < 0 || t+p > float64(pic.H) {
			continue
		}
		score := 0
		for i := range synthTanks {
			if score < 4*(i-1) { // too little to be the place
				break
			}
			left := x + float64(i)*p
			for _, at := range [4][2]float64{{0.3, 0.115}, {0.7, 0.115}, {0.2, 0.965}, {0.8, 0.965}} {
				if synthFrame(pic.synthAt(left+at[0]*p, t+at[1]*p)) {
					score++
				}
			}
			for _, at := range [4][2]float64{{0.3, 0.2}, {0.7, 0.2}, {0.2, 0.85}, {0.8, 0.85}} {
				if synthHue(pic.synthAt(left+at[0]*p, t+at[1]*p)) != synthUnknown {
					score++
				}
			}
		}
		if score > best {
			best, sum, n = score, 0, 0
		}
		if score == best {
			sum += t
			n++
		}
	}
	return sum / max(n, 1), best >= 52 // of 80
}

// The lid of a tank is grey, green if the tank is right, or shows all colours if a tool can be used there.
// In every picture seen, two tanks five apart are lit; the light moves on by itself.
const (
	synthGrey = iota
	synthGreen
	synthLit
)

func (pic ColorPicture) synthLid(x, y, p float64) int {
	count := [synthUnknown + 1]int{}
	kinds := 0
	for i := range 9 {
		c := synthHue(pic.synthAt(x+p*(0.15+0.0875*float64(i)), y+0.065*p))
		if count[c]++; count[c] == 1 && c != synthUnknown {
			kinds++
		}
	}
	switch {
	case kinds >= 3:
		return synthLit
	case count[2] >= 6:
		return synthGreen
	}
	return synthGrey
}

// synthLids counts the lids that fit the colours. It gives 0 if the lit tanks are not two that are five apart.
func (pic ColorPicture) synthLids(b *synthBoard) (fit int) {
	var lids [synthTanks]int
	lit := 0
	for i := range lids {
		lids[i] = pic.synthLid(b.x+float64(i)*b.p, b.y, b.p)
		if lids[i] == synthLit {
			lit++
		}
		if lids[i] == synthLit || (lids[i] == synthGreen) == (b.now[i] == b.target[i]) {
			fit++
		}
	}
	for i := range synthTanks / 2 {
		if lit == 2 && lids[i] == synthLit && lids[i+synthTanks/2] == synthLit {
			return fit
		}
	}
	return 0
}

// synthTries limits the time for a picture that is full of framed blocks.
const synthTries = 60

// synthBar is the place of a grey bar, and its number in an even row of bars.
type synthBar struct {
	n int
	x float64
}

// synthFit gives the place of bar n and the distance of the bars, from the bars n to n+10.
func synthFit(bars []synthBar, n int, p float64) (x, step float64, ok bool) {
	var c, sn, sx, snn, snx float64
	for _, b := range bars {
		if k := float64(b.n - n); k >= 0 && k <= synthTanks {
			c, sn, sx, snn, snx = c+1, sn+k, sx+b.x, snn+k*k, snx+k*b.x
		}
	}
	if c < 7 {
		return 0, 0, false
	}
	step = (c*snx - sn*sx) / (c*snn - sn*sn)
	return (sx - step*sn) / c, step, math.Abs(step-p) < 0.05*p
}

// synthFind looks for a row of exactly ten tanks.
func synthFind(pic ColorPicture) (best synthBoard, ok bool) {
	if pic.RGB == nil || pic.W < 400 || pic.H < 200 {
		return best, false
	}
	least := max(24, float64(pic.W)/50)
	var chains []synthBar // bars that were used, with the distance to the next one
	most := 0
	var hits []synthBar
	var tried []synthBoard // places that are no tanks
	var bars []float64     // the middles of the grey bars in one row of the picture
	for row := 8; row < pic.H && len(tried) < synthTries; row += 8 {
		bars, chains = bars[:0], chains[:0]
		from := -1
		for x := 0; x < pic.W; x += 2 {
			if synthFrame(pic.RGB(x, row)) {
				if from < 0 {
					from = x
				}
			} else if from >= 0 {
				if x-from <= pic.W/40 {
					bars = append(bars, float64(from+x-2)/2)
				}
				from = -1
			}
		}
		for i := 0; i+6 < len(bars); i++ {
			for j := i + 1; j < min(i+4, len(bars)); j++ {
				p := bars[j] - bars[i]
				if p < least || p > float64(pic.W)/10 {
					continue
				}
				if slices.ContainsFunc(chains, func(c synthBar) bool {
					return c.x == bars[i] && math.Abs(p-float64(c.n)) < 0.03*p+1
				}) {
					continue
				}
				first, last, k := bars[i], bars[i], 0
				hits = append(hits[:0], synthBar{0, first})
				for _, at := range bars[j:] { // follow the bars, one or two may be hidden
					step := math.Round((at - last) / p)
					if step > 3 {
						break
					}
					if step >= 1 && math.Abs(at-last-step*p) < 0.07*p*step {
						k += int(step)
						last = at
						hits = append(hits, synthBar{k, at})
						p = (last - first) / float64(k)
					}
				}
				if len(hits) < 8 {
					continue
				}
				for _, h := range hits { // the rest of these bars needs no look from its own start
					chains = append(chains, synthBar{int(p), h.x})
				}
				if b, points := pic.synthRead(hits, float64(row), p, &tried); points > most {
					best, most = b, points
				}
				if most == 2*synthTanks {
					return best, true
				}
			}
		}
	}
	return best, most > 0
}

// synthRead reads the tanks between grey bars. points is 0 if there
// are no tanks, and 20 if every tank and lid is clear.
func (pic ColorPicture) synthRead(bars []synthBar, row, size float64, tried *[]synthBoard) (best synthBoard, points int) {
	for shift := -2; shift <= max(0, bars[len(bars)-1].n-synthTanks+2); shift++ {
		left, p, ok := synthFit(bars, shift, size)
		if !ok || left < -0.1*p || left+synthTanks*p > float64(pic.W)+0.1*p {
			continue
		}
		if synthTried(*tried, left, row, p) || pic.synthPlain(left, row, p) < 7 {
			continue
		}
		y, level := pic.synthLevel(left, row, p)
		if !level {
			*tried = append(*tried, synthBoard{x: left, y: row, p: p})
			continue
		}
		*tried = append(*tried, synthBoard{}) // counts, but may be looked at again
		b := synthBoard{x: left, y: y, p: p}
		good, targets, ends := 0, 0, 0
		for i := range synthTanks {
			now, target, both := pic.synthTank(left+float64(i)*p, y, p)
			b.now[i], b.target[i] = now, target
			if both {
				good++
				if i == 0 || i == synthTanks-1 {
					ends++
				}
			}
			if target != synthUnknown {
				targets++
			}
		}
		// Exactly ten: more tanks to a side mean that the start is wrong.
		before := pic.synthMore(left-p, y, p)
		after := pic.synthMore(left+synthTanks*p, y, p)
		if good >= 8 && targets >= 8 && ends == 2 && !before && !after {
			if lids := pic.synthLids(&b); lids >= 8 && good+lids > points {
				best, points = b, good+lids
			}
		}
	}
	return best, points
}

// synthMore tells if there is one more tank, with a frame, at this place.
func (pic ColorPicture) synthMore(x, y, p float64) bool {
	if x < -0.1*p || x+1.1*p > float64(pic.W) {
		return false
	}
	for _, at := range [6][2]float64{{0.3, 0.115}, {0.7, 0.115}, {0.2, 0.965}, {0.8, 0.965}, {0.03, 0.5}, {0.97, 0.5}} {
		if !synthFrame(pic.synthAt(x+at[0]*p, y+at[1]*p)) {
			return false
		}
	}
	_, _, both := pic.synthTank(x, y, p)
	return both
}

// synthTried tells if this place was looked at already, from a row of the picture just above.
func synthTried(tried []synthBoard, left, row, p float64) bool {
	for i := len(tried) - 1; i >= 0; i-- {
		if o := tried[i]; row-o.y < 0.5*p && math.Abs(o.x-left) < 0.05*p && math.Abs(o.p-p) < 0.01*p {
			return true
		}
	}
	return false
}

// synthPlain counts the tanks that have one colour in this row of the picture.
func (pic ColorPicture) synthPlain(left, row, p float64) (plain int) {
	for i := range synthTanks {
		at, same := left+float64(i)*p, 0
		c := synthHue(pic.synthAt(at+0.5*p, row))
		if c == synthUnknown {
			continue
		}
		for _, d := range [4]float64{0.2, 0.35, 0.65, 0.8} {
			if synthHue(pic.synthAt(at+d*p, row)) == c {
				same++
			}
		}
		if same >= 3 {
			plain++
		}
	}
	return plain
}

// SynthReader gives a steady view of a chemsynth.
type SynthReader struct {
	solver *synthSolver
	board  synthBoard // the reading that is shown
	next   synthBoard // a new reading that waits for confirmation
	wait   bool
	plan   []synthMove
	lack   uint8 // tools that the game says are missing
	view   SurgeryView
	mark   Spot
	tank   int
	good   time.Time
}

func NewSynthReader() *SynthReader { return &SynthReader{} }

const synthGone = 2500 * time.Millisecond

// Read looks at one picture. again asks for a second look at once.
func (r *SynthReader) Read(raw string, words []Word, pic ColorPicture, now time.Time) (view SurgeryView, mark Spot, ok, again bool) {
	r.tools(raw)
	b, found := synthFind(pic)
	return r.readBoard(b, found, now)
}

// readBoard goes on from a reading of the tanks.
func (r *SynthReader) readBoard(b synthBoard, found bool, now time.Time) (view SurgeryView, mark Spot, ok, again bool) {
	if found && r.view.Found {
		// The targets stay the same during a synthesis: one that is hidden is known from before.
		same := 0
		for i, t := range b.target {
			if t == r.board.target[i] {
				same++
			}
		}
		for i, t := range b.target {
			if t == synthUnknown && same >= 7 {
				b.target[i] = r.board.target[i]
			}
		}
	}
	if found && (slices.Contains(b.now[:], synthUnknown) || slices.Contains(b.target[:], synthUnknown)) {
		found = false
	}
	if !found {
		r.wait = false
		if r.view.Found && now.Sub(r.good) < synthGone {
			return r.view, r.mark, r.mark != Spot{}, false
		}
		*r = SynthReader{lack: r.lack}
		return r.view, mark, false, false
	}
	if !r.view.Found || b.now != r.board.now || b.target != r.board.target {
		if !r.wait || b.now != r.next.now || b.target != r.next.target {
			r.next, r.wait = b, true
			if r.view.Found && now.Sub(r.good) >= synthGone { // nothing but changing readings
				r.view, r.mark = SurgeryView{}, Spot{}
			}
			return r.view, r.mark, r.mark != Spot{}, true
		}
		r.advise(b)
	}
	r.board, r.wait, r.good = b, false, now
	r.mark = Spot{}
	if r.tank >= 0 {
		r.mark = b.spot(r.tank)
	}
	return r.view, r.mark, r.mark != Spot{}, false
}

// tools remembers which tools are missing: the window that starts a synthesis lists them.
func (r *SynthReader) tools(raw string) {
	flat := letters(raw)
	if !strings.Contains(flat, "areyousureyouwanttospend") {
		return
	}
	lack := uint8(0)
	if _, list, ok := strings.Cut(flat, "youarelacking"); ok {
		list, _, _ = strings.Cut(list, "werecommend")
		for i, name := range synthNames {
			if strings.Contains(list, strings.ToLower(name)) {
				lack |= 1 << i
			}
		}
	}
	if lack != r.lack {
		r.lack, r.solver, r.plan = lack, nil, nil
	}
}

// advise makes the view for a new row. The plan stays while the player follows it.
func (r *SynthReader) advise(b synthBoard) {
	if r.solver == nil || r.solver.target != b.target || r.solver.lack != r.lack {
		r.solver, r.plan = newSynthSolver(b.target, r.lack), nil
	}
	follows := false
	if len(r.plan) > 0 && r.board.target == b.target {
		at := r.board.now
		for i, m := range r.plan { // also if a step was too fast to be seen
			at, _ = synthUse(at, m)
			if at == b.now {
				r.plan, follows = r.plan[i+1:], true
				break
			}
		}
	}
	if !follows {
		r.plan = r.solver.solve(b.now)
	}
	right := 0
	for i := range b.now {
		if b.now[i] == b.target[i] {
			right++
		}
	}
	r.view = SurgeryView{Found: true, Label: "USE THIS TOOL", Facts: fmt.Sprintf("%d of 10 tanks are right.", right)}
	r.tank = -1
	if right == synthTanks {
		r.view.Label = "CHEMSYNTH"
		r.view.Advice = Advice{Tool: "All done", Why: "Every tank has the right colour."}
		return
	}
	var m synthMove
	left := ""
	switch {
	case len(r.plan) > 0:
		m = r.plan[0]
		left = fmt.Sprintf(" %d steps left.", len(r.plan))
		if len(r.plan) == 1 {
			left = " Last step."
		}
	default:
		var ok bool
		if m, ok = synthRenew(b.now, b.target, r.lack); ok {
			break
		}
		r.view.Label = "CHEMSYNTH"
		r.view.Advice = Advice{Tool: "No way found", Why: "The tools you have may not be enough. Get the missing tools."}
		return
	}
	r.tank = m.tank
	r.view.Advice = Advice{Tool: synthNames[m.tool],
		Why: fmt.Sprintf("On tank %d when its lid lights up. %s%s", m.tank+1, synthEffect(b.now, m), left)}
}

func synthEffect(s synthRow, m synthMove) string {
	switch m.tool {
	case synthCatalyst:
		from, to := synthColors[s[m.tank]], synthColors[(s[m.tank]+1)%5]
		if a, b := synthRun(s, m.tank); a != b {
			return fmt.Sprintf("Turns %s tanks %d to %d %s.", from, a+1, b+1, to)
		}
		return fmt.Sprintf("Turns %s into %s.", from, to)
	case synthStirrer:
		return fmt.Sprintf("Swaps tanks %d and %d.", m.tank, m.tank+2)
	case synthReplicator:
		return "Copies it to the right."
	case synthCentrifuge:
		return "Mirrors the tanks around it."
	}
	return "Removes it, the rest moves left. The new one is random."
}
