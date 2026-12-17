package match_test

import (
	"regexp"
	"testing"

	"github.com/null3yte/subloom/match"
	"github.com/stretchr/testify/assert"
)

func TestWrappedIn(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		open  string
		close string
		text  string
		want  bool
	}{
		{name: "brackets", open: "[", close: "]", text: "[note]", want: true},
		{name: "brackets with outer whitespace", open: "[", close: "]", text: "  [note] \n", want: true},
		{name: "empty inner", open: "[", close: "]", text: "[]", want: true},
		{name: "same delimiter too short", open: `"`, close: `"`, text: `"`, want: false},
		{name: "same delimiter valid", open: `"`, close: `"`, text: `"hello"`, want: true},
		{name: "missing close", open: "(", close: ")", text: "(hello", want: false},
		{name: "missing open", open: "(", close: ")", text: "hello)", want: false},
		{name: "persian guillemets", open: "«", close: "»", text: " «سلام» ", want: true},
		{name: "cjk brackets", open: "「", close: "」", text: "「こんにちは」", want: true},
		{name: "empty text", open: "[", close: "]", text: "", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			is.Equal(tc.want, match.WrappedIn(tc.open, tc.close)(tc.text))
		})
	}
}

func TestPrefixSuffixContains(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		text     string
		arg      string
		prefix   bool
		suffix   bool
		contains bool
	}{
		{name: "english match", text: "hello world", arg: "hello", prefix: true, suffix: false, contains: true},
		{name: "english suffix", text: "hello world", arg: "world", prefix: false, suffix: true, contains: true},
		{name: "cyrillic", text: "привет мир", arg: "мир", prefix: false, suffix: true, contains: true},
		{name: "persian", text: "سلام دنیا", arg: "سلام", prefix: true, suffix: false, contains: true},
		{name: "absent", text: "你好", arg: "世界", prefix: false, suffix: false, contains: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			is.Equal(tc.prefix, match.Prefix(tc.arg)(tc.text))
			is.Equal(tc.suffix, match.Suffix(tc.arg)(tc.text))
			is.Equal(tc.contains, match.Contains(tc.arg)(tc.text))
		})
	}
}

func TestContainsFold(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		substr string
		text   string
		want   bool
	}{
		{name: "english different case", substr: "NOTE", text: "This is a note.", want: true},
		{name: "german umlaut", substr: "grüße", text: "SCHÖNE GRÜSSE", want: false},
		{name: "german exact fold", substr: "grüße", text: "SCHÖNE GRÜẞE", want: true},
		{name: "german ü", substr: "ü", text: "ÜBER", want: true},
		{name: "greek", substr: "καλημέρα", text: "ΚΑΛΗΜΈΡΑ ΚΌΣΜΕ", want: true},
		{name: "cyrillic", substr: "привет", text: "ПРИВЕТ МИР", want: true},
		{name: "not found", substr: "missing", text: "hello", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			is.Equal(tc.want, match.ContainsFold(tc.substr)(tc.text))
		})
	}
}

func TestRegexp(t *testing.T) {
	t.Parallel()

	digits := regexp.MustCompile(`^\d+$`)

	tests := []struct {
		name string
		re   *regexp.Regexp
		text string
		want bool
	}{
		{name: "nil regexp", re: nil, text: "123", want: false},
		{name: "matches", re: digits, text: "12345", want: true},
		{name: "does not match", re: digits, text: "123a", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			is.Equal(tc.want, match.Regexp(tc.re)(tc.text))
		})
	}
}

func TestMinLetters(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		n    int
		text string
		want bool
	}{
		{name: "enough english letters", n: 3, text: "a1b2c", want: true},
		{name: "too few letters", n: 4, text: "a1b2c", want: false},
		{name: "persian letters", n: 4, text: "سلام!", want: true},
		{name: "chinese letters", n: 2, text: "你好", want: true},
		{name: "digits only", n: 1, text: "12345", want: false},
		{name: "zero threshold on empty", n: 0, text: "", want: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			is.Equal(tc.want, match.MinLetters(tc.n)(tc.text))
		})
	}
}

func TestMaxRunes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		n    int
		text string
		want bool
	}{
		{name: "within limit ascii", n: 5, text: "hello", want: true},
		{name: "exceeds limit ascii", n: 4, text: "hello", want: false},
		{name: "multibyte runes within limit", n: 4, text: "سلام", want: true},
		{name: "multibyte runes exceeds limit", n: 3, text: "سلام", want: false},
		{name: "cjk within limit", n: 2, text: "你好", want: true},
		{name: "empty", n: 0, text: "", want: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			is.Equal(tc.want, match.MaxRunes(tc.n)(tc.text))
		})
	}
}

func TestBlank(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		text string
		want bool
	}{
		{name: "empty", text: "", want: true},
		{name: "spaces and tabs", text: " \t\n\r ", want: true},
		{name: "unicode space", text: "\u00A0\u2003", want: true},
		{name: "non-blank", text: " a ", want: false},
		{name: "persian non-blank", text: " س ", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			is.Equal(tc.want, match.Blank()(tc.text))
		})
	}
}
