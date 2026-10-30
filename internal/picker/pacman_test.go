package picker

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/tspotts/helium-hellbender/internal/settings"
)

// A step of the chase is two phases (160ms). With every cell of a ten-cell name
// matched, a pass is 20 steps: the ghost crosses in 10, Pac-Man enters 5 steps
// behind it, and the wakes take 5 more to cool.
const (
	chaseStepPhases = 2
	pacmanPass      = 20
	pacmanName      = "abcdefghij"

	redGhost  = "38;2;255;77;77m"
	yellowPac = "38;2;255;216;102m"
	steelText = "38;2;79;169;245m"
)

func allMatched(s string) []bool {
	marks := make([]bool, len([]rune(s)))
	for i := range marks {
		marks[i] = true
	}
	return marks
}

// pacmanRow is the Host list row for name at the given step of the chase.
func pacmanRow(name string, marks []bool, width, step int) string {
	return shapeRow(name, marks, width).draw(settings.HighlightPacman, step*chaseStepPhases)
}

// glyphAt is the rune offset of glyph in the row's text, or -1.
func glyphAt(row string, glyph rune) int {
	for i, r := range []rune(ansi.Strip(row)) {
		if r == glyph {
			return i
		}
	}
	return -1
}

func TestPacmanGhostEntersAtTheFirstMatchedCellAndMovesOneCellAStep(t *testing.T) {
	marks := allMatched(pacmanName)
	for step := 0; step < 10; step++ {
		if got := glyphAt(pacmanRow(pacmanName, marks, 10, step), 'ᗣ'); got != step {
			t.Errorf("step %d: ghost at %d, want %d", step, got, step)
		}
	}
	if got := glyphAt(pacmanRow(pacmanName, marks, 10, 10), 'ᗣ'); got != -1 {
		t.Errorf("step 10: the ghost is still on the row at %d", got)
	}
}

func TestPacmanFollowsTheGhostFiveStepsLaterOnTheSamePath(t *testing.T) {
	marks := allMatched(pacmanName)
	for step := 0; step < 5; step++ {
		if got := glyphAt(pacmanRow(pacmanName, marks, 10, step), 'ᗧ'); got != -1 {
			t.Errorf("step %d: Pac-Man is on the row at %d before his turn", step, got)
		}
	}
	for step := 5; step < 15; step++ {
		if got := glyphAt(pacmanRow(pacmanName, marks, 10, step), 'ᗧ'); got != step-5 {
			t.Errorf("step %d: Pac-Man at %d, want %d", step, got, step-5)
		}
	}
	if got := glyphAt(pacmanRow(pacmanName, marks, 10, 15), 'ᗧ'); got != -1 {
		t.Errorf("step 15: Pac-Man is still on the row at %d", got)
	}
}

func TestPacmanPassesAlternateDirectionAndHeEntersFacingTheWayHeGoes(t *testing.T) {
	marks := allMatched(pacmanName)
	for step := 0; step < pacmanPass; step++ {
		if glyphAt(pacmanRow(pacmanName, marks, 10, step), 'ᗤ') != -1 {
			t.Fatalf("step %d: Pac-Man faces left on the first pass", step)
		}
	}
	// The second pass runs right to left: the ghost starts on the last cell.
	for k := 0; k < 10; k++ {
		row := pacmanRow(pacmanName, marks, 10, pacmanPass+k)
		if got := glyphAt(row, 'ᗣ'); got != 9-k {
			t.Errorf("second pass, step %d: ghost at %d, want %d", k, got, 9-k)
		}
		if glyphAt(row, 'ᗧ') != -1 {
			t.Errorf("second pass, step %d: Pac-Man faces right", k)
		}
	}
	for k := 5; k < 15; k++ {
		if got := glyphAt(pacmanRow(pacmanName, marks, 10, pacmanPass+k), 'ᗤ'); got != 14-k {
			t.Errorf("second pass, step %d: Pac-Man at %d, want %d", k, got, 14-k)
		}
	}
	// And the third pass runs left to right again.
	if got := glyphAt(pacmanRow(pacmanName, marks, 10, 2*pacmanPass), 'ᗣ'); got != 0 {
		t.Errorf("third pass starts with the ghost at %d, want 0", got)
	}
}

func TestPacmanStaysInsideTheMatchedSpan(t *testing.T) {
	name := "xabcdey"
	marks := []bool{false, true, true, true, true, true, false}
	for step := 0; step < 3*pacmanPass; step++ {
		plain := []rune(ansi.Strip(pacmanRow(name, marks, 7, step)))
		if plain[0] != 'x' || plain[6] != 'y' {
			t.Fatalf("step %d: a glyph covered an unmatched end: %q", step, string(plain))
		}
	}
}

func TestPacmanOnlyWalksTheMatchedCharacters(t *testing.T) {
	// The unmatched "-01." between the two matches is never stepped on, never
	// glowing, and costs no step: the ghost goes from b to p in one.
	name := "web-01.prod"
	marks := []bool{true, true, true, false, false, false, false, true, true, true, true}
	matched := []int{0, 1, 2, 7, 8, 9, 10}
	for step := 0; step < 3*(len(matched)+5+4+1); step++ {
		row := pacmanRow(name, marks, 11, step)
		if !strings.Contains(row, "-01.") {
			t.Fatalf("step %d: the unmatched text was touched: %q", step, row)
		}
	}
	for step, want := range matched {
		if got := glyphAt(pacmanRow(name, marks, 11, step), 'ᗣ'); got != want {
			t.Errorf("step %d: ghost at %d, want %d", step, got, want)
		}
	}
	for step := 5; step < 5+len(matched); step++ {
		if got := glyphAt(pacmanRow(name, marks, 11, step), 'ᗧ'); got != matched[step-5] {
			t.Errorf("step %d: Pac-Man at %d, want %d", step, got, matched[step-5])
		}
	}
}

func TestPacmanWakesAreRedBehindTheGhostAndYellowBehindHimAndCoolToSteel(t *testing.T) {
	marks := allMatched(pacmanName)
	// Step 3: the ghost is on d. The cell it just left is fully red, the cells
	// ahead of it are plain steel.
	row := pacmanRow(pacmanName, marks, 10, 3)
	if !strings.Contains(row, redGhost+"c") {
		t.Errorf("step 3: no red wake just behind the ghost in %q", row)
	}
	if !strings.Contains(row, steelText+"e") {
		t.Errorf("step 3: the cell ahead of the ghost is not steel in %q", row)
	}
	// Four cells behind it the wake has cooled most of the way, but it is
	// neither still red nor yet steel.
	row = pacmanRow(pacmanName, marks, 10, 4)
	if strings.Contains(row, redGhost+"a") || strings.Contains(row, steelText+"a") {
		t.Errorf("step 4: the end of the wake is not mid-cooling in %q", row)
	}
	// Step 6: Pac-Man is on b, and the cell he just left is fully yellow.
	row = pacmanRow(pacmanName, marks, 10, 6)
	if !strings.Contains(row, yellowPac+"a") {
		t.Errorf("step 6: no yellow wake just behind Pac-Man in %q", row)
	}
}

func TestPacmanLeavesNothingBehindOnceThePassIsOver(t *testing.T) {
	marks := allMatched(pacmanName)
	row := pacmanRow(pacmanName, marks, 10, pacmanPass-1)
	if ansi.Strip(row) != pacmanName {
		t.Errorf("a glyph is still on the row: %q", ansi.Strip(row))
	}
	if n := strings.Count(row, steelText); n != 10 {
		t.Errorf("steel cells = %d in %q, want all 10", n, row)
	}
}

func TestPacmanIsAbsentWithoutAMatchAndWorksOnASingleCellMatch(t *testing.T) {
	for step := 0; step < pacmanPass; step++ {
		if got := pacmanRow("abc", []bool{false, false, false}, 3, step); strings.Contains(got, "\x1b[") {
			t.Fatalf("step %d: no match drew styling: %q", step, got)
		}
	}
	marks := []bool{false, true, false}
	if got := glyphAt(pacmanRow("abc", marks, 3, 0), 'ᗣ'); got != 1 {
		t.Errorf("single match: ghost at %d at step 0, want 1", got)
	}
	if got := glyphAt(pacmanRow("abc", marks, 3, 5), 'ᗧ'); got != 1 {
		t.Errorf("single match: Pac-Man at %d at step 5, want 1", got)
	}
}

func TestPacmanKeepsItsClipMarkerAndNeverDrawsOverIt(t *testing.T) {
	marks := allMatched("abcdef")
	for step := 0; step < 3*pacmanPass; step++ {
		got := pacmanRow("abcdef", marks, 4, step)
		if w := ansi.StringWidth(got); w != 4 || !strings.HasSuffix(ansi.Strip(got), "~") {
			t.Fatalf("step %d: got %q", step, ansi.Strip(got))
		}
	}
}

func TestPacmanNeverChangesTheWidthOfARow(t *testing.T) {
	name := "web-prod-01.example.com"
	marks := make([]bool, len([]rune(name)))
	for i := 0; i < 8; i++ {
		marks[i] = true
	}
	want := ansi.StringWidth(name)
	for step := 0; step < 6*pacmanPass; step++ {
		if w := ansi.StringWidth(pacmanRow(name, marks, want, step)); w != want {
			t.Fatalf("step %d: width %d, want %d", step, w, want)
		}
	}
}

func TestPacmanIsAFunctionOfThePhaseAndHoldsStillWithinAStep(t *testing.T) {
	marks := allMatched(pacmanName)
	draw := func(phase int) string {
		return shapeRow(pacmanName, marks, 10).draw(settings.HighlightPacman, phase)
	}
	for phase := 0; phase < 4*pacmanPass; phase += chaseStepPhases {
		if a, b := draw(phase), draw(phase+chaseStepPhases-1); a != b {
			t.Fatalf("phase %d and %d drew different frames", phase, phase+chaseStepPhases-1)
		}
		first := draw(phase)
		if second := draw(phase); first != second {
			t.Fatalf("phase %d: same phase drew different frames", phase)
		}
	}
	if draw(0) == draw(chaseStepPhases) {
		t.Error("a step did not move anything")
	}
}

func TestPacmanInATileChasesAcrossTheMatchedCharactersToo(t *testing.T) {
	marks := []bool{false, true, true, false, true, true}
	matched := []int{1, 2, 4, 5}
	for step, want := range matched {
		got := highlight("web-01", marks, 6, settings.HighlightPacman, step*chaseStepPhases)
		if at := glyphAt(got, 'ᗣ'); at != want {
			t.Errorf("step %d: ghost at %d in a tile, want %d", step, at, want)
		}
		if plain := []rune(ansi.Strip(got)); plain[0] != 'w' || plain[3] != '-' {
			t.Errorf("step %d: unmatched text was touched: %q", step, string(plain))
		}
	}
}
