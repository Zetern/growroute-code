package core

import (
	"net/http"
	"slices"
)

// Noticing: while GrowRoute is open, every helper looks at the game. When one sees its screen it helps at once,
// or first asks in the box over the game if the player chose "Ask first" for it.

// AutoHelper is one helper that looks by itself.
type AutoHelper struct {
	ID, Name string
	H        Helper
	Always   bool
}

// AutoKinds are the helpers that can notice by themselves, in the order they are listed.
var AutoKinds = [][2]string{
	{"surgery", "Surgery"}, {"villains", "Villain fight"}, {"trade", "Trade"}, {"shop", "Vending machine"},
	{"synth", "Chemsynth"}, {"star", "Startopia"}, {"cook", "Cooking"},
}

// surgeryHelper makes the surgery reader a Helper, for noticing.
type surgeryHelper struct{ r SurgeryReader }

func (h *surgeryHelper) Look(s Screen) (SurgeryView, Spot, bool, bool) {
	tray := Tray(s.Words)
	v, again := h.r.Read(s.Text, tray, s.Now)
	p, ok := tray[v.Advice.Tool]
	return v, p, ok && v.Found, again
}

// applyAuto starts or stops the noticing to match the settings.
func (a *App) applyAuto() {
	tool := a.cfg.Surgery
	if tool == nil {
		return
	}
	set := a.currentSettings()
	var list []AutoHelper
	if !set.NoAuto {
		for _, k := range AutoKinds {
			list = append(list, AutoHelper{ID: k[0], Name: k[1], H: a.newHelper(k[0]), Always: !slices.Contains(set.Ask, k[0])})
		}
	}
	_ = tool.SetAuto(list, a.autoAnswer)
	tool.SetStyle(!set.NoSound, set.BigBox)
}

// autoAnswer keeps an "Always" given over the game.
func (a *App) autoAnswer(id, choice string) {
	if choice != "always" {
		return
	}
	a.mu.Lock()
	if !slices.Contains(a.settings.Ask, id) {
		a.mu.Unlock()
		return
	}
	a.settings.Ask = slices.DeleteFunc(slices.Clone(a.settings.Ask), func(x string) bool { return x == id })
	set := a.settings
	a.mu.Unlock()
	a.save("settings.json", set)
}

// handleAuto tells what the noticing does now.
func (a *App) handleAuto(w http.ResponseWriter, r *http.Request) {
	set := a.currentSettings()
	out := map[string]any{"on": !set.NoAuto, "ask": set.Ask, "sound": !set.NoSound, "big": set.BigBox, "kinds": AutoKinds}
	if tool := a.cfg.Surgery; tool != nil {
		_, game, _, _ := tool.State()
		out["game"], out["states"] = game, tool.AutoState()
	}
	writeJSON(w, 200, out)
}
