package match_test

import (
	"testing"
	"unicode"

	"github.com/null3yte/subloom/match"
	"github.com/stretchr/testify/assert"
)

func TestAllUpper(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		text string
		want bool
	}{
		{name: "english upper", text: "HELLO WORLD", want: true},
		{name: "english upper with digits and punct", text: "API_V2 123!", want: true},
		{name: "english mixed", text: "Hello", want: false},
		{name: "english lower", text: "hello", want: false},
		{name: "german upper", text: "GRÜSSE ÖSTERREICH", want: true},
		{name: "german mixed", text: "Grüße", want: false},
		{name: "greek upper", text: "ΚΑΛΗΜΕΡΑ", want: true},
		{name: "greek mixed", text: "Καλημέρα", want: false},
		{name: "cyrillic upper", text: "ПРИВЕТ МИР", want: true},
		{name: "cyrillic lower", text: "привет", want: false},
		{name: "digits only", text: "123", want: false},
		{name: "punctuation only", text: "...", want: false},
		{name: "persian uncased", text: "سلام", want: false},
		{name: "chinese uncased", text: "你好", want: false},
		{name: "japanese uncased", text: "こんにちは", want: false},
		{name: "empty", text: "", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			is.Equal(tc.want, match.AllUpper()(tc.text))
		})
	}
}

func TestAllLower(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		text string
		want bool
	}{
		{name: "english lower", text: "hello world", want: true},
		{name: "english lower with digits and punct", text: "v2_api 123!", want: true},
		{name: "english mixed", text: "Hello", want: false},
		{name: "english upper", text: "HELLO", want: false},
		{name: "german lower", text: "grüße österreich", want: true},
		{name: "german mixed", text: "Grüße", want: false},
		{name: "greek lower", text: "καλημέρα", want: true},
		{name: "greek mixed", text: "Καλημέρα", want: false},
		{name: "cyrillic lower", text: "привет мир", want: true},
		{name: "cyrillic upper", text: "ПРИВЕТ", want: false},
		{name: "digits only", text: "123", want: false},
		{name: "punctuation only", text: "...", want: false},
		{name: "persian uncased", text: "سلام", want: false},
		{name: "chinese uncased", text: "你好", want: false},
		{name: "japanese uncased", text: "こんにちは", want: false},
		{name: "empty", text: "", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			is.Equal(tc.want, match.AllLower()(tc.text))
		})
	}
}

func TestHasScript(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		rt   *unicode.RangeTable
		text string
		want bool
	}{
		{name: "nil range table", rt: nil, text: "hello", want: false},
		{name: "arabic in persian", rt: unicode.Arabic, text: "سلام دنیا", want: true},
		{name: "arabic in mixed", rt: unicode.Arabic, text: "123 مرحبا abc", want: true},
		{name: "arabic absent in english", rt: unicode.Arabic, text: "Hello world", want: false},
		{name: "hebrew present", rt: unicode.Hebrew, text: "שלום", want: true},
		{name: "cyrillic present", rt: unicode.Cyrillic, text: "Привет", want: true},
		{name: "greek present", rt: unicode.Greek, text: "Ελλάδα", want: true},
		{name: "han present", rt: unicode.Han, text: "你好世界", want: true},
		{name: "hiragana present", rt: unicode.Hiragana, text: "こんにちは", want: true},
		{name: "empty text", rt: unicode.Latin, text: "", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			is.Equal(tc.want, match.HasScript(tc.rt)(tc.text))
		})
	}
}

func TestDirection(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		text    string
		wantRTL bool
		wantLTR bool
	}{
		{name: "english", text: "Hello world", wantRTL: false, wantLTR: true},
		{name: "german", text: "Schöne Grüße", wantRTL: false, wantLTR: true},
		{name: "greek", text: "Καλημέρα", wantRTL: false, wantLTR: true},
		{name: "cyrillic", text: "Привет", wantRTL: false, wantLTR: true},
		{name: "chinese", text: "你好世界", wantRTL: false, wantLTR: true},
		{name: "japanese", text: "こんにちは", wantRTL: false, wantLTR: true},
		{name: "arabic", text: "مرحبا بالعالم", wantRTL: true, wantLTR: false},
		{name: "persian", text: "سلام دنیا", wantRTL: true, wantLTR: false},
		{name: "hebrew", text: "שלום עולם", wantRTL: true, wantLTR: false},
		{name: "leading digits and punct before arabic", text: "123 - ... سلام", wantRTL: true, wantLTR: false},
		{name: "leading digits and punct before english", text: "42: (Hello)", wantRTL: false, wantLTR: true},
		{name: "mixed rtl first then ltr", text: "سلام Hello", wantRTL: true, wantLTR: false},
		{name: "mixed ltr first then rtl", text: "Hello سلام", wantRTL: false, wantLTR: true},
		{name: "rlm mark before ltr", text: "\u200FHello", wantRTL: true, wantLTR: false},
		{name: "alm mark before ltr", text: "\u061CHello", wantRTL: true, wantLTR: false},
		{name: "lrm mark before rtl", text: "\u200Eسلام", wantRTL: false, wantLTR: true},
		{name: "bidi isolates skipped before rtl", text: "\u2067\u2066\u2068سلام\u2069", wantRTL: true, wantLTR: false},
		{name: "bidi isolates skipped before ltr", text: "\u2066Hello\u2069", wantRTL: false, wantLTR: true},
		{name: "only digits and punct", text: "12345 !@#...", wantRTL: false, wantLTR: false},
		{name: "only bidi isolates and spaces", text: " \u2066 \u2069 ", wantRTL: false, wantLTR: false},
		{name: "empty", text: "", wantRTL: false, wantLTR: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			is.Equal(tc.wantRTL, match.IsRTL()(tc.text))
			is.Equal(tc.wantLTR, match.IsLTR()(tc.text))
		})
	}
}
