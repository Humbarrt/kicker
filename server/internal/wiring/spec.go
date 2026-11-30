package wiring

import "github.com/Humbarrt/kicker/server/internal/release"

// Boards and Components are the generic firmware's tables, from firmware/boards.json and
// firmware/components.json (spec_gen.go). A release carries its own copy (release.json boards and
// components); these are for the virtual generic module and builds without a release.
var (
	Boards     map[string]release.Board
	Components []release.Component
)

func init() {
	var err error
	Boards, Components, err = Sources{Boards: []byte(boardsJSON), Components: []byte(componentsJSON)}.Parse()
	if err != nil {
		panic("wiring: generated tables: " + err.Error())
	}
}
