//go:build race

package tui

const raceSlowdown = 10 // the race detector makes JSON decode ~15x slower
