package core

import (
	"math/rand/v2"
	"testing"
	"time"
)

func synthParse(s string) (r synthRow) {
	for i, c := range s {
		for k, n := range "RYGBP" {
			if c == n {
				r[i] = uint8(k)
			}
		}
	}
	return r
}

func TestSynthTools(t *testing.T) {
	for _, c := range []struct {
		tool     synthTool
		tank     int
		from, to string
	}{
		{synthCatalyst, 1, "PRRRBBYBGR", "PYYYBBYBGR"},
		{synthCatalyst, 9, "PRRRBBYBGP", "PRRRBBYBGR"},
		{synthStirrer, 1, "GYRYBYRRGP", "RYGYBYRRGP"},
		{synthReplicator, 0, "RBGYPRBGYP", "RRBGYPRBGY"},
		{synthCentrifuge, 4, "RYGYBYRRGP", "GRRYBYGYRP"}, // seen in a video
		{synthCentrifuge, 2, "RGPPBRYPGR", "BPPGRRYPGR"}, // seen in a video
	} {
		if got, ok := synthUse(synthParse(c.from), synthMove{c.tool, c.tank}); !ok || got != synthParse(c.to) {
			t.Errorf("%s on %d: %v", synthNames[c.tool], c.tank+1, got)
		}
	}
	for _, m := range []synthMove{{synthStirrer, 0}, {synthStirrer, 9}, {synthReplicator, 9}, {synthCentrifuge, 0}, {synthCentrifuge, 9}} {
		if _, ok := synthUse(synthParse("RBGYPRBGYP"), m); ok {
			t.Errorf("%v should do nothing", m)
		}
	}
	got, _ := synthUse(synthParse("RBGYPRBGYP"), synthMove{synthSolvent, 1})
	want := synthParse("RGYPRBGYPR")
	want[9] = synthUnknown
	if got != want {
		t.Errorf("solvent: %v", got)
	}
}

func synthRandom(rnd *rand.Rand) (r synthRow) {
	for i := range r {
		r[i] = uint8(rnd.IntN(5))
	}
	return r
}

func TestSynthSolver(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 2))
	for _, lack := range []uint8{0, 1 << synthCentrifuge, 0b1110} {
		var worst, build time.Duration
		sum, most, none := 0, 0, 0
		const n = 60
		for range n {
			from, target := synthRandom(rnd), synthRandom(rnd)
			t0 := time.Now()
			v := newSynthSolver(target, lack)
			t1 := time.Now()
			way := v.solve(from)
			build, worst = max(build, t1.Sub(t0)), max(worst, time.Since(t1))
			if way == nil && from != target {
				none++
				continue
			}
			for _, m := range way {
				if lack>>m.tool&1 != 0 {
					t.Fatal("uses a missing tool")
				}
				from, _ = synthUse(from, m)
			}
			if from != target {
				t.Fatalf("wrong way %v", way)
			}
			sum, most = sum+len(way), max(most, len(way))
		}
		t.Logf("lack %b: mean %.1f most %d, not solved %d, build %v, solve %v", lack, float64(sum)/float64(n-none), most, none, build, worst)
		if lack != 0b1110 && none > 0 {
			t.Errorf("lack %b: %d boards not solved", lack, none)
		}
	}
}

type synthCanvas struct {
	w, h int
	pix  [][3]uint8
}

func (c *synthCanvas) fill(x, y, w, h float64, col [3]uint8) {
	for j := max(0, int(y)); j < min(c.h, int(y+h)); j++ {
		for i := max(0, int(x)); i < min(c.w, int(x+w)); i++ {
			c.pix[j*c.w+i] = col
		}
	}
}

func (c *synthCanvas) picture() ColorPicture {
	return ColorPicture{c.w, c.h, func(x, y int) (uint8, uint8, uint8) { p := c.pix[y*c.w+x]; return p[0], p[1], p[2] }}
}

var (
	synthDim    = [5][3]uint8{{160, 76, 89}, {160, 178, 80}, {80, 220, 90}, {20, 136, 200}, {190, 145, 225}}
	synthBright = [5][3]uint8{{215, 45, 50}, {235, 190, 20}, {80, 235, 40}, {5, 115, 200}, {245, 120, 245}}
)

func synthPaint(now, target synthRow, x, y, p float64) *synthCanvas {
	c := &synthCanvas{1920, 1080, make([][3]uint8, 1920*1080)}
	c.fill(0, 0, 1920, 1080, [3]uint8{106, 226, 240})
	c.fill(0, y+p, 1920, 300, [3]uint8{90, 60, 40})
	for i := range now {
		l := x + float64(i)*p
		c.fill(l, y, p, p, [3]uint8{180, 188, 196})
		c.fill(l+0.1*p, y+0.04*p, 0.8*p, 0.05*p, [3]uint8{100, 105, 112})
		if i%5 == 1 {
			for k, col := range synthBright {
				c.fill(l+(0.1+0.16*float64(k))*p, y+0.04*p, 0.16*p, 0.05*p, col)
			}
		} else if now[i] == target[i] {
			c.fill(l+0.1*p, y+0.04*p, 0.8*p, 0.05*p, synthBright[2])
		}
		c.fill(l+0.09*p, y+0.15*p, 0.82*p, 0.77*p, synthDim[now[i]])
		c.fill(l+0.33*p, y+0.82*p, 0.34*p, 0.18*p, [3]uint8{180, 188, 196})
		c.fill(l+0.36*p, y+0.86*p, 0.28*p, 0.1*p, synthBright[target[i]])
	}
	return c
}

func TestSynthPicture(t *testing.T) {
	now, target := synthParse("RYGBPPGYRB"), synthParse("YYBBRGPYRG")
	for _, p := range []float64{52, 96, 150.5} {
		pic := synthPaint(now, target, 211, 400, p).picture()
		t0 := time.Now()
		b, ok := synthFind(pic)
		took := time.Since(t0)
		if !ok || b.now != now || b.target != target || b.x < 205 || b.x > 217 || b.y < 390 || b.y > 410 {
			t.Errorf("size %v: %v %+v", p, ok, b)
		}
		t.Log(p, took)
	}
	empty := synthPaint(now, target, 211, 400, 96)
	for i := range 10 {
		empty.fill(211+float64(i)*96+34, 482, 28, 10, [3]uint8{70, 75, 80})
	}
	if _, ok := synthFind(empty.picture()); ok {
		t.Error("found tanks without targets")
	}
}

func TestSynthNoBlocks(t *testing.T) {
	rnd := rand.New(rand.NewPCG(3, 4))
	for k := range 12 {
		c := &synthCanvas{1920, 1080, make([][3]uint8, 1920*1080)}
		p := float64(48 + 12*k)
		for y := 0.0; y < 1080; y += p {
			for x := 0.0; x < 1920; x += p {
				if k%2 == 0 {
					c.fill(x, y, p, p, [3]uint8{180, 185, 190}) // with a frame like a tank
					c.fill(x+0.08*p, y+0.1*p, 0.84*p, 0.8*p, synthDim[rnd.IntN(5)])
				} else {
					c.fill(x, y, p, p, [3]uint8{uint8(rnd.IntN(256)), uint8(rnd.IntN(256)), uint8(rnd.IntN(256))})
				}
			}
		}
		t0 := time.Now()
		if _, ok := synthFind(c.picture()); ok {
			t.Errorf("found tanks in blocks of %v", p)
		}
		if took := time.Since(t0); took > 300*time.Millisecond {
			t.Errorf("blocks of %v took %v", p, took)
		}
	}
}

func TestSynthSteady(t *testing.T) {
	r := NewSynthReader()
	now, target := synthParse("RYGBPPGYRB"), synthParse("YYBBRGPYRG")
	clock := time.Unix(0, 0)
	look := func(pic ColorPicture) (SurgeryView, Spot, bool, bool) {
		clock = clock.Add(400 * time.Millisecond)
		return r.Read("", nil, pic, clock)
	}
	blank := (&synthCanvas{1920, 1080, make([][3]uint8, 1920*1080)}).picture()
	if v, _, _, again := look(synthPaint(now, target, 211, 400, 96).picture()); v.Found || !again {
		t.Fatal("one look must not be enough")
	}
	steps, last := 0, 99
	for steps = 0; now != target; steps++ {
		if steps > 20 {
			t.Fatal("does not end")
		}
		good := synthPaint(now, target, 211, 400, 96).picture()
		look(good)
		view, mark, ok, _ := look(good)
		if !view.Found || !ok || len(view.Advice.Why) > 95 || len(view.Advice.Tool) > 22 {
			t.Fatalf("view %+v %v", view, ok)
		}
		if i := int((mark.X + mark.W/2 - 211) / 96); i != r.plan[0].tank {
			t.Fatalf("mark on %d", i+1)
		}
		if len(r.plan) >= last {
			t.Fatal("the plan jumped")
		}
		last = len(r.plan)
		for k := range 24 { // noise: a wrong tank for one look, or nothing at all
			pic := good
			switch k % 4 {
			case 1:
				bad := now
				bad[k%10] = (bad[k%10] + 1) % 5
				pic = synthPaint(bad, target, 211, 400, 96).picture()
			case 3:
				pic = blank
			}
			if v, _, ok, _ := look(pic); v != view || !ok {
				t.Fatalf("look %d changed the view: %+v", k, v)
			}
		}
		now, _ = synthUse(now, r.plan[0])
	}
	if steps < 4 {
		t.Fatalf("only %d steps", steps)
	}
	for range 8 {
		look(blank)
	}
	if v, _, ok, again := look(blank); v.Found || ok || again {
		t.Fatal("the view must go away")
	}
}

// With two tools or one there is chance in it, but it must come to an end.
func TestSynthRenew(t *testing.T) {
	rnd := rand.New(rand.NewPCG(5, 6))
	for _, lack := range []uint8{0b1110, 0b1111} {
		sum := 0
		for range 200 {
			now, target := synthRandom(rnd), synthRandom(rnd)
			for now != target {
				m, ok := synthRenew(now, target, lack)
				if sum++; !ok || sum > 200*200 {
					t.Fatalf("lack %b does not end", lack)
				}
				if now, _ = synthUse(now, m); now[9] == synthUnknown {
					now[9] = uint8(rnd.IntN(5))
				}
			}
		}
		t.Logf("lack %b: mean %d", lack, sum/200)
	}
}

func TestSynthMissingTools(t *testing.T) {
	r := NewSynthReader()
	r.tools("You are lacking: Chemsynth Centrifuge, Chemsynth Stirrer - we recommend a full set. Are you sure you want to spend 5 of each Chemical")
	if r.lack != 1<<synthCentrifuge|1<<synthStirrer {
		t.Errorf("lack %b", r.lack)
	}
	r.tools("Are you sure you want to spend 5 of each Chemical to begin")
	if r.lack != 0 {
		t.Errorf("lack %b", r.lack)
	}
}
