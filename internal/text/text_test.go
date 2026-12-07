package text

import "testing"

// Control characters go, white space that moves the cursor becomes a space,
// and every other character stays.
func TestPrintable(t *testing.T) {
	cases := map[string]string{
		"Müller GmbH, Łódź\t1\n2": "Müller GmbH, Łódź 1 2",
		"a\x1b[31mred\x1b[0m":     "a[31mred[0m",
		"a\x00b\x07c\r\x7fd":      "abcd",
		"c1\u0085\u009b31m\u009f": "c131m",
		"\u00a0\u00ff\u0100":      "\u00a0\u00ff\u0100",
		"a\fb\vc":                 "a b c",
		"a\xffb":                  "a�b",
	}

	for in, want := range cases {
		if got := Printable(in); got != want {
			t.Errorf("Printable(%q) = %q, want %q", in, got, want)
		}
	}
}

// Lines stay, tabs become two spaces, and everything that could steer a terminal goes,
// the carriage return included.
func TestPrintableLines(t *testing.T) {
	cases := map[string]string{
		"<a>\n\t<b>x</b>\n</a>\n":       "<a>\n  <b>x</b>\n</a>\n",
		"<a>x\x1b]0;pwned\x07y</a>":     "<a>x]0;pwnedy</a>",
		"a\r\nb\x00c\x7fd\fe\vf":        "a\nbcdef",
		"c1\u0085\u009b2J\u009f":        "c12J",
		"a\u202eb\u200bc\ufeffd\u2066e": "abcde",
		"Müller, Łódź \u00a0\u00ff":     "Müller, Łódź \u00a0\u00ff",
		"a\xffb":                        "a�b",
		"":                              "",
	}

	for in, want := range cases {
		if got := PrintableLines(in); got != want {
			t.Errorf("PrintableLines(%q) = %q, want %q", in, got, want)
		}
	}
}

// Every zero-width, direction and invisible formatting character goes, and the
// characters next to each range stay.
func TestPrintableDropsFormattingCharacters(t *testing.T) {
	ranges := []struct{ from, to rune }{
		{0x200b, 0x200f}, {0x202a, 0x202e}, {0x2060, 0x2064}, {0x2066, 0x2069}, {0xfeff, 0xfeff},
	}

	for _, r := range ranges {
		for c := r.from; c <= r.to; c++ {
			if got := Printable("a" + string(c) + "b"); got != "ab" {
				t.Errorf("Printable of U+%04X = %q, want it dropped", c, got)
			}
		}

		neighbours := []rune{r.from - 1, r.to + 1}
		for _, c := range neighbours {
			if c >= 0x200b && c <= 0x200f || c >= 0x202a && c <= 0x202e ||
				c >= 0x2060 && c <= 0x2064 || c >= 0x2066 && c <= 0x2069 || c == 0xfeff {
				continue // the neighbour is in another range
			}

			if got := Printable("a" + string(c) + "b"); got != "a"+string(c)+"b" {
				t.Errorf("Printable of U+%04X = %q, want it kept", c, got)
			}
		}
	}
}

// Empty parts leave no separator behind.
func TestJoined(t *testing.T) {
	cases := map[string]struct {
		sep   string
		parts []string
		want  string
	}{
		"all given":      {", ", []string{"a", "b", "c"}, "a, b, c"},
		"empty in front": {" ", []string{"", "a", "b"}, "a b"},
		"empty between":  {" x ", []string{"a", "", "b"}, "a x b"},
		"empty at end":   {"-", []string{"a", ""}, "a"},
		"one part":       {", ", []string{"a"}, "a"},
		"all empty":      {", ", []string{"", ""}, ""},
		"none":           {", ", nil, ""},
	}

	for name, tc := range cases {
		if got := Joined(tc.sep, tc.parts...); got != tc.want {
			t.Errorf("%s: Joined(%q, %q) = %q, want %q", name, tc.sep, tc.parts, got, tc.want)
		}
	}
}
