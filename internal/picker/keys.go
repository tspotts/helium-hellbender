package picker

import "unicode/utf8"

// DecodeKeys turns a chunk of raw terminal input into key presses. Unknown
// escape sequences are dropped.
func DecodeKeys(b []byte) []Key {
	var keys []Key
	for len(b) > 0 {
		switch {
		case b[0] == 0x1b:
			if len(b) >= 3 && b[1] == '[' {
				switch b[2] {
				case 'A':
					keys = append(keys, Key{Kind: KeyUp})
				case 'B':
					keys = append(keys, Key{Kind: KeyDown})
				}
				b = b[3:]
				continue
			}
			keys = append(keys, Key{Kind: KeyEsc})
			b = b[1:]
		case b[0] == 0x03:
			keys = append(keys, Key{Kind: KeyCtrlC})
			b = b[1:]
		case b[0] == 0x7f || b[0] == 0x08:
			keys = append(keys, Key{Kind: KeyBackspace})
			b = b[1:]
		case b[0] == '\t':
			keys = append(keys, Key{Kind: KeyTab})
			b = b[1:]
		case b[0] == '\r' || b[0] == '\n':
			keys = append(keys, Key{Kind: KeyEnter})
			b = b[1:]
		case b[0] == 0x0e: // ctrl-n
			keys = append(keys, Key{Kind: KeyDown})
			b = b[1:]
		case b[0] == 0x10: // ctrl-p
			keys = append(keys, Key{Kind: KeyUp})
			b = b[1:]
		case b[0] < 0x20:
			b = b[1:]
		default:
			r, n := utf8.DecodeRune(b)
			keys = append(keys, Key{Kind: KeyRune, Rune: r})
			b = b[n:]
		}
	}
	return keys
}
