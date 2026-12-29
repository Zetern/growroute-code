package core

import (
	"encoding/json"
	"net/http"
	"time"
)

// Screen is one look at the game.
type Screen struct {
	Text  string
	Words []Word
	Pic   Picture
	RGB   func(x, y int) (r, g, b uint8)
	Now   time.Time
}

// Helper reads the screen and says what to do next. mark is the place of it, if ok. again asks for another look
// at once.
type Helper interface {
	Look(s Screen) (view SurgeryView, mark Spot, ok, again bool)
}

// Look makes the fight reader a Helper.
func (r *FightReader) Look(s Screen) (SurgeryView, Spot, bool, bool) {
	return r.Read(s.Text, s.Words, s.Pic, s.Now)
}

// Look makes the trade reader a Helper.
func (r *TradeReader) Look(s Screen) (SurgeryView, Spot, bool, bool) {
	return r.Read(s.Text, s.Words, s.Pic, s.Now)
}

// Look makes the shop reader a Helper.
func (r *ShopReader) Look(s Screen) (SurgeryView, Spot, bool, bool) {
	return r.Read(s.Text, s.Words, s.Pic, s.Now)
}

// Look makes the chemsynth reader a Helper.
func (r *SynthReader) Look(s Screen) (SurgeryView, Spot, bool, bool) {
	return r.Read(s.Text, s.Words, ColorPicture{W: s.Pic.W, H: s.Pic.H, RGB: s.RGB}, s.Now)
}

// handleCooking lists the oven recipes.
func (a *App) handleCooking(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"recipes": CookRecipes()})
}

// newHelper makes the helper with this name, nil if there is none.
func (a *App) newHelper(id string) Helper {
	switch id {
	case "surgery":
		return &surgeryHelper{}
	case "villains":
		return &FightReader{}
	case "trade":
		return NewTradeReader(a.st.Load)
	case "shop":
		return NewShopReader(a.st.Load)
	case "cook":
		return NewCookReader()
	case "star":
		return NewStarReader()
	case "synth":
		return NewSynthReader()
	}
	return nil
}

// handleHelper reports on one of the helpers, and switches it on or off with POST.
func (a *App) handleHelper(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	h, tool := a.newHelper(id), a.cfg.Surgery
	if h == nil {
		fail(w, 404, "there is no such help")
		return
	}
	if tool == nil {
		fail(w, 501, "this help only works on Windows")
		return
	}
	if r.Method == http.MethodPost {
		var body struct {
			On     bool   `json:"on"`
			Corner string `json:"corner"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || (body.Corner != "" && !SurgeryCorner(body.Corner)) {
			fail(w, 400, "the setting could not be read")
			return
		}
		if !body.On {
			h = nil
		}
		if err := tool.SetHelp(id, h, body.Corner); err != nil {
			fail(w, 500, "the help could not start: "+err.Error())
			return
		}
	}
	_, game, corner, _ := tool.State()
	on, view := tool.Help(id)
	writeJSON(w, 200, map[string]any{"on": on, "game": game, "corner": corner, "view": view})
}
