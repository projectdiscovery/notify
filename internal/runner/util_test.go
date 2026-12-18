package runner

import (
	"bufio"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
)

// A cut at the character limit must land on a character boundary: providers
// receive what the splitter produced, and half a character is not text.
func TestSplittersKeepMultibyteCharactersIntact(t *testing.T) {
	const limit = 20
	message := strings.Repeat("é", 40) // 80 bytes, 40 characters

	for name, splitter := range map[string]func(int) (bufio.SplitFunc, error){
		"line-length": lineLengthSplitter,
		"bulk":        bulkSplitter,
	} {
		t.Run(name, func(t *testing.T) {
			split, err := splitter(limit)
			require.NoError(t, err)

			scanner := bufio.NewScanner(strings.NewReader(message))
			scanner.Split(split)

			var tokens []string
			for scanner.Scan() {
				tokens = append(tokens, scanner.Text())
			}
			require.NoError(t, scanner.Err())
			require.NotEmpty(t, tokens)

			for _, token := range tokens {
				require.True(t, utf8.ValidString(token), "token is not valid UTF-8: %q", token)
			}
		})
	}
}

// A cut that keeps no text still has to consume one whole character. At a char
// limit of 4 the room left for text is one byte, which is narrower than "é",
// and at 6 it is three bytes, narrower than an emoji; a token that advanced
// nothing would hand the same data back forever.
func TestSplittersMakeProgressWhenTheCutIsZero(t *testing.T) {
	cases := []struct {
		name      string
		message   string
		charLimit int
	}{
		{name: "two-byte runes", message: strings.Repeat("é", 3), charLimit: 4},
		{name: "four-byte runes", message: strings.Repeat("😀", 2), charLimit: 6},
	}

	for name, splitter := range map[string]func(int) (bufio.SplitFunc, error){
		"line-length": lineLengthSplitter,
		"bulk":        bulkSplitter,
	} {
		for _, tc := range cases {
			t.Run(name+"/"+tc.name, func(t *testing.T) {
				split, err := splitter(tc.charLimit)
				require.NoError(t, err)

				scanner := bufio.NewScanner(strings.NewReader(tc.message + "\n"))
				scanner.Split(split)

				var tokens []string
				for scanner.Scan() {
					token := scanner.Text()
					require.NotEmpty(t, token)
					require.True(t, utf8.ValidString(token), "token is not valid UTF-8: %q", token)
					require.LessOrEqual(t, len(token), tc.charLimit, "token is longer than the char limit: %q", token)
					tokens = append(tokens, token)
				}
				require.NoError(t, scanner.Err())
				require.NotEmpty(t, tokens)

				// every character of the input is delivered exactly once
				require.Equal(t, tc.message, strings.ReplaceAll(strings.Join(tokens, ""), "\n", ""))
			})
		}
	}
}

func scanAll(t *testing.T, split bufio.SplitFunc, input string) []string {
	t.Helper()
	scanner := bufio.NewScanner(strings.NewReader(input))
	scanner.Buffer(make([]byte, 0, 64), 64)
	scanner.Split(split)
	var tokens []string
	for scanner.Scan() {
		tokens = append(tokens, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scan failed: %s", err)
	}
	return tokens
}

func TestSplittersKeepASCIITruncation(t *testing.T) {
	splitters := map[string]func(int) (bufio.SplitFunc, error){
		"bulk": bulkSplitter,
		"line": lineLengthSplitter,
	}
	for name, newSplitter := range splitters {
		t.Run(name, func(t *testing.T) {
			split, err := newSplitter(10)
			if err != nil {
				t.Fatalf("could not create splitter: %s", err)
			}
			tokens := scanAll(t, split, strings.Repeat("a", 15)+"\n")
			if len(tokens) == 0 || tokens[0] != "aaaaaaa..." {
				t.Fatalf("unexpected tokens %q", tokens)
			}
		})
	}
}
