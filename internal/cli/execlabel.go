package cli

// trimLabels is the label to show for each Host name under exec -t. This is a
// stub: it shows every name whole.
func trimLabels(names []string) []string {
	return append([]string(nil), names...)
}
