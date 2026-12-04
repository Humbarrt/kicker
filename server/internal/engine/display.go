package engine

import "time"

// What the side displays show (spec 02 §10, spec 12 §3.1). The engine says what each side sees in
// terms of its own state – player ids, scores, a clock – and the displays service turns that into
// display@1 commands (names, colors, pictures, texts).

// The display phases (display@1 state ph).
const (
	DisplayIdle     = "idle"
	DisplayPregame  = "pregame"
	DisplayPlaying  = "playing"
	DisplayPaused   = "paused"
	DisplayFinished = "finished"
)

// The message keys a display shows (display@1 txt keys, spec 01 §10).
const (
	MsgWaiting     = "waiting"
	MsgKickoffIn   = "kickoff_in"
	MsgReturnBall  = "return_ball"
	MsgUnknownCoin = "unknown_coin"
	MsgGoldenGoal  = "golden_goal"
	MsgPaused      = "paused"
	MsgWinner      = "winner"
	MsgDraw        = "draw"
)

// msgRank orders the messages when several apply: the first one is shown (spec 12 §3.1).
var msgRank = map[string]int{MsgUnknownCoin: 1, MsgReturnBall: 2, MsgGoldenGoal: 3, MsgPaused: 4,
	MsgKickoffIn: 5, MsgWinner: 6, MsgDraw: 6, MsgWaiting: 7}

// DisplayView is what one side's displays show.
type DisplayView struct {
	Phase   string
	Score   [2]int // [this side, the other side]
	Players []DisplayPlayer
	Clock   *DisplayClock // nil = no clock
	Msg     string        // a message key, "" = none
}

// DisplayPlayer is a player of the side: PlayerID 0 is an unknown coin.
type DisplayPlayer struct {
	PlayerID int64
	CoinUID  string
}

// DisplayClock is a countdown: the game clock (with a time limit) or the kickoff countdown. While
// it runs, it ends at EndsAt; while stopped, Left is what's left. Absolute times keep the view the
// same between two changes, so it is only sent when something changed.
type DisplayClock struct {
	Running bool
	EndsAt  time.Time
	Left    time.Duration
}

// LeftAt is the time left at now.
func (c DisplayClock) LeftAt(now time.Time) time.Duration {
	if !c.Running {
		return c.Left
	}
	return max(0, c.EndsAt.Sub(now))
}

// Equal reports whether two views show the same.
func (v DisplayView) Equal(o DisplayView) bool {
	if v.Phase != o.Phase || v.Score != o.Score || v.Msg != o.Msg || len(v.Players) != len(o.Players) {
		return false
	}
	for i := range v.Players {
		if v.Players[i] != o.Players[i] {
			return false
		}
	}
	if (v.Clock == nil) != (o.Clock == nil) {
		return false
	}
	return v.Clock == nil || (v.Clock.Running == o.Clock.Running && v.Clock.EndsAt.Equal(o.Clock.EndsAt) && v.Clock.Left == o.Clock.Left)
}

// Display returns what the displays of a side show; ok is false while the table sleeps (the
// displays are off).
func (s State) Display(side Side, now time.Time) (v DisplayView, ok bool) {
	var msgs []string
	g := s.Game
	switch {
	case s.Phase == PhaseSleeping:
		return DisplayView{}, false
	case s.Phase == PhaseIdle:
		v.Phase = DisplayIdle
		v.Players = s.registered(side)
		msgs = append(msgs, MsgWaiting)
	case s.Phase == PhasePregame:
		v.Phase = DisplayPregame
		v.Players = s.registered(side)
		if !s.KickoffAt.IsZero() {
			v.Clock = &DisplayClock{Running: true, EndsAt: s.KickoffAt}
			msgs = append(msgs, MsgKickoffIn)
		} else {
			msgs = append(msgs, MsgWaiting)
		}
	case g != nil && s.Phase == PhaseFinished:
		v.Phase = DisplayFinished
		v.Score = [2]int{g.Score(side), g.Score(side.Other())}
		v.Players = rosterOf(g, side)
		switch g.Winner {
		case "":
			msgs = append(msgs, MsgDraw)
		case side:
			msgs = append(msgs, MsgWinner)
		}
	case g != nil: // playing
		v.Phase = DisplayPlaying
		if g.Status == StatusPaused {
			v.Phase = DisplayPaused
			msgs = append(msgs, MsgPaused)
		}
		v.Score = [2]int{g.Score(side), g.Score(side.Other())}
		v.Players = rosterOf(g, side)
		if g.Rules.TimeLimit > 0 && !g.ClockExpired {
			c := &DisplayClock{Running: g.ClockRunning()}
			if c.Running {
				c.EndsAt = g.runningSince.Add(g.Rules.TimeLimit - g.played)
			} else {
				c.Left = max(0, g.Rules.TimeLimit-g.PlayTime(now))
			}
			v.Clock = c
		}
		if g.GoldenGoal {
			msgs = append(msgs, MsgGoldenGoal)
		}
	default:
		return DisplayView{}, false
	}
	if s.unknownCoin(side) {
		msgs = append(msgs, MsgUnknownCoin)
	}
	for _, m := range msgs {
		if v.Msg == "" || msgRank[m] < msgRank[v.Msg] {
			v.Msg = m
		}
	}
	return v, true
}

// registered are the side's registered players, by slot; stale ones are leaving and not shown.
func (s State) registered(side Side) []DisplayPlayer {
	out := []DisplayPlayer{}
	for _, r := range s.Regs {
		if r.Side == side && !r.Stale() {
			out = append(out, DisplayPlayer{PlayerID: r.PlayerID, CoinUID: r.CoinUID})
		}
	}
	return out
}

func rosterOf(g *Game, side Side) []DisplayPlayer {
	out := []DisplayPlayer{}
	for _, seat := range g.Roster.Side(side) {
		if seat.Taken() {
			out = append(out, DisplayPlayer{PlayerID: seat.PlayerID, CoinUID: seat.CoinUID})
		}
	}
	return out
}

// unknownCoin: an unknown coin is registered on the side, or inside its acceptor (spec 02 §4).
func (s State) unknownCoin(side Side) bool {
	for _, r := range s.Regs {
		if r.Side == side && r.PlayerID == 0 && r.CoinUID != "" && !r.Stale() {
			return true
		}
	}
	for _, c := range s.Acceptors[side] {
		if c.PlayerID == 0 {
			return true
		}
	}
	return false
}

// --- animations -------------------------------------------------------------------------------

// The animations of display@1 (spec 01 §10).
const (
	AnimGoalFor     = "goal_for"
	AnimGoalAgainst = "goal_against"
	AnimGoldenGoal  = "golden_goal"
	AnimWin         = "win"
	AnimLose        = "lose"
	AnimDraw        = "draw"
	AnimShutoutWin  = "shutout_win"
	AnimShutoutLose = "shutout_lose"
	AnimKickoff     = "kickoff"
	AnimSleep       = "sleep" // played by the displays themselves; the server only sends which variant
	AnimWake        = "wake"
	AnimComeback    = "comeback" // a goal that levels after being ComebackFrom goals behind
)

// ComebackFrom is how far behind a side must have been for its levelling goal to be a comeback.
const ComebackFrom = 2

// Animate plays an animation on a side's displays. A display that lacks a shutout animation
// plays win/lose instead (the displays service decides, it knows what each display has).
type Animate struct {
	Side Side
	Name string
	// Pick makes the displays of both sides play the same variant of an animation they both play
	// (kickoff, draw, golden goal): the same number for one event (spec 12 §4.3), from its seq.
	Pick uint32
}

func (Animate) isEffect() {}

// animations are the animations for events of the game on the table (spec 12 §3.1): a goal
// from a sensor, the end of a game, golden goal and kickoff. Live corrections (+1 by a member)
// and edits don't animate; a goal that ends the game plays the end, not the goal.
func animations(g *Game, events []Event) []Effect {
	var out []Effect
	var pick uint32
	both := func(name string) {
		out = append(out, Animate{Side: Home, Name: name, Pick: pick}, Animate{Side: Away, Name: name, Pick: pick})
	}
	var goal *Event
	for i, e := range events {
		pick = uint32(e.Seq) + 1 // never 0 (= the display picks)
		switch e.Type {
		case EvGameStarted:
			both(AnimKickoff)
		case EvGoal:
			if e.Source == SourceSensor {
				goal = &events[i]
			}
		case EvGoldenGoal:
			both(AnimGoldenGoal)
		case EvFinished:
			goal = nil
			switch w := e.Side; {
			case w == "":
				both(AnimDraw)
			case g.Score(w.Other()) == 0:
				out = append(out, Animate{Side: w, Name: AnimShutoutWin}, Animate{Side: w.Other(), Name: AnimShutoutLose})
			default:
				out = append(out, Animate{Side: w, Name: AnimWin}, Animate{Side: w.Other(), Name: AnimLose})
			}
		}
	}
	if goal != nil {
		name := AnimGoalFor
		if comeback(g, goal.Side) {
			name = AnimComeback
		}
		out = append(out, Animate{Side: goal.Side, Name: name}, Animate{Side: goal.Side.Other(), Name: AnimGoalAgainst})
	}
	return out
}

// comeback tells whether side s just levelled the game after being ComebackFrom or more behind.
func comeback(g *Game, s Side) bool {
	if g.Score(s) != g.Score(s.Other()) {
		return false
	}
	diff, worst := 0, 0 // s's goals minus the other side's, as the game went
	for _, gl := range g.Goals {
		if gl.Voided {
			continue
		}
		if gl.Side == s {
			diff++
		} else {
			diff--
		}
		worst = min(worst, diff)
	}
	return -worst >= ComebackFrom
}
