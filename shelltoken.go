// Package shelltoken implements a command line tokenizer.
//
// The shelltoken package splits a command line into token by whitespace
// characters while honoring single and double quotes.
// Backslashes and escaped quotes are supported as well.
// Whitespace is defined as " \t\n\r"
// Shell-characters within single quotes: none.
// Shell-characters within double quotes are "$`".
// Shell-characters outside quotes are "$`!&*()~[]|{};<>?", a newline and
// a "#" at the start of a word. A backslash-escaped character is never a
// shell character.
package shelltoken

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

type ShellCharactersFoundError struct {
	// Pos is the byte offset of the first shell character.
	Pos int
}

func (e *ShellCharactersFoundError) Error() string {
	return fmt.Sprintf("shell character at position %d", e.Pos)
}

type TrailingBackslashError struct{}

func (e *TrailingBackslashError) Error() string {
	return "trailing backslash"
}

type UnbalancedQuotesError struct{}

func (e *UnbalancedQuotesError) Error() string {
	return "unbalanced quotes"
}

const (
	Whitespace                  = " \t\n\r"
	DoubleQuoteShellCharacters  = "$`"
	OutsideQuoteShellCharacters = "$`!&*()~[]|{};<>?"
)

// SplitOption sets available parse options.
// If several shell character options are combined, SplitIgnoreShellCharacters
// wins over SplitStopOnShellCharacters, which wins over
// SplitContinueOnShellCharacters.
type SplitOption uint16

const (
	// SplitNoOptions is the zero value for options.
	SplitNoOptions SplitOption = 0

	// SplitKeepBackslashes: Do not remove backslashes.
	SplitKeepBackslashes SplitOption = 1 << iota

	// SplitIgnoreBackslashes does not escape characters by backslash.
	SplitIgnoreBackslashes

	// SplitKeepQuotes: Keep quotes in the final argv list.
	SplitKeepQuotes

	// SplitKeepSeparator: do not remove the split characters. They end up as a separate element in the argv list.
	SplitKeepSeparator

	// SplitStopOnShellCharacters cancels parsing upon the first shell character and returns ShellCharactersFoundError.
	SplitStopOnShellCharacters

	// SplitContinueOnShellCharacters returns ShellCharactersFoundError on shell characters but will parse to the end.
	SplitContinueOnShellCharacters

	// SplitIgnoreShellCharacters will ignore shell characters.
	SplitIgnoreShellCharacters

	// SplitKeepAll just splits but keeps all characters.
	SplitKeepAll = SplitKeepQuotes | SplitKeepBackslashes | SplitKeepSeparator | SplitIgnoreShellCharacters
)

// SplitLinux will tokenize a string the way the linux /bin/sh would do.
// A successful parse will return the env list with
// parsed environment variable definitions along with
// the argv list. The argv list will always contain at
// least one element (which can be empty).
// The argv[0] contains the command and all following elements
// are the arguments.
// It uses
// - separator: " \t\n\r".
// - keep backslashes: false.
// - keep quotes: false.
// - keep separator: false.
// returns error if shell characters were found.
func SplitLinux(str string) (env, argv []string, err error) {
	assignmentLimit := -1

	argv, err = splitQuotes(str, Whitespace, &assignmentLimit, SplitStopOnShellCharacters)
	if err != nil {
		return nil, nil, err
	}

	if assignmentLimit < 0 {
		assignmentLimit = len(argv)
	}

	env, _ = ExtractEnvFromArgv(argv[:assignmentLimit:assignmentLimit])
	argv = argv[len(env):]

	// there is no command if every token is an env assignment
	if len(argv) == 0 {
		argv = append(argv, "")
	}

	return env, argv, nil
}

// SplitWindows uses this package's quote rules with literal backslashes.
// Single and double quotes both group text; this differs from Windows C runtime
// argument parsing, where single quotes are ordinary characters.
// A successful parse will return the env list with
// parsed environment variable definitions along with
// the argv list. The argv list will always contain at
// least one element (which can be empty).
// The argv[0] contains the command and all following elements
// are the arguments.
// It uses
// - separator: " \t\n\r".
// - keep backslashes: true.
// - keep quotes: false.
// - keep separator: false.
// returns error if shell characters were found.
func SplitWindows(str string) (env, argv []string, err error) {
	windowsOptions := SplitKeepBackslashes | SplitIgnoreBackslashes | SplitStopOnShellCharacters

	argv, err = SplitQuotes(str, Whitespace, windowsOptions)
	if err != nil {
		return nil, nil, err
	}

	env, argv = ExtractEnvFromArgv(argv)

	// there is no command if every token is an env assignment
	if len(argv) == 0 {
		argv = append(argv, "")
	}

	return env, argv, nil
}

// ExtractEnvFromArgv splits list of arguments into env and args.
func ExtractEnvFromArgv(argv []string) (envs, args []string) {
	for i := range argv {
		if !isEnvAssignment(argv[i]) {
			return argv[0:i:i], argv[i:]
		}
	}

	// every argument is an env assignment
	return argv, []string{}
}

// isEnvAssignment matches ^[A-Za-z_][A-Za-z0-9_]*= (aka env variable).
func isEnvAssignment(s string) bool {
	for pos := range len(s) {
		char := s[pos]

		switch {
		case char == '=':
			return pos > 0
		case char == '_', char >= 'A' && char <= 'Z', char >= 'a' && char <= 'z':
		case char >= '0' && char <= '9' && pos > 0:
		default:
			return false
		}
	}

	return false
}

// SplitQuotes will tokenize text into chunks honoring quotes.
// Options are a list of SplitOption(s) or a bitmask of SplitOption(s)
// An unsuccessful parse will return an error. The error will be either
// UnbalancedQuotesError or ShellCharactersFoundError.
func SplitQuotes(str, sep string, options ...SplitOption) (argv []string, err error) {
	return splitQuotes(str, sep, nil, options...)
}

func splitQuotes(str, sep string, assignmentLimit *int, options ...SplitOption) (argv []string, err error) {
	pst := newParseState(str, options)
	argv = []string{}
	seenEquals := false

	for pos, char := range str {
		if pst.stopShell && pst.firstShellPos != -1 {
			return nil, &ShellCharactersFoundError{Pos: pst.firstShellPos}
		}

		// In Linux assignment words, only the value may contain quoting.
		// A backslash-newline pair disappears before the word is read.
		if assignmentLimit != nil && *assignmentLimit < 0 {
			quoted := char == '"' || char == '\''
			escaped := char == '\\' && (pos+1 == len(str) || str[pos+1] != '\n')

			if (quoted || escaped) && !seenEquals {
				*assignmentLimit = len(argv)
			}

			if char == '=' {
				seenEquals = true
			}
		}

		switch {
		case pst.escaped:
			// reset escaped flag
			pst.escaped = false
			// backslash-newline is a line continuation
			if char != '\n' || pst.keepBackSlash {
				pst.hasToken = true
				pst.writeChar(char, pos)
			}
		case char == '\\':
			if !pst.ignBackslashes && !pst.inSingleQuotes {
				pst.escaped = true
			}

			switch {
			case pst.keepBackSlash, pst.inSingleQuotes:
				// backslashes are kept in single quotes
				pst.addToken(char, pos)
			case pst.inDoubleQuotes:
				// or in double quotes except...
				if pos+1 < len(str) {
					switch str[pos+1] {
					case '"', '\\', '$', '`', '\n':
					default:
						pst.addToken(char, pos)
					}
				}
			}

		case char == '"':
			pst.hasToken = true

			if !pst.inSingleQuotes {
				pst.inDoubleQuotes = !pst.inDoubleQuotes
				if pst.keepQuote {
					pst.addToken(char, pos)
				}
			} else {
				pst.addToken(char, pos)
			}
		case char == '\'':
			pst.hasToken = true

			if !pst.inDoubleQuotes {
				pst.inSingleQuotes = !pst.inSingleQuotes
				if pst.keepQuote {
					pst.addToken(char, pos)
				}
			} else {
				pst.addToken(char, pos)
			}
		case strings.ContainsRune(sep, char):
			if char == '\n' && !pst.ignShell && !pst.inSingleQuotes && !pst.inDoubleQuotes && pst.firstShellPos == -1 {
				pst.firstShellPos = pos
			}

			switch {
			case pst.inSingleQuotes, pst.inDoubleQuotes:
				pst.addToken(char, pos)
			case pst.keepSep:
				if pst.hasToken {
					argv = append(argv, pst.token.String())
					pst.token.Reset()

					pst.hasToken = false
				}

				argv = append(argv, string(char))
			case pst.hasToken:
				argv = append(argv, pst.token.String())
				pst.token.Reset()

				pst.hasToken = false
				seenEquals = false
			}
		default:
			pst.addToken(char, pos)
		}
	}

	// in case the last character was a shell char
	if pst.stopShell && pst.firstShellPos != -1 {
		return nil, &ShellCharactersFoundError{Pos: pst.firstShellPos}
	}

	// append last token
	if pst.hasToken {
		argv = append(argv, pst.token.String())
	}

	switch {
	case pst.inSingleQuotes, pst.inDoubleQuotes:
		return nil, &UnbalancedQuotesError{}
	case pst.escaped && !pst.keepBackSlash:
		return nil, &TrailingBackslashError{}
	case pst.contShell && pst.firstShellPos != -1:
		return argv, &ShellCharactersFoundError{Pos: pst.firstShellPos}
	default:
		return argv, nil
	}
}

type parseState struct {
	input string // the string to split, to copy bytes which are no valid UTF-8
	token strings.Builder

	// current state flags
	hasToken       bool
	escaped        bool
	inSingleQuotes bool
	inDoubleQuotes bool
	firstShellPos  int // position of first shell character found
	// parse flags
	keepBackSlash  bool
	keepQuote      bool
	keepSep        bool
	stopShell      bool
	contShell      bool
	ignShell       bool
	ignBackslashes bool
}

func newParseState(input string, options []SplitOption) *parseState {
	pst := &parseState{
		hasToken:       false,
		escaped:        false,
		inSingleQuotes: false,
		inDoubleQuotes: false,
		input:          input,
		token:          strings.Builder{},
		firstShellPos:  -1,
		keepBackSlash:  false,
		keepQuote:      false,
		keepSep:        false,
		stopShell:      false,
		contShell:      false,
		ignShell:       false,
		ignBackslashes: false,
	}

	option := SplitNoOptions
	for _, o := range options {
		option |= o
	}

	pst.keepBackSlash = option&SplitKeepBackslashes > 0
	pst.keepQuote = option&SplitKeepQuotes > 0
	pst.keepSep = option&SplitKeepSeparator > 0
	pst.stopShell = option&SplitStopOnShellCharacters > 0
	pst.contShell = option&SplitContinueOnShellCharacters > 0
	pst.ignBackslashes = option&SplitIgnoreBackslashes > 0
	pst.ignShell = (!pst.stopShell && !pst.contShell) || option&SplitIgnoreShellCharacters > 0

	return pst
}

func (p *parseState) addToken(char rune, pos int) {
	wordStart := !p.hasToken
	p.hasToken = true

	// exit early if we do not search for shell characters (anymore)
	switch {
	case p.ignShell, p.inSingleQuotes, p.firstShellPos != -1:
		p.writeChar(char, pos)

		return
	}

	switch {
	case p.inDoubleQuotes:
		if strings.ContainsRune(DoubleQuoteShellCharacters, char) {
			p.firstShellPos = pos
		}
	case strings.ContainsRune(OutsideQuoteShellCharacters, char):
		p.firstShellPos = pos
	case char == '#' && wordStart:
		p.firstShellPos = pos
	}

	p.writeChar(char, pos)
}

// writeChar appends the character at pos to the current token. Bytes which
// are no valid UTF-8 (e.g. latin1) are decoded as utf8.RuneError by range,
// they are copied unchanged instead of being replaced with U+FFFD.
func (p *parseState) writeChar(char rune, pos int) {
	if char == utf8.RuneError {
		if _, size := utf8.DecodeRuneInString(p.input[pos:]); size == 1 {
			p.token.WriteByte(p.input[pos])

			return
		}
	}

	p.token.WriteRune(char)
}
