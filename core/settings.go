package core

import (
	"errors"
	"math"
)

// Settings are the user's choices.
type Settings struct {
	BlocksPerSeed float64 `json:"blocks_per_seed"`
	MinSavingPct  float64 `json:"min_saving_pct"`
	MinSavingWL   float64 `json:"min_saving_wl"`
	Theme         string  `json:"theme"`
	// Goal is "cheapest", "balanced" or "easiest": how much a player's own work counts.
	Goal string `json:"goal"`
	// AutoJoin types a world's name into the game. The game's rules forbid macros, so it is off unless the
	// user chooses it.
	AutoJoin bool `json:"auto_join"`
	// NoAuto stops the helpers from noticing by themselves. Ask lists the helpers that ask before they help;
	// the others help at once.
	NoAuto bool     `json:"no_auto"`
	Ask    []string `json:"ask"`
	// NoSound stops the beep at each new step. BigBox makes the box over the game larger.
	NoSound bool `json:"no_sound"`
	BigBox  bool `json:"big_box"`
	// Phone is the ntfy channel that alerts go to; "" sends nothing.
	Phone string `json:"phone"`
}

func defaultSettings() Settings {
	return Settings{BlocksPerSeed: 4, MinSavingPct: 15, MinSavingWL: 1, Theme: "dark", Goal: "balanced"}
}

// workRate is what one unit of work counts as, in WL. A tree is one unit, see stageWork and blockWork.
func (s Settings) workRate() float64 {
	switch s.Goal {
	case "cheapest":
		return 0
	case "easiest":
		return 0.25
	}
	return 0.05
}

func (s Settings) check() error {
	between := func(v, lo, hi float64) bool { return !math.IsNaN(v) && v >= lo && v <= hi }
	switch {
	case !between(s.BlocksPerSeed, 1, 50):
		return errors.New("blocks per seed must be between 1 and 50")
	case !between(s.MinSavingPct, 0, 100):
		return errors.New("the minimum saving must be between 0 and 100 percent")
	case !between(s.MinSavingWL, 0, 1e6):
		return errors.New("the minimum saving must be between 0 and 1,000,000 WL")
	case s.Goal != "cheapest" && s.Goal != "balanced" && s.Goal != "easiest":
		return errors.New("the goal must be cheapest, balanced or easiest")
	case s.Theme != "dark" && s.Theme != "light":
		return errors.New("the theme must be dark or light")
	case len(s.Ask) > len(AutoKinds):
		return errors.New("too many helpers")
	case s.Phone != "" && !rePhone.MatchString(s.Phone):
		return errors.New("the phone channel name must be 12 to 64 letters, digits, - or _")
	}
	return nil
}
