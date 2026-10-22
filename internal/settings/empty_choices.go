package settings

// EmptyChoices is how the Completion box shows an Empty Choice.
type EmptyChoices int

const (
	// EmptyChoicesDim shows them faint, after the others.
	EmptyChoicesDim EmptyChoices = iota
	// EmptyChoicesHide leaves them out of the box.
	EmptyChoicesHide
	// EmptyChoicesKeep shows them like any other Choice.
	EmptyChoicesKeep

	// emptyChoicesCount ends the list; it is not an EmptyChoices.
	emptyChoicesCount
)

// DefaultEmptyChoices is the EmptyChoices when picker_empty_choices is not set.
const DefaultEmptyChoices = EmptyChoicesDim

// emptyChoicesNames are the picker_empty_choices names, indexed by EmptyChoices.
var emptyChoicesNames = [emptyChoicesCount]string{
	EmptyChoicesDim:  "dim",
	EmptyChoicesHide: "hide",
	EmptyChoicesKeep: "keep",
}

// String is the EmptyChoices' picker_empty_choices name; empty for a value that is not one.
func (e EmptyChoices) String() string {
	if e < 0 || e >= emptyChoicesCount {
		return ""
	}
	return emptyChoicesNames[e]
}

// EmptyChoicesNames are the valid picker_empty_choices values, in docs order.
func EmptyChoicesNames() []string {
	return append([]string(nil), emptyChoicesNames[:]...)
}

// ParseEmptyChoices resolves a picker_empty_choices name.
func ParseEmptyChoices(name string) (EmptyChoices, error) {
	for e, n := range emptyChoicesNames {
		if n == name {
			return EmptyChoices(e), nil
		}
	}
	return DefaultEmptyChoices, unknown("picker_empty_choices", "mode", name, emptyChoicesNames[:])
}
