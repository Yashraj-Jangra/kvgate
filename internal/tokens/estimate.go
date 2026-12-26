package tokens

import (
	"github.com/Yashraj-Jangra/kvgate/internal/localfile"

	"fmt"
	"math"
	"unicode"
	"unicode/utf8"
)

const (
	// Heuristic weights for offline estimation (slightly conservative vs common BPE tokenizers).
	asciiLettersPerToken = 5.0
	asciiDigitsPerToken  = 3.0
	punctuationTokens    = 0.5
	newlineTokens        = 0.5
	nonASCIIByteTokens   = 0.75

	MethodHeuristic     = "offline-heuristic"
	MethodExactOverride = "exact-override"
	HeuristicLabel      = "estimated (offline heuristic: word/digit/punct/utf8-byte; not tokenizer-exact)"
)

// Estimate captures token count metadata along with whether the value is an
// offline estimate or an exact user-supplied override.
type Estimate struct {
	Tokens    int    `json:"tokens"`
	Estimated bool   `json:"estimated"`
	Method    string `json:"method"`
	Label     string `json:"label"`
	Source    string `json:"source"`
	Bytes     int    `json:"bytes"`
	Runes     int    `json:"runes"`
	Lines     int    `json:"lines"`
}

// FromExact returns an Estimate using an exact caller-supplied token count.
func FromExact(count int) (Estimate, error) {
	if count < 0 {
		return Estimate{}, fmt.Errorf("prompt_tokens must be >= 0, got %d", count)
	}
	return Estimate{
		Tokens:    count,
		Estimated: false,
		Method:    MethodExactOverride,
		Label:     "exact override supplied by user",
		Source:    "exact-override",
	}, nil
}

// EstimateFile reads a UTF-8 prompt or tool-schema file and estimates its token count.
func EstimateFile(path string) (Estimate, error) {
	data, err := localfile.Read(path, localfile.Prompt)
	if err != nil {
		return Estimate{}, fmt.Errorf("read prompt file %q: %w", path, err)
	}
	if !utf8.Valid(data) {
		return Estimate{}, fmt.Errorf("prompt %q must be UTF-8", path)
	}
	est := EstimateString(string(data))
	est.Source = path
	return est, nil
}

// EstimateString applies a deterministic offline heuristic for plain text,
// markdown, and JSON tool schemas without requiring external tokenizers.
func EstimateString(s string) Estimate {
	est := Estimate{
		Estimated: true,
		Method:    MethodHeuristic,
		Label:     HeuristicLabel,
		Source:    "inline",
		Bytes:     len(s),
		Runes:     utf8.RuneCountInString(s),
	}
	if len(s) == 0 {
		return est
	}

	var (
		total     float64
		letterRun int
		digitRun  int
		lines     = 1
	)

	flushLetters := func() {
		if letterRun > 0 {
			total += math.Ceil(float64(letterRun) / asciiLettersPerToken)
			letterRun = 0
		}
	}
	flushDigits := func() {
		if digitRun > 0 {
			total += math.Ceil(float64(digitRun) / asciiDigitsPerToken)
			digitRun = 0
		}
	}

	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			flushDigits()
			letterRun++
		case r >= '0' && r <= '9':
			flushLetters()
			digitRun++
		case r == '\n':
			flushLetters()
			flushDigits()
			lines++
			total += newlineTokens
		case unicode.IsSpace(r):
			flushLetters()
			flushDigits()
		case r < utf8.RuneSelf:
			flushLetters()
			flushDigits()
			total += punctuationTokens
		default:
			flushLetters()
			flushDigits()
			total += float64(utf8.RuneLen(r)) * nonASCIIByteTokens
		}
	}
	flushLetters()
	flushDigits()

	est.Lines = lines
	est.Tokens = int(math.Ceil(total))
	return est
}
