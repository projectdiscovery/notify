package runner

import (
	"bufio"
	"strings"
	"testing"
	"unicode/utf8"
)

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

func TestSplittersKeepMultibyteCharactersIntact(t *testing.T) {
	splitters := map[string]func(int) (bufio.SplitFunc, error){
		"bulk": bulkSplitter,
		"line": lineLengthSplitter,
	}
	for name, newSplitter := range splitters {
		t.Run(name, func(t *testing.T) {
			split, err := newSplitter(20)
			if err != nil {
				t.Fatalf("could not create splitter: %s", err)
			}
			input := strings.Repeat("é", 40)
			tokens := scanAll(t, split, input+"\n")

			var rebuilt strings.Builder
			for _, token := range tokens {
				if !utf8.ValidString(token) {
					t.Fatalf("token %q is not valid utf-8", token)
				}
				if len(token) > 20 {
					t.Fatalf("token %q exceeds the char limit", token)
				}
				rebuilt.WriteString(strings.TrimSuffix(token, "..."))
			}
			if rebuilt.String() != input {
				t.Fatalf("data lost or duplicated: got %q, want %q", rebuilt.String(), input)
			}
		})
	}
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
