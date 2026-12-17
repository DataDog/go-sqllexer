// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Datadog (https://www.datadoghq.com/).
// Copyright 2023-present Datadog, Inc.

package sqllexer

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

type TokenType int

const (
	ERROR TokenType = iota
	EOF
	SPACE                  // space or newline
	STRING                 // string literal
	INCOMPLETE_STRING      // incomplete string literal so that we can obfuscate it, e.g. 'abc
	NUMBER                 // number literal
	IDENT                  // identifier
	QUOTED_IDENT           // quoted identifier
	OPERATOR               // operator
	WILDCARD               // wildcard *
	COMMENT                // comment
	MULTILINE_COMMENT      // multiline comment
	PUNCTUATION            // punctuation
	DOLLAR_QUOTED_FUNCTION // dollar quoted function
	DOLLAR_QUOTED_STRING   // dollar quoted string
	POSITIONAL_PARAMETER   // numbered parameter
	BIND_PARAMETER         // bind parameter
	FUNCTION               // function
	SYSTEM_VARIABLE        // system variable
	UNKNOWN                // unknown token
	COMMAND                // SQL commands like SELECT, INSERT
	KEYWORD                // Other SQL keywords
	JSON_OP                // JSON operators
	BOOLEAN                // boolean literal
	NULL                   // null literal
	PROC_INDICATOR         // procedure indicator
	CTE_INDICATOR          // CTE indicator
	ALIAS_INDICATOR        // alias indicator
)

// Token represents a SQL token with its type and value.
type Token struct {
	Type               TokenType
	Value              string
	isTableIndicator   bool  // true if the token is a table indicator
	commandIdx         uint8 // 1-based index into commands slice; valid only when Type == COMMAND
	hasDigits          bool
	hasQuotes          bool           // private - only used by trimQuotes
	isSimpleIdentifier bool           // true if quoted ident started with a letter and only used alphanumerics afterwards
	lastValueToken     LastValueToken // private - internal state
}

type LastValueToken struct {
	Type               TokenType
	Value              string
	isTableIndicator   bool
	isSimpleIdentifier bool
}

// getLastValueToken can be private since it's only used internally
func (t *Token) getLastValueToken() *LastValueToken {
	t.lastValueToken.Type = t.Type
	t.lastValueToken.Value = t.Value
	t.lastValueToken.isTableIndicator = t.isTableIndicator
	t.lastValueToken.isSimpleIdentifier = t.isSimpleIdentifier
	return &t.lastValueToken
}

type LexerConfig struct {
	DBMS DBMSType `json:"dbms,omitempty"`
}

type lexerOption func(*LexerConfig)

var (
	optDBMSNone      = func(c *LexerConfig) { c.DBMS = "" }
	optDBMSSQLServer = func(c *LexerConfig) { c.DBMS = DBMSSQLServer }
	optDBMSPostgres  = func(c *LexerConfig) { c.DBMS = DBMSPostgres }
	optDBMSMySQL     = func(c *LexerConfig) { c.DBMS = DBMSMySQL }
	optDBMSOracle    = func(c *LexerConfig) { c.DBMS = DBMSOracle }
	optDBMSDB2       = func(c *LexerConfig) { c.DBMS = DBMSDB2 }
	optDBMSSnowflake = func(c *LexerConfig) { c.DBMS = DBMSSnowflake }
)

func WithDBMS(dbms DBMSType) lexerOption {
	dbms = getDBMSFromAlias(dbms)
	switch dbms {
	case "":
		return optDBMSNone
	case DBMSSQLServer:
		return optDBMSSQLServer
	case DBMSPostgres:
		return optDBMSPostgres
	case DBMSMySQL:
		return optDBMSMySQL
	case DBMSOracle:
		return optDBMSOracle
	case DBMSDB2:
		return optDBMSDB2
	case DBMSSnowflake:
		return optDBMSSnowflake
	default:
		return func(c *LexerConfig) {
			c.DBMS = dbms
		}
	}
}

// SQL Lexer inspired from Rob Pike's talk on Lexical Scanning in Go
type Lexer struct {
	src                string // the input src string
	cursor             int    // the current position of the cursor
	start              int    // the start position of the current token
	config             LexerConfig
	hasQuotes          bool // true if any quotes in token
	hasDigits          bool // true if the token has digits
	isTableIndicator   bool // true if the token is a table indicator
	isSimpleIdentifier bool // true if current quoted ident started with a letter and only used alphanumerics afterwards
	token              Token
}

func New(input string, opts ...lexerOption) *Lexer {
	lexer := &Lexer{
		src: input,
	}
	for _, opt := range opts {
		opt(&lexer.config)
	}
	return lexer
}

// initLexer initializes a stack-allocated Lexer in place without heap-allocating
// the Lexer when opts is empty.
func initLexer(l *Lexer, src string, opts []lexerOption) {
	l.src = src
	if len(opts) > 0 {
		var cfg LexerConfig
		for _, opt := range opts {
			opt(&cfg)
		}
		l.config = cfg
	}
}

// Scan scans the next token and returns it.
func (s *Lexer) Scan() *Token {
	if s.cursor >= len(s.src) {
		return s.emit(EOF)
	}
	var ch rune
	if b := s.src[s.cursor]; b < utf8.RuneSelf {
		ch = rune(b)
	} else {
		ch = s.decodeAt(s.cursor)
	}
	switch {
	case isSpace(ch):
		return s.scanWhitespace()
	case isLetter(ch):
		return s.scanIdentifier(ch)
	case isDoubleQuote(ch):
		// MySQL by default (without ANSI_QUOTES mode) treats double quotes as string literals
		if s.config.DBMS == DBMSMySQL {
			return s.scanStringWithDelimiter('"')
		}
		return s.scanDoubleQuotedIdentifier('"')
	case isSingleQuote(ch):
		return s.scanStringWithDelimiter('\'')
	case ch == '-' && s.lookAhead(1) == '-':
		return s.scanSingleLineComment(ch)
	case ch == '/' && s.lookAhead(1) == '*':
		return s.scanMultiLineComment()
	case isLeadingSign(ch):
		// if the leading sign is followed by a digit, then it's a number
		// although this is not strictly true, it's good enough for our purposes
		nextCh := s.lookAhead(1)
		if isDigit(nextCh) || nextCh == '.' {
			return s.scanNumberWithLeadingSign()
		}
		return s.scanOperator(ch)
	case isDigit(ch):
		return s.scanNumber(ch)
	case isWildcard(ch):
		return s.scanWildcard()
	case ch == '$':
		if isDigit(s.lookAhead(1)) {
			// if the dollar sign is followed by a digit, then it's a numbered parameter
			return s.scanPositionalParameter()
		}
		if s.config.DBMS == DBMSSQLServer && isLetter(s.lookAhead(1)) {
			return s.scanIdentifier(ch)
		}
		return s.scanDollarQuotedString()
	case ch == ':':
		if s.config.DBMS == DBMSOracle && isAlphaNumeric(s.lookAhead(1)) {
			return s.scanBindParameter()
		}
		return s.scanOperator(ch)
	case ch == '`':
		if s.config.DBMS == DBMSMySQL {
			return s.scanDoubleQuotedIdentifier('`')
		}
		return s.scanUnknown() // backtick is only valid in mysql
	case ch == '#':
		if s.config.DBMS == DBMSSQLServer {
			return s.scanIdentifier(ch)
		} else if s.config.DBMS == DBMSMySQL {
			// MySQL treats # as a comment
			return s.scanSingleLineComment(ch)
		}
		return s.scanOperator(ch)
	case ch == '@':
		if s.lookAhead(1) == '@' {
			if isAlphaNumeric(s.lookAhead(2)) {
				return s.scanSystemVariable()
			}
			s.start = s.cursor
			s.nextBy(2) // consume @@
			return s.emit(JSON_OP)
		}
		if isAlphaNumeric(s.lookAhead(1)) {
			if s.config.DBMS == DBMSSnowflake {
				return s.scanIdentifier(ch)
			}
			return s.scanBindParameter()
		}
		if s.lookAhead(1) == '?' || s.lookAhead(1) == '>' {
			s.start = s.cursor
			s.nextBy(2) // consume @? or @>
			return s.emit(JSON_OP)
		}
		fallthrough
	case isOperator(ch):
		return s.scanOperator(ch)
	case isPunctuation(ch):
		if ch == '[' && s.config.DBMS == DBMSSQLServer {
			return s.scanDoubleQuotedIdentifier('[')
		}
		return s.scanPunctuation()
	case isEOF(ch):
		return s.emit(EOF)
	default:
		return s.scanUnknown()
	}
}

//go:noinline
func (s *Lexer) decodeAt(pos int) rune {
	r, _ := utf8.DecodeRuneInString(s.src[pos:])
	return r
}

// lookAhead returns the rune n positions ahead of the cursor.
func (s *Lexer) lookAhead(n int) rune {
	if pos := s.cursor + n; uint(pos) < uint(len(s.src)) {
		if b := s.src[pos]; b < utf8.RuneSelf {
			return rune(b)
		}
		return s.decodeAt(pos)
	}
	return 0
}

// peek returns the rune at the cursor position.
func (s *Lexer) peek() rune {
	return s.lookAhead(0)
}

// nextBy advances the cursor by n positions and returns the rune at the cursor position.
func (s *Lexer) nextBy(n int) rune {
	if pos := s.cursor + n; uint(pos) < uint(len(s.src)) {
		if b := s.src[pos]; b < utf8.RuneSelf {
			s.cursor = pos
			return rune(b)
		}
	}
	return s.nextBySlow(s.cursor + n)
}

//go:noinline
func (s *Lexer) nextBySlow(pos int) rune {
	if pos > len(s.src) || pos < 0 {
		return 0
	}
	s.cursor = pos
	if pos >= len(s.src) {
		return 0
	}
	r, _ := utf8.DecodeRuneInString(s.src[pos:])
	return r
}

// next advances the cursor by 1 position and returns the rune at the cursor position.
func (s *Lexer) next() rune {
	return s.nextBy(1)
}

func (s *Lexer) scanNumberWithLeadingSign() *Token {
	s.start = s.cursor
	ch := s.next() // consume the leading sign
	// A signed literal does not use the legacy leading-zero octal form.
	return s.scanNumberic(ch, false)
}

func (s *Lexer) scanNumber(ch rune) *Token {
	s.start = s.cursor
	return s.scanNumberic(ch, true)
}

// scanNumberic scans the literal that starts with ch. The cursor is on that
// digit. Callers set s.start; a leading sign sits before the cursor and stays
// part of the token. legacyOctal selects the unsigned 0[0-7]+ form.
func (s *Lexer) scanNumberic(ch rune, legacyOctal bool) *Token {
	if ch == '0' {
		nextCh := s.lookAhead(1)
		if nextCh == 'x' || nextCh == 'X' {
			return s.scanHexNumber()
		} else if nextCh == 'b' || nextCh == 'B' {
			// MySQL and PostgreSQL 16+ binary literal, e.g. 0b1010.
			// PostgreSQL also accepts a separator before the first digit, e.g. 0b_10.
			if d := s.lookAhead(2); isBinaryDigit(d) || (d == '_' && isBinaryDigit(s.lookAhead(3))) {
				return s.scanBinaryNumber()
			}
		} else if nextCh == 'o' || nextCh == 'O' {
			// PostgreSQL 16+ octal literal, e.g. 0o755.
			if d := s.lookAhead(2); isOctalDigit(d) || (d == '_' && isOctalDigit(s.lookAhead(3))) {
				return s.scanPrefixedOctalNumber()
			}
		} else if legacyOctal && isOctalDigit(nextCh) {
			return s.scanOctalNumber()
		}
	}

	ch = s.next() // consume first digit
	return s.scanDecimalNumber(ch)
}

func (s *Lexer) scanDecimalNumber(ch rune) *Token {
	// scan digits, including separators between them (1_000)
	for isDigit(ch) || ch == '.' || isExpontent(ch) || (ch == '_' && isDigit(s.lookAhead(1))) {
		if isExpontent(ch) {
			ch = s.next()
			if isLeadingSign(ch) {
				ch = s.next()
			}
		} else {
			ch = s.next()
		}
	}
	return s.emit(NUMBER)
}

func (s *Lexer) scanHexNumber() *Token {
	ch := s.nextBy(2) // consume 0x or 0X

	for isHexDigit(ch) || (ch == '_' && isHexDigit(s.lookAhead(1))) {
		ch = s.next()
	}
	return s.emit(NUMBER)
}

func (s *Lexer) scanBinaryNumber() *Token {
	// 0, the prefix, and the first digit or separator are already validated.
	ch := s.nextBy(3)

	for isBinaryDigit(ch) || (ch == '_' && isBinaryDigit(s.lookAhead(1))) {
		ch = s.next()
	}
	return s.emit(NUMBER)
}

func (s *Lexer) scanPrefixedOctalNumber() *Token {
	// 0, the prefix, and the first digit or separator are already validated.
	ch := s.nextBy(3)

	for isOctalDigit(ch) || (ch == '_' && isOctalDigit(s.lookAhead(1))) {
		ch = s.next()
	}
	return s.emit(NUMBER)
}

func (s *Lexer) scanOctalNumber() *Token {
	ch := s.nextBy(2) // consume the leading 0 and number

	for isOctalDigit(ch) || (ch == '_' && isOctalDigit(s.lookAhead(1))) {
		ch = s.next()
	}
	return s.emit(NUMBER)
}

func (s *Lexer) scanStringWithDelimiter(delimiter rune) *Token {
	s.start = s.cursor
	escaped := false
	escapedQuote := false
	backslashEscapes := s.stringBackslashEscapes()
	delim := byte(delimiter)
	src := s.src
	pos := s.cursor + 1 // consume opening quote (ASCII)

	for pos < len(src) {
		b := src[pos]
		if b == 0 {
			s.cursor = pos
			if escapedQuote {
				return s.emit(STRING)
			}
			return s.emit(INCOMPLETE_STRING)
		}
		if escaped {
			escaped = false
			escapedQuote = b == delim
			pos++
			continue
		}

		if backslashEscapes && b == '\\' {
			escaped = true
			pos++
			continue
		}

		if b == delim {
			// '' (and "" for MySQL string literals) is one escaped quote in
			// standard SQL, including dialects that also accept \'.
			if pos+1 < len(src) && src[pos+1] == delim {
				pos += 2
				continue
			}
			s.cursor = pos + 1 // consume the closing quote
			return s.emit(STRING)
		}
		pos++
	}
	s.cursor = len(src)
	// Special case: if we ended with an escaped quote (e.g. ESCAPE '\')
	if escapedQuote {
		return s.emit(STRING)
	}
	// If we get here, we hit EOF before finding closing quote
	return s.emit(INCOMPLETE_STRING)
}

// stringBackslashEscapes reports whether a backslash inside the literal that
// starts at s.start escapes the following character.
//
// SQL Server, Oracle, and Db2 never treat backslash as an escape. PostgreSQL does
// so only for escape strings (E'...' / e'...'). Ordinary PostgreSQL strings
// follow standard_conforming_strings: a quote is escaped by doubling it.
func (s *Lexer) stringBackslashEscapes() bool {
	switch s.config.DBMS {
	case DBMSSQLServer, DBMSOracle, DBMSDB2:
		return false
	case DBMSPostgres:
		return s.hasPostgresEscapeStringPrefix()
	default:
		return true
	}
}

// hasPostgresEscapeStringPrefix reports whether the quote at s.start is the
// opening quote of an escape string, E'...' or e'...'. The marker has to be
// its own token, so an identifier that merely ends in E (someValue'...') does
// not count.
func (s *Lexer) hasPostgresEscapeStringPrefix() bool {
	if s.start == 0 {
		return false
	}
	marker, size := utf8.DecodeLastRuneInString(s.src[:s.start])
	if marker != 'E' && marker != 'e' {
		return false
	}
	if s.start == size {
		return true
	}
	prev, _ := utf8.DecodeLastRuneInString(s.src[:s.start-size])
	return !isLetter(prev) && !isDigit(prev)
}

// isOracleQuotedStringStart reports whether the word just scanned is the q or
// nq prefix of an Oracle alternative quoted string such as q'[it's]'. The
// cursor is at the quote. Oracle accepts any delimiter except space, tab and
// return.
func (s *Lexer) isOracleQuotedStringStart() bool {
	word := s.src[s.start:s.cursor]
	if !strings.EqualFold(word, "q") && !strings.EqualFold(word, "nq") {
		return false
	}
	switch s.lookAhead(1) {
	case 0, ' ', '\t', '\n', '\r':
		return false
	}
	return true
}

// scanOracleQuotedString scans the rest of an Oracle alternative quoted string
// after its prefix. The literal ends at the closing delimiter followed by a
// quote, so quotes inside it do not end the string.
func (s *Lexer) scanOracleQuotedString() *Token {
	delimiter := s.next() // consume the opening quote
	closingDelimiter := delimiter
	switch delimiter {
	case '[':
		closingDelimiter = ']'
	case '{':
		closingDelimiter = '}'
	case '<':
		closingDelimiter = '>'
	case '(':
		closingDelimiter = ')'
	}
	s.cursor += utf8.RuneLen(delimiter) // consume the opening delimiter
	body := s.cursor
	// The literal can only end at a quote, and a quote byte never appears
	// inside a multi-byte character, so jump from quote to quote.
	for search := body; search < len(s.src); {
		i := strings.IndexByte(s.src[search:], '\'')
		if i < 0 {
			break
		}
		quote := search + i
		if r, size := utf8.DecodeLastRuneInString(s.src[body:quote]); size > 0 && r == closingDelimiter {
			s.cursor = quote + 1 // consume the closing delimiter and quote
			return s.emit(STRING)
		}
		search = quote + 1
	}
	// The query was truncated before the closing delimiter.
	s.cursor = len(s.src)
	return s.emit(INCOMPLETE_STRING)
}

func (s *Lexer) scanIdentifier(ch rune) *Token {
	s.start = s.cursor
	node := keywordRoot
	pos := s.cursor

	// If first character is Unicode, skip trie lookup
	if ch > 127 {
		s.scanIdentifierRest(ch)
		if s.start == s.cursor {
			return s.scanUnknown()
		}
		if s.config.DBMS == DBMSMySQL {
			return s.checkForSpacesInIdentifier(IDENT)
		}
		return s.emit(IDENT)
	}

	// ASCII characters - try keyword matching directly over src bytes
	src := s.src
	cur := s.cursor
	for cur < len(src) {
		b := src[cur]
		if b >= utf8.RuneSelf {
			break
		}
		idx := asciiTrieIndex[b]
		if idx < 0 {
			break
		}
		// Try to follow trie path using direct array access
		if next := node.children[idx]; next != nil {
			node = next
			pos = cur
			cur++
		} else {
			// No more matches possible in trie
			// Reset node for next potential keyword
			// and continue scanning identifier
			node = keywordRoot
			cur++
			break
		}
	}
	s.cursor = cur

	// If we found a complete keyword and next char is whitespace
	if node.isEnd {
		var nextCh rune
		if cur < len(src) {
			if b := src[cur]; b < utf8.RuneSelf {
				nextCh = rune(b)
			} else {
				nextCh = s.decodeAt(cur)
			}
		}
		if isPunctuation(nextCh) || isSpace(nextCh) || (nextCh == '/' && s.lookAhead(1) == '*') || isEOF(nextCh) {
			s.cursor = pos + 1 // Include the last matched character
			s.isTableIndicator = node.isTableIndicator
			tok := s.emit(node.tokenType)
			tok.commandIdx = node.commandIdx
			return tok
		}
	}

	// Continue scanning identifier if no keyword match
	ch = s.scanIdentifierRest(0)

	if s.start == s.cursor {
		return s.scanUnknown()
	}

	if ch == '(' {
		return s.emit(FUNCTION)
	}
	if ch == '\'' && s.config.DBMS == DBMSOracle && s.isOracleQuotedStringStart() {
		return s.scanOracleQuotedString()
	}
	if s.config.DBMS == DBMSMySQL {
		return s.checkForSpacesInIdentifier(IDENT)
	}
	return s.emit(IDENT)
}

// scanIdentifierRest consumes identifier characters starting at ch, the rune at
// the cursor, and returns the first rune that is not part of the identifier.
// Outside MySQL, a double quote right after a dot opens a quoted component,
// e.g. schema."table-name", which may contain any character.
func (s *Lexer) scanIdentifierRest(_ rune) rune {
	src := s.src
	pos := s.cursor
	hasDigits := s.hasDigits
	for pos < len(src) {
		b := src[pos]
		if b < utf8.RuneSelf {
			if asciiUnquotedIdent[b] {
				if b >= '0' && b <= '9' {
					hasDigits = true
				}
				pos++
				continue
			}
			if b == '"' {
				s.cursor = pos
				s.hasDigits = hasDigits
				if pos > 0 && src[pos-1] == '.' && s.config.DBMS != DBMSMySQL && s.skipQuotedIdentifierPart() {
					pos = s.cursor
					hasDigits = s.hasDigits
					continue
				}
				pos++
				continue
			}
			s.cursor = pos
			s.hasDigits = hasDigits
			return rune(b)
		}
		r, size := utf8.DecodeRuneInString(src[pos:])
		if unicode.IsLetter(r) {
			pos += size
			continue
		}
		s.cursor = pos
		s.hasDigits = hasDigits
		return r
	}
	s.cursor = pos
	s.hasDigits = hasDigits
	return 0
}

// skipQuotedIdentifierPart advances past the "..." part that starts at the
// cursor. An unterminated part, e.g. from a truncated query, is left alone.
func (s *Lexer) skipQuotedIdentifierPart() bool {
	hasDigits := false
	for i := s.cursor + 1; i < len(s.src); i++ {
		c := s.src[i]
		if c == '"' {
			s.cursor = i + 1
			s.hasDigits = s.hasDigits || hasDigits
			return true
		}
		hasDigits = hasDigits || ('0' <= c && c <= '9')
	}
	return false
}

func (s *Lexer) scanDoubleQuotedIdentifier(delimiter rune) *Token {
	if !s.scanDoubleQuotedIdentifierBody(delimiter) {
		return s.emit(ERROR)
	}
	if s.config.DBMS == DBMSMySQL {
		return s.checkForSpacesInIdentifier(QUOTED_IDENT)
	}
	if ch := s.peek(); ch == '.' {
		// continue through unquoted components, e.g. "schema".table
		s.isSimpleIdentifier = false
		s.scanIdentifierRest(ch)
	}
	return s.emit(QUOTED_IDENT)
}

func (s *Lexer) scanDoubleQuotedIdentifierBody(delimiter rune) bool {
	closingDelimiter := byte(delimiter)
	if delimiter == '[' {
		closingDelimiter = ']'
	}

	s.start = s.cursor
	s.hasQuotes = true
	s.isSimpleIdentifier = true
	firstRune := true
	src := s.src
	pos := s.cursor + 1 // consume the opening quote (ASCII)
	for pos < len(src) {
		b := src[pos]
		// encountered the closing quote
		// BUT if it's followed by .", then we should keep going
		// e.g. postgres "foo"."bar"
		// e.g. sqlserver [foo].[bar]
		if b == closingDelimiter {
			if pos+2 < len(src) && src[pos+1] == '.' && src[pos+2] == byte(delimiter) {
				s.isSimpleIdentifier = false
				pos += 3 // consume the "."
				continue
			}
			if firstRune {
				s.isSimpleIdentifier = false
			}
			s.cursor = pos + 1 // consume the closing quote (ASCII)
			return true
		}
		if b == 0 {
			s.cursor = pos
			s.hasQuotes = false // if we hit EOF, we clear the quotes
			s.isSimpleIdentifier = false
			return false
		}
		if b < utf8.RuneSelf {
			if b >= '0' && b <= '9' {
				s.hasDigits = true
			}
			if s.isSimpleIdentifier {
				if firstRune {
					if !((b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_') {
						s.isSimpleIdentifier = false
					}
					firstRune = false
				} else if !((b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_') {
					s.isSimpleIdentifier = false
				}
			}
			pos++
			continue
		}
		// Advance by actual decoded rune size.
		// This handles truncated UTF-8 sequences correctly.
		r, size := utf8.DecodeRuneInString(src[pos:])
		if s.isSimpleIdentifier {
			if firstRune {
				if !isLetter(r) {
					s.isSimpleIdentifier = false
				}
				firstRune = false
			} else if !isAlphaNumeric(r) {
				s.isSimpleIdentifier = false
			}
		}
		pos += size
	}

	s.cursor = len(src)
	s.hasQuotes = false // if we hit EOF, we clear the quotes
	s.isSimpleIdentifier = false
	return false
}

// scanMySQLQualifiedIdentifierComponent scans an unquoted identifier after a
// qualifier dot. Keywords are valid identifier components in this position,
// so this deliberately skips the keyword trie used by scanIdentifier.
func (s *Lexer) scanMySQLQualifiedIdentifierComponent(ch rune) *Token {
	s.start = s.cursor
	for isIdentifier(ch) {
		s.hasDigits = s.hasDigits || isDigit(ch)
		ch = s.nextBy(utf8.RuneLen(ch))
	}
	if ch == '(' {
		return s.emit(FUNCTION)
	}
	return s.emit(IDENT)
}

// checkForSpacesInIdentifier joins MySQL qualified identifiers whose
// components have been separated by whitespace around a dot. MySQL emits this
// form in normalized performance_schema statements, for example:
// `schema` . `table` . `column`.
func (s *Lexer) checkForSpacesInIdentifier(tokenType TokenType) *Token {
	token := s.emit(tokenType)
	identifierStart := s.cursor - len(token.Value)
	identifierEnd := s.cursor
	resultType := token.Type
	hasDigits := token.hasDigits
	hasQuotes := token.hasQuotes
	hasSeparatorSpaces := false
	joined := false

	for {
		ch := s.peek()
		componentEnd := s.cursor
		separatorHasSpaces := false

		// Unquoted identifiers already consume an adjacent dot. Continue from
		// that dot as well as from a dot separated by whitespace.
		dotConsumed := identifierEnd > identifierStart && s.src[identifierEnd-1] == '.'
		if dotConsumed {
			for isSpace(ch) {
				separatorHasSpaces = true
				ch = s.next()
			}
		} else {
			for isSpace(ch) {
				separatorHasSpaces = true
				ch = s.next()
			}
			if ch != '.' {
				s.cursor = componentEnd
				break
			}
			ch = s.next()
			for isSpace(ch) {
				separatorHasSpaces = true
				ch = s.next()
			}
		}

		// Match the characters scanMySQLQualifiedIdentifierComponent can
		// actually consume. isAlphaNumeric also accepts Unicode numbers, while
		// isIdentifier does not; accepting one here would make no progress.
		if !isLetter(ch) && !isDigit(ch) && ch != '$' && ch != '`' {
			if ch == '*' {
				// Preserve the qualifier dot on the identifier and let the next
				// scan emit the wildcard, matching the adjacent-token behavior.
				joined = true
				hasSeparatorSpaces = hasSeparatorSpaces || separatorHasSpaces
				identifierEnd = s.cursor
				break
			}
			s.cursor = componentEnd
			break
		}

		if ch == '`' {
			if s.scanDoubleQuotedIdentifierBody('`') {
				token = s.emit(QUOTED_IDENT) // sadscan:disable np.hashicorp.1 -- lexer token, not a Vault token
			} else {
				token = s.emit(ERROR) // sadscan:disable np.hashicorp.1 -- lexer token, not a Vault token
			}
		} else {
			token = s.scanMySQLQualifiedIdentifierComponent(ch) // sadscan:disable np.hashicorp.1 -- lexer token, not a Vault token
		}

		joined = true
		hasSeparatorSpaces = hasSeparatorSpaces || separatorHasSpaces
		identifierEnd = s.cursor
		hasDigits = hasDigits || token.hasDigits
		hasQuotes = hasQuotes || token.hasQuotes

		if token.Type == ERROR {
			resultType = ERROR
			break
		}
		if token.Type == FUNCTION {
			// Match the existing token type for an adjacent unquoted name such
			// as db.func(. Quoted or partially quoted names retain their quoted
			// identifier type; recognizing those as routines needs SQL context.
			if resultType != QUOTED_IDENT {
				resultType = FUNCTION
			}
			break
		}
		if resultType == QUOTED_IDENT || token.Type == QUOTED_IDENT {
			resultType = QUOTED_IDENT
		}
	}

	if !joined {
		return token
	}

	token.Type = resultType
	token.hasDigits = hasDigits
	token.hasQuotes = hasQuotes
	token.isSimpleIdentifier = false
	if !hasSeparatorSpaces {
		token.Value = s.src[identifierStart:identifierEnd]
		return token
	}
	token.Value = compactMySQLQualifiedIdentifier(s.src[identifierStart:identifierEnd])
	return token
}

func compactMySQLQualifiedIdentifier(value string) string {
	compactLength := len(value)
	inQuotes := false
	for i := 0; i < len(value); i++ {
		ch := value[i]
		if ch == '`' {
			inQuotes = !inQuotes
		} else if !inQuotes && isSpace(rune(ch)) {
			compactLength--
		}
	}

	var compact strings.Builder
	compact.Grow(compactLength)
	inQuotes = false
	for i := 0; i < len(value); i++ {
		ch := value[i]
		if ch == '`' {
			inQuotes = !inQuotes
		} else if !inQuotes && isSpace(rune(ch)) {
			continue
		}
		compact.WriteByte(ch)
	}
	return compact.String()
}

func (s *Lexer) scanWhitespace() *Token {
	// scan whitespace, tab, newline, carriage return
	s.start = s.cursor
	src := s.src
	pos := s.cursor + 1
	for pos < len(src) {
		b := src[pos]
		if b != ' ' && b != '\t' && b != '\n' && b != '\r' {
			break
		}
		pos++
	}
	s.cursor = pos
	return s.emit(SPACE)
}

func (s *Lexer) scanOperator(lastCh rune) *Token {
	s.start = s.cursor
	ch := s.next() // consume the first character

	// Check for json operators
	switch lastCh {
	case '-':
		if ch == '>' {
			ch = s.next()
			if ch == '>' {
				s.next()
				return s.emit(JSON_OP) // ->>
			}
			return s.emit(JSON_OP) // ->
		}
	case '#':
		if ch == '>' {
			ch = s.next()
			if ch == '>' {
				s.next()
				return s.emit(JSON_OP) // #>>
			}
			return s.emit(JSON_OP) // #>
		} else if ch == '-' {
			s.next()
			return s.emit(JSON_OP) // #-
		}
	case '?':
		if ch == '|' {
			s.next()
			return s.emit(JSON_OP) // ?|
		} else if ch == '&' {
			s.next()
			return s.emit(JSON_OP) // ?&
		}
	case '<':
		if ch == '@' {
			s.next()
			return s.emit(JSON_OP) // <@
		}
	}

	for isOperator(ch) && !(lastCh == '=' && (ch == '?' || ch == '@')) {
		// hack: we don't want to treat "=?" as an single operator
		lastCh = ch
		ch = s.next()
	}

	return s.emit(OPERATOR)
}

func (s *Lexer) scanWildcard() *Token {
	s.start = s.cursor
	s.next()
	return s.emit(WILDCARD)
}

func (s *Lexer) scanSingleLineComment(ch rune) *Token {
	s.start = s.cursor
	if ch == '#' {
		ch = s.next() // consume the opening #
	} else {
		ch = s.nextBy(2) // consume the opening dashes
	}
	for ch != '\n' && !isEOF(ch) {
		ch = s.next()
	}
	return s.emit(COMMENT)
}

func (s *Lexer) scanMultiLineComment() *Token {
	s.start = s.cursor
	ch := s.nextBy(2) // consume the opening slash and asterisk
	for {
		if ch == '*' && s.lookAhead(1) == '/' {
			s.nextBy(2) // consume the closing asterisk and slash
			break
		}
		if isEOF(ch) {
			// encountered EOF before closing comment
			// this usually happens when the comment is truncated
			return s.emit(ERROR)
		}
		ch = s.next()
	}
	return s.emit(MULTILINE_COMMENT)
}

func (s *Lexer) scanPunctuation() *Token {
	s.start = s.cursor
	s.cursor++
	return s.emit(PUNCTUATION)
}

func (s *Lexer) scanDollarQuotedString() *Token {
	s.start = s.cursor
	ch := s.next() // consume the dollar sign
	tagStart := s.cursor

	// The tag follows the rules of an unquoted identifier, minus the dollar sign.
	for isAlphaNumeric(ch) {
		ch = s.nextBy(utf8.RuneLen(ch))
	}
	if ch != '$' {
		// This is not a dollar quoted string, e.g. a Snowflake $variable or a
		// MySQL identifier that starts with $. Scan only the $ word so the
		// rest of the query is still lexed, and its literals obfuscated.
		s.cursor = s.start
		if isLetter(s.lookAhead(1)) {
			return s.scanIdentifier('$')
		}
		return s.scanUnknown()
	}
	s.next()                            // consume the closing dollar sign of the tag
	tag := s.src[tagStart-1 : s.cursor] // include the opening and closing dollar sign e.g. $tag$

	// The tag may contain multi-byte characters, so look for it as a byte string.
	if i := strings.Index(s.src[s.cursor:], tag); i >= 0 {
		s.cursor += i + len(tag) // consume the closing tag
		if tag == "$func$" {
			return s.emit(DOLLAR_QUOTED_FUNCTION)
		}
		return s.emit(DOLLAR_QUOTED_STRING)
	}
	s.cursor = len(s.src)
	// If we get here, we hit EOF before finding the closing tag, e.g. the
	// query was truncated. Emit it as an incomplete string so it is obfuscated.
	return s.emit(INCOMPLETE_STRING)
}

func (s *Lexer) scanPositionalParameter() *Token {
	s.start = s.cursor
	src := s.src
	pos := s.cursor + 2 // consume the dollar sign and the first digit
	for pos < len(src) && src[pos] >= '0' && src[pos] <= '9' {
		pos++
	}
	s.cursor = pos
	return s.emit(POSITIONAL_PARAMETER)
}

func (s *Lexer) scanBindParameter() *Token {
	s.start = s.cursor
	ch := s.nextBy(2) // consume the (colon|at sign) and the char
	for {
		if !isAlphaNumeric(ch) {
			break
		}
		ch = s.next()
	}
	return s.emit(BIND_PARAMETER)
}

func (s *Lexer) scanSystemVariable() *Token {
	s.start = s.cursor
	ch := s.nextBy(2) // consume @@
	// Must be followed by at least one alphanumeric character
	if !isAlphaNumeric(ch) {
		return s.emit(ERROR)
	}
	for isAlphaNumeric(ch) {
		ch = s.next()
	}
	return s.emit(SYSTEM_VARIABLE)
}

func (s *Lexer) scanUnknown() *Token {
	// When we see an unknown token, we advance the cursor by the full rune length.
	// This is important for multi-byte UTF-8 characters (e.g., full-width punctuation)
	// to avoid splitting them into separate byte tokens.
	s.start = s.cursor
	_, size := utf8.DecodeRuneInString(s.src[s.cursor:])
	s.cursor += size
	return s.emit(UNKNOWN)
}

// Modify emit function to use positions and maintain links
func (s *Lexer) emit(t TokenType) *Token {
	tok := &s.token
	tok.Type = t
	tok.Value = s.src[s.start:s.cursor]
	tok.isTableIndicator = s.isTableIndicator
	tok.commandIdx = 0
	tok.hasDigits = s.hasDigits
	tok.hasQuotes = s.hasQuotes
	tok.isSimpleIdentifier = s.isSimpleIdentifier

	// Reset lexer state
	s.start = s.cursor
	s.isTableIndicator = false
	s.hasDigits = false
	s.isSimpleIdentifier = false

	return tok
}
