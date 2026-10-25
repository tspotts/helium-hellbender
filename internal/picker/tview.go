package picker

import (
	"errors"
	"time"

	"github.com/gdamore/tcell/v2"
)

// runTview drives m on screen with tview. A nil screen means the real terminal.
func runTview(m Model, screen tcell.Screen, blink time.Duration) (Action, error) {
	return Action{Kind: ActionCancel}, errors.New("not implemented")
}
