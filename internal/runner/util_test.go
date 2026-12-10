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
