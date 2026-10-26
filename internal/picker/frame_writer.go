package picker

// frameWriter turns the Picker's frames into the bytes that update a terminal
// from the previous frame to this one.
type frameWriter struct{}

func newFrameWriter() *frameWriter { return &frameWriter{} }

// Write returns the bytes that draw lines, w cells wide and h rows tall, over
// the previous frame. The first frame, and any frame at a new size, repaints
// the screen.
func (f *frameWriter) Write(lines []string, w, h int) string { return "" }
