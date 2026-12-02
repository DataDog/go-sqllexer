//go:build formalverify

package sqllexer

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

var allDBMS = []DBMSType{
	"",
	DBMSPostgres,
	DBMSMySQL,
	DBMSSQLServer,
	DBMSOracle,
	DBMSDB2,
	DBMSSnowflake,
}

func dbmsLabel(d DBMSType) string {
	if d == "" {
		return "default"
	}
	return string(d)
}

func scanAll(input string, dbms DBMSType) (tokens []Token, finalCursor int, panicking any) {
	defer func() {
		if r := recover(); r != nil {
			panicking = r
		}
	}()
	lexer := New(input, WithDBMS(dbms))
	maxSteps := len(input) + 2
	for step := 0; step < maxSteps; step++ {
		before := lexer.cursor
		tok := lexer.Scan()
		if tok.Type == EOF {
			return tokens, lexer.cursor, nil
		}
		if lexer.cursor <= before {
			return tokens, lexer.cursor, fmt.Sprintf("cursor stalled at %d -> %d on token {%v %q}", before, lexer.cursor, tok.Type, tok.Value)
		}
		if lexer.cursor > len(input) {
			return tokens, lexer.cursor, fmt.Sprintf("cursor out of bounds %d > %d on token {%v %q}", lexer.cursor, len(input), tok.Type, tok.Value)
		}
		if tok.Type != QUOTED_IDENT && tok.hasQuotes && !(dbms == DBMSMySQL && tok.Type == ERROR) {
			return tokens, lexer.cursor, fmt.Sprintf("token {%v %q} leaked hasQuotes=true", tok.Type, tok.Value)
		}
		tokens = append(tokens, *tok)
	}
	return tokens, lexer.cursor, fmt.Sprintf("exceeded max steps %d (non-termination)", maxSteps)
}

func stripASCIIWhitespace(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ', '\t', '\n', '\r':
			continue
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func checkLosslessPartition(input string, dbms DBMSType, tokens []Token) error {
	var joined strings.Builder
	joined.Grow(len(input))
	for _, tok := range tokens {
		joined.WriteString(tok.Value)
	}
	got := joined.String()
	if got == input {
		return nil
	}
	if dbms == DBMSMySQL && stripASCIIWhitespace(got) == stripASCIIWhitespace(input) {
		return nil
	}
	return fmt.Errorf("concatenated tokens %q != input %q", got, input)
}

func enumerateStrings(alphabet []string, minLen, maxLen int, fn func(string)) {
	var rec func(depth, target int, buf []string)
	rec = func(depth, target int, buf []string) {
		if depth == target {
			fn(strings.Join(buf, ""))
			return
		}
		for _, sym := range alphabet {
			buf[depth] = sym
			rec(depth+1, target, buf)
		}
	}
	for l := minLen; l <= maxLen; l++ {
		rec(0, l, make([]string, l))
	}
}

func TestFormalVerifyExhaustiveBytes(t *testing.T) {
	t.Run("All256SingleBytes", func(t *testing.T) {
		var buf [1]byte
		for b := 0; b < 256; b++ {
			buf[0] = byte(b)
			s := string(buf[:])
			for _, dbms := range allDBMS {
				tokens, cursor, problem := scanAll(s, dbms)
				if problem != nil {
					t.Fatalf("dbms=%s byte=0x%02x: %v", dbmsLabel(dbms), b, problem)
				}
				if cursor != 1 {
					t.Fatalf("dbms=%s byte=0x%02x: EOF at cursor=%d != 1", dbmsLabel(dbms), b, cursor)
				}
				if err := checkLosslessPartition(s, dbms, tokens); err != nil {
					t.Fatalf("dbms=%s byte=0x%02x: %v", dbmsLabel(dbms), b, err)
				}
			}
		}
	})

	t.Run("All65536BytePairs", func(t *testing.T) {
		var failCount int
		var firstFail string
		var buf [2]byte
		for b0 := 0; b0 < 256; b0++ {
			buf[0] = byte(b0)
			for b1 := 0; b1 < 256; b1++ {
				buf[1] = byte(b1)
				s := string(buf[:])
				for _, dbms := range allDBMS {
					tokens, cursor, problem := scanAll(s, dbms)
					if problem != nil {
						failCount++
						if firstFail == "" {
							firstFail = fmt.Sprintf("dbms=%s pair=(0x%02x,0x%02x) %q: %v", dbmsLabel(dbms), b0, b1, s, problem)
						}
						continue
					}
					if cursor != 2 {
						failCount++
						if firstFail == "" {
							firstFail = fmt.Sprintf("dbms=%s pair=(0x%02x,0x%02x) %q: cursor=%d != 2", dbmsLabel(dbms), b0, b1, s, cursor)
						}
						continue
					}
					if err := checkLosslessPartition(s, dbms, tokens); err != nil {
						failCount++
						if firstFail == "" {
							firstFail = fmt.Sprintf("dbms=%s pair=(0x%02x,0x%02x) %q: %v", dbmsLabel(dbms), b0, b1, s, err)
						}
					}
				}
			}
		}
		if failCount > 0 {
			t.Errorf("2-byte pair sweep failed on %d cases; minimal counterexample: %s", failCount, firstFail)
		}
	})

	t.Run("AutoDiscoveredEquivalenceClasses_Len3", func(t *testing.T) {
		contexts := []string{"", "'", `"`, "`", `\`, "-", "/", "$", "=", "a", "0", "q'"}
		sigToRep := make(map[string]byte)
		var reps []string
		for b := 1; b < 256; b++ {
			var sig strings.Builder
			for _, dbms := range allDBMS {
				for _, ctx := range contexts {
					s := ctx + string([]byte{byte(b)}) + "x"
					toks, cursor, problem := scanAll(s, dbms)
					if problem != nil {
						sig.WriteString("P|")
						continue
					}
					fmt.Fprintf(&sig, "%d:", cursor)
					for _, tok := range toks {
						fmt.Fprintf(&sig, "%d/%d,", tok.Type, len(tok.Value))
					}
					sig.WriteByte('|')
				}
			}
			key := sig.String()
			if _, exists := sigToRep[key]; !exists {
				sigToRep[key] = byte(b)
				reps = append(reps, string([]byte{byte(b)}))
			}
		}
		t.Logf("Auto-discovered %d distinct non-NUL byte equivalence classes across 7 DBMS x %d contexts", len(reps), len(contexts))

		if len(reps) > 50 {
			t.Fatalf("unexpectedly high number of byte equivalence classes (%d); review lexer dispatch", len(reps))
		}
		var failCount int
		var firstFail string
		enumerateStrings(reps, 3, 3, func(s string) {
			for _, dbms := range allDBMS {
				tokens, cursor, problem := scanAll(s, dbms)
				if problem != nil {
					failCount++
					if firstFail == "" {
						firstFail = fmt.Sprintf("dbms=%s input=%q: %v", dbmsLabel(dbms), s, problem)
					}
					continue
				}
				if cursor != len(s) {
					failCount++
					if firstFail == "" {
						firstFail = fmt.Sprintf("dbms=%s input=%q: cursor=%d != %d", dbmsLabel(dbms), s, cursor, len(s))
					}
					continue
				}
				if err := checkLosslessPartition(s, dbms, tokens); err != nil {
					failCount++
					if firstFail == "" {
						firstFail = fmt.Sprintf("dbms=%s input=%q: %v", dbmsLabel(dbms), s, err)
					}
				}
			}
		})
		if failCount > 0 {
			t.Errorf("Auto-discovered equivalence-class len-3 sweep failed on %d cases; minimal counterexample: %s", failCount, firstFail)
		}
	})

	t.Run("CoreDelimiters_Len1to4", func(t *testing.T) {
		alphabet := []string{
			"'", `"`, "`", `\`, "$", "-", "/", "*", "#", "=",
			":", ".", "0", "q", "\xff",
		}
		var firstFail string
		var failCount int
		enumerateStrings(alphabet, 1, 4, func(s string) {
			for _, dbms := range allDBMS {
				tokens, cursor, problem := scanAll(s, dbms)
				if problem != nil {
					failCount++
					if firstFail == "" {
						firstFail = fmt.Sprintf("dbms=%s input=%q: %v", dbmsLabel(dbms), s, problem)
					}
					continue
				}
				if cursor != len(s) {
					failCount++
					if firstFail == "" {
						firstFail = fmt.Sprintf("dbms=%s input=%q: cursor=%d != len=%d", dbmsLabel(dbms), s, cursor, len(s))
					}
					continue
				}
				if err := checkLosslessPartition(s, dbms, tokens); err != nil {
					failCount++
					if firstFail == "" {
						firstFail = fmt.Sprintf("dbms=%s input=%q: %v", dbmsLabel(dbms), s, err)
					}
				}
			}
		})
		if failCount > 0 {
			t.Errorf("Core delimiter len 1..4 sweep failed on %d cases; minimal counterexample: %s", failCount, firstFail)
		}
	})

	t.Run("FullAlphabetWithNUL_Len1to3", func(t *testing.T) {
		alphabet := []string{
			"'", `"`, "`", `\`, "$", "-", "/", "*", "#", "=",
			"@", ":", ".", "0", "a", "q", " ", "(", "\x00", "\xff",
		}
		var firstFail string
		var failCount int
		enumerateStrings(alphabet, 1, 3, func(s string) {
			for _, dbms := range allDBMS {
				tokens, cursor, problem := scanAll(s, dbms)
				if problem != nil {
					failCount++
					if firstFail == "" {
						firstFail = fmt.Sprintf("dbms=%s input=%q: %v", dbmsLabel(dbms), s, problem)
					}
					continue
				}
				if cursor != len(s) {
					failCount++
					if firstFail == "" {
						firstFail = fmt.Sprintf("dbms=%s input=%q: EOF at cursor=%d != len=%d", dbmsLabel(dbms), s, cursor, len(s))
					}
					continue
				}
				if err := checkLosslessPartition(s, dbms, tokens); err != nil {
					failCount++
					if firstFail == "" {
						firstFail = fmt.Sprintf("dbms=%s input=%q: %v", dbmsLabel(dbms), s, err)
					}
				}
			}
		})
		if failCount > 0 {
			t.Errorf("NUL-inclusive len 1..3 sweep failed on %d cases; minimal counterexample: %s", failCount, firstFail)
		}
	})

	t.Run("UnicodeCategoriesAndMalformedUTF8", func(t *testing.T) {
		validUnicodeSamples := []struct {
			name string
			sym  string
		}{
			{"Lu_LatinUpper", "É"},
			{"Ll_LatinLower", "é"},
			{"Lt_Titlecase", "ǅ"},
			{"Lm_ModifierLetter", "ʰ"},
			{"Lo_CJK", "世"},
			{"Nd_ArabicDigit", "٠"},
			{"Nl_RomanNumeral", "Ⅰ"},
			{"No_Superscript", "²"},
			{"Pc_Undertie", "‿"},
			{"Pd_EmDash", "—"},
			{"Ps_FullwidthLParen", "（"},
			{"Pe_FullwidthRParen", "）"},
			{"Po_FullwidthComma", "，"},
			{"Sm_PlusMinus", "±"},
			{"Sc_Euro", "€"},
			{"So_Emoji", "🔥"},
			{"Zs_NBSP", "\u00a0"},
			{"Zl_LineSep", "\u2028"},
			{"Zp_ParaSep", "\u2029"},
			{"Cc_VerticalTab", "\x0b"},
			{"Cc_FormFeed", "\x0c"},
			{"Cf_ZWSP", "\u200b"},
			{"Cf_BOM", "\ufeff"},
			{"Mn_CombiningAcute", "\u0301"},
		}

		wrappers := []struct {
			name string
			wrap func(string) string
		}{
			{"standalone", func(u string) string { return u }},
			{"in_ident", func(u string) string { return "SELECT a" + u + "b FROM t" }},
			{"start_ident_func", func(u string) string { return "SELECT " + u + "(1) FROM t" }},
			{"in_double_quote", func(u string) string { return `SELECT "a` + u + `b" FROM t` }},
			{"in_single_quote", func(u string) string { return `SELECT 'a` + u + `b' FROM t` }},
			{"in_dollar_tag", func(u string) string { return "SELECT $" + u + "$secret$" + u + "$" }},
			{"in_oracle_alt_quote", func(u string) string { return "SELECT q'" + u + "secret" + u + "'" }},
			{"in_comment", func(u string) string { return "/* " + u + " */ SELECT 1" }},
			{"in_mysql_spaced_ident", func(u string) string { return "SELECT a . " + u + " FROM t" }},
		}

		var splitFails []string
		for _, sample := range validUnicodeSamples {
			for _, w := range wrappers {
				input := w.wrap(sample.sym)
				for _, dbms := range allDBMS {
					tokens, cursor, problem := scanAll(input, dbms)
					if problem != nil {
						splitFails = append(splitFails, fmt.Sprintf("[dbms=%s %s/%s]: %v", dbmsLabel(dbms), sample.name, w.name, problem))
						continue
					}
					if cursor != len(input) {
						splitFails = append(splitFails, fmt.Sprintf("[dbms=%s %s/%s]: cursor=%d != len=%d", dbmsLabel(dbms), sample.name, w.name, cursor, len(input)))
						continue
					}
					if err := checkLosslessPartition(input, dbms, tokens); err != nil {
						splitFails = append(splitFails, fmt.Sprintf("[dbms=%s %s/%s]: %v", dbmsLabel(dbms), sample.name, w.name, err))
						continue
					}
					for i, tok := range tokens {
						if !utf8.ValidString(tok.Value) {
							splitFails = append(splitFails, fmt.Sprintf("[dbms=%s %s/%s] valid UTF-8 split into invalid token[%d] {%v %q} from %q",
								dbmsLabel(dbms), sample.name, w.name, i, tok.Type, tok.Value, input))
							break
						}
					}
				}
			}
		}
		if len(splitFails) > 0 {
			t.Errorf("Unicode UTF-8 integrity failed on %d cases (showing up to 8):\n  %s",
				len(splitFails), strings.Join(splitFails[:min(8, len(splitFails))], "\n  "))
		}

		malformed := []string{
			"\x80",
			"\xc2",
			"\xe4\xb8",
			"\xf0\x9f\x94",
			"\xc0\xaf",
			"\xed\xa0\x80",
			"\xff",
			"SELECT 'a\xe4\xb8' FROM t",
			"SELECT \"a\xe4\xb8\" FROM t",
			"SELECT a\xff FROM t",
			"SELECT $\xff$x$\xff$",
			"SELECT q'\xff'x' FROM t",
		}
		for _, m := range malformed {
			for _, dbms := range allDBMS {
				tokens, cursor, problem := scanAll(m, dbms)
				if problem != nil {
					t.Errorf("malformed UTF-8 [dbms=%s] %q: %v", dbmsLabel(dbms), m, problem)
				} else if cursor != len(m) {
					t.Errorf("malformed UTF-8 [dbms=%s] %q: cursor=%d != len=%d", dbmsLabel(dbms), m, cursor, len(m))
				} else if err := checkLosslessPartition(m, dbms, tokens); err != nil {
					t.Errorf("malformed UTF-8 [dbms=%s] %q: %v", dbmsLabel(dbms), m, err)
				}
			}
		}
	})
}

type normControlState struct {
	readFirst          bool
	inLeadParen        bool
	foundLeadParen     bool
	standaloneParen    bool
	hasCmdInLead       bool
	parenDepth         uint8
	hasPendingAlias    bool
	aliasParenDepth    uint8
	inCast             bool
	groupable          bool
	skippedComma       bool
	skippedPlaceholder bool
	hasColon           bool
	beforeColonType    TokenType
	inTableList        bool
	lastTokType        TokenType
	lastTokClass       uint8
}

func classifyTokenValue(v string) uint8 {
	switch strings.ToUpper(v) {
	case "":
		return 0
	case "(":
		return 1
	case ")":
		return 2
	case "[":
		return 3
	case "]":
		return 4
	case ",":
		return 5
	case ";":
		return 6
	case "?":
		return 7
	case "CAST":
		return 8
	case "MATERIALIZED":
		return 9
	case "+":
		return 10
	case ":":
		return 11
	default:
		return 12
	}
}

func capUint8(n int, limit uint8) uint8 {
	if n < 0 {
		return 0
	}
	if n > int(limit) {
		return limit
	}
	return uint8(n)
}

func runNormalizerAndExtractState(sql string, obf *Obfuscator, norm *Normalizer) (string, *StatementMetadata, normControlState, error) {
	lexer := New(sql)
	var b strings.Builder
	b.Grow(len(sql))
	meta := &metadataSet{
		tablesSet:     map[string]struct{}{},
		commentsSet:   map[string]struct{}{},
		commandsSet:   map[string]struct{}{},
		proceduresSet: map[string]struct{}{},
	}
	stmtMeta := &StatementMetadata{
		Tables:     []string{},
		Comments:   []string{},
		Commands:   []string{},
		Procedures: []string{},
	}

	var gp groupablePlaceholder
	var hs headState
	var cc colonContext
	var ctes map[string]bool
	var inTableList bool
	var inCTEList bool
	var cteParenDepth int
	var lastValueToken *LastValueToken
	var ec extractContext

	for {
		token := lexer.Scan()
		obf.ObfuscateTokenValue(token, lastValueToken)
		ec.maybeReplaceExtractField(token)
		ec.update(token)
		if norm.shouldCollectMetadata() {
			norm.collectMetadata(token, lastValueToken, meta, stmtMeta, &ctes, &inTableList, &inCTEList, &cteParenDepth)
		}
		if token.Type == EOF {
			st := normControlState{
				readFirst:       hs.readFirstNonSpaceNonComment,
				inLeadParen:     hs.inLeadingParenthesesExpression,
				foundLeadParen:  hs.foundLeadingExpressionInParentheses,
				standaloneParen: hs.standaloneExpressionInParentheses,
				hasCmdInLead:    hs.hasCommandInLeadingParentheses,
				parenDepth:      capUint8(hs.parenthesesDepth, 3),
				hasPendingAlias: hs.pendingAlias != "",
				aliasParenDepth: capUint8(hs.aliasParenDepth, 3),
				inCast:             hs.inCastParens(),
				groupable:          gp.groupable,
				skippedComma:       gp.skippedComma,
				skippedPlaceholder: gp.skippedPlaceholder,
				hasColon:           cc.hasColon,
				beforeColonType: cc.tokenTypeBeforeColon,
				inTableList:     inTableList,
			}
			if lastValueToken != nil {
				st.lastTokType = lastValueToken.Type
				st.lastTokClass = classifyTokenValue(lastValueToken.Value)
			}
			norm.normalizeSQL(token, lastValueToken, &b, &gp, &hs, &cc)
			stmtMeta.Size = meta.size
			return norm.trimNormalizedSQL(b.String()), stmtMeta, st, nil
		}
		norm.normalizeSQL(token, lastValueToken, &b, &gp, &hs, &cc)
		if isValueToken(token) {
			lastValueToken = token.getLastValueToken()
		}
	}
}

func TestFormalVerifyNormalizerBFS(t *testing.T) {
	t.Run("ReachableControlStateSpace", func(t *testing.T) {
		vocab := []string{"(", ")", ",", ";", "SELECT", "AS", "CAST", `"MATERIALIZED"`, "1", "a", "+"}
		obf := NewObfuscator()
		normNoMeta := NewNormalizer(WithKeepSQLAlias(false))
		normAllMeta := NewNormalizer(
			WithKeepSQLAlias(false),
			WithCollectTables(true),
			WithCollectCommands(true),
			WithCollectComments(true),
			WithCollectProcedures(true),
		)

		type bfsStateKey struct {
			noMeta  normControlState
			allMeta normControlState
			outTail byte
		}
		lastNonSpace := func(s string) byte {
			for i := len(s) - 1; i >= 0; i-- {
				if s[i] != ' ' {
					return s[i]
				}
			}
			return 0
		}

		const maxDepth = 10
		const maxStates = 15000

		type node struct {
			seq []string
		}
		visited := make(map[bfsStateKey]struct{}, maxStates)
		queue := make([]node, 0, maxStates)
		queue = append(queue, node{seq: nil})

		var (
			transitionsChecked int
			maxDepthReached    int
			metaImpurityCount  int
			metaImpurityEx     string
			metaSizeCount      int
			metaSizeEx         string
			strayCommaCount    int
			strayCommaEx       string
			danglingCommaCount int
			danglingCommaEx    string
			mergedArgCount     int
			mergedArgEx        string
		)

		for head := 0; head < len(queue) && len(visited) < maxStates; head++ {
			cur := queue[head]
			if len(cur.seq) >= maxDepth {
				continue
			}
			for _, tok := range vocab {
				nextSeq := make([]string, len(cur.seq)+1)
				copy(nextSeq, cur.seq)
				nextSeq[len(cur.seq)] = tok
				if len(nextSeq) > maxDepthReached {
					maxDepthReached = len(nextSeq)
				}
				transitionsChecked++

				sql := strings.Join(nextSeq, " ")
				gotNoMeta, _, stNoMeta, err1 := runNormalizerAndExtractState(sql, obf, normNoMeta)
				gotAllMeta, meta, stAllMeta, err2 := runNormalizerAndExtractState(sql, obf, normAllMeta)
				if err1 != nil || err2 != nil {
					t.Fatalf("unexpected error on %q: %v %v", sql, err1, err2)
				}

				if gotNoMeta != gotAllMeta {
					metaImpurityCount++
					if metaImpurityEx == "" {
						metaImpurityEx = fmt.Sprintf("depth=%d input=%q: withoutMeta=%q vs withMeta=%q", len(nextSeq), sql, gotNoMeta, gotAllMeta)
					}
				}

				if err := checkMetadataAccounting(meta); err != nil {
					metaSizeCount++
					if metaSizeEx == "" {
						metaSizeEx = fmt.Sprintf("depth=%d input=%q: %v", len(nextSeq), sql, err)
					}
				}

				if !hasTopLevelComma(nextSeq) && strings.HasPrefix(gotNoMeta, ",") {
					strayCommaCount++
					if strayCommaEx == "" {
						strayCommaEx = fmt.Sprintf("depth=%d input=%q -> output=%q", len(nextSeq), sql, gotNoMeta)
					}
				}

				if !strings.Contains(sql, ", )") && !strings.Contains(sql, "AS )") && !strings.Contains(sql, ", AS") && strings.Contains(gotNoMeta, ", )") {
					danglingCommaCount++
					if danglingCommaEx == "" {
						danglingCommaEx = fmt.Sprintf("depth=%d input=%q -> output=%q", len(nextSeq), sql, gotNoMeta)
					}
				}

				if strings.Contains(sql, ", 1 + 1") && !strings.Contains(gotNoMeta, ",") && strings.Contains(gotNoMeta, "? + ?") {
					mergedArgCount++
					if mergedArgEx == "" {
						mergedArgEx = fmt.Sprintf("depth=%d input=%q -> output=%q", len(nextSeq), sql, gotNoMeta)
					}
				}

				key := bfsStateKey{
					noMeta:  stNoMeta,
					allMeta: stAllMeta,
					outTail: lastNonSpace(gotNoMeta),
				}
				if _, seen := visited[key]; !seen {
					visited[key] = struct{}{}
					queue = append(queue, node{seq: nextSeq})
				}
			}
		}

		t.Logf("BFS explored %d unique normalizer control states across %d transitions (max depth %d)",
			len(visited), transitionsChecked, maxDepthReached)

		if metaImpurityCount > 0 {
			t.Errorf("BFS metadata-collection purity violated %d times; shortest counterexample: %s", metaImpurityCount, metaImpurityEx)
		}
		if metaSizeCount > 0 {
			t.Errorf("BFS metadata accounting violated %d times; shortest counterexample: %s", metaSizeCount, metaSizeEx)
		}
		if strayCommaCount > 0 {
			t.Errorf("BFS buffer routing violated %d times; shortest counterexample: %s", strayCommaCount, strayCommaEx)
		}
		if danglingCommaCount > 0 {
			t.Errorf("BFS placeholder grouping invented ', )' %d times; shortest counterexample: %s", danglingCommaCount, danglingCommaEx)
		}
		if mergedArgCount > 0 {
			t.Errorf("BFS placeholder grouping merged separate args %d times; shortest counterexample: %s", mergedArgCount, mergedArgEx)
		}
	})

	t.Run("DollarFuncDBMSHomomorphism", func(t *testing.T) {
		norm := NewNormalizer()
		cases := []struct {
			dbms DBMSType
			body string
		}{
			{DBMSPostgres, `SELECT * FROM t WHERE x LIKE '%a%' ESCAPE '\' /*cmt*/ AND y = 'v'`},
			{DBMSMySQL, "SELECT * FROM `db` . `tbl` WHERE id = 1"},
		}
		for _, tc := range cases {
			innerWant, _, err := norm.Normalize(tc.body, WithDBMS(tc.dbms))
			if err != nil {
				t.Fatalf("dbms=%s inner err: %v", dbmsLabel(tc.dbms), err)
			}
			wrapped := "SELECT $func$" + tc.body + "$func$"
			got, _, err := norm.Normalize(wrapped, WithDBMS(tc.dbms))
			if err != nil {
				t.Fatalf("dbms=%s wrapped err: %v", dbmsLabel(tc.dbms), err)
			}
			want := "SELECT $func$" + innerWant + "$func$"
			if got != want {
				t.Errorf("dbms=%s: got=%q want=%q", dbmsLabel(tc.dbms), got, want)
			}
		}
	})

	t.Run("CastParensDepth64Boundary", func(t *testing.T) {
		norm := NewNormalizer(WithKeepSQLAlias(false))
		for _, innerDepth := range []int{61, 62, 63, 64, 65, 70} {
			inner := strings.Repeat("(", innerDepth) + "x AS alias" + strings.Repeat(")", innerDepth)
			q := fmt.Sprintf("SELECT CAST(%s AS integer) AS outer_alias FROM t", inner)
			got, _, err := norm.Normalize(q)
			if err != nil {
				t.Fatalf("innerDepth=%d err: %v", innerDepth, err)
			}
			if !strings.Contains(got, "AS integer") {
				t.Errorf("innerDepth=%d: outer CAST lost 'AS integer' after crossing depth 64: %q", innerDepth, got)
			}
			if strings.Contains(got, "outer_alias") || strings.Contains(got, "alias") {
				t.Errorf("innerDepth=%d: alias was not stripped outside CAST: %q", innerDepth, got)
			}
		}

		q63 := "SELECT " + strings.Repeat("(", 62) + "CAST(x AS integer)" + strings.Repeat(")", 62)
		got63, _, err := norm.Normalize(q63)
		if err != nil {
			t.Fatalf("depth 63 err: %v", err)
		}
		if !strings.Contains(got63, "AS integer") {
			t.Errorf("CAST at depth 63 lost 'AS integer': %q", got63)
		}
	})
}

func hasTopLevelComma(seq []string) bool {
	depth := 0
	for _, tok := range seq {
		switch tok {
		case "(":
			depth++
		case ")":
			if depth > 0 {
				depth--
			}
		case ",":
			if depth == 0 {
				return true
			}
		}
	}
	return false
}

func checkMetadataAccounting(meta *StatementMetadata) error {
	if meta == nil {
		return fmt.Errorf("nil metadata")
	}
	checkSlice := func(name string, xs []string) (int, error) {
		seen := make(map[string]struct{}, len(xs))
		sum := 0
		for _, s := range xs {
			if _, dup := seen[s]; dup {
				return 0, fmt.Errorf("duplicate entry %q in %s", s, name)
			}
			seen[s] = struct{}{}
			sum += len(s)
		}
		return sum, nil
	}
	total := 0
	for _, entry := range []struct {
		name string
		xs   []string
	}{
		{"Tables", meta.Tables},
		{"Comments", meta.Comments},
		{"Commands", meta.Commands},
		{"Procedures", meta.Procedures},
	} {
		n, err := checkSlice(entry.name, entry.xs)
		if err != nil {
			return err
		}
		total += n
	}
	if meta.Size != total {
		return fmt.Errorf("Size=%d != sum(%d) for %+v", meta.Size, total, *meta)
	}
	return nil
}

func TestFormalVerifyISPredicateOracle(t *testing.T) {
	vocab := []string{"x", "is", "not", "distinct", "true", "false", "null", "/*c*/"}
	obf := NewObfuscator(
		WithReplaceBoolean(true),
		WithReplaceNull(true),
		WithKeepISPredicate(true),
	)
	norm := NewNormalizer()

	oracleObfuscate := func(seq []string) string {
		state := 0
		out := make([]string, len(seq))
		for i, tok := range seq {
			if tok == "/*c*/" {
				out[i] = tok
				continue
			}
			switch tok {
			case "is":
				state = 1
				out[i] = tok
			case "not":
				if state == 1 {
					state = 2
				} else {
					state = 0
				}
				out[i] = tok
			case "true", "false", "null":
				if state == 1 || state == 2 {
					out[i] = strings.ToUpper(tok)
				} else {
					out[i] = "?"
				}
				state = 0
			default:
				state = 0
				out[i] = tok
			}
		}
		return strings.Join(out, " ")
	}

	var failCount int
	var firstFail string
	var rec func(depth, target int, seq []string)
	rec = func(depth, target int, seq []string) {
		if depth == target {
			input := strings.Join(seq, " ")
			wantObf := oracleObfuscate(seq)
			gotObf := obf.Obfuscate(input, WithDBMS(DBMSPostgres))
			if gotObf != wantObf {
				failCount++
				if firstFail == "" {
					firstFail = fmt.Sprintf("Obfuscate(%q): got %q, want %q", input, gotObf, wantObf)
				}
				return
			}
			wantNorm, _, err1 := norm.Normalize(wantObf, WithDBMS(DBMSPostgres))
			gotNorm, _, err2 := ObfuscateAndNormalize(input, obf, norm, WithDBMS(DBMSPostgres))
			if err1 != nil || err2 != nil || gotNorm != wantNorm {
				failCount++
				if firstFail == "" {
					firstFail = fmt.Sprintf("ObfuscateAndNormalize(%q): got %q (err=%v), want %q (err=%v)", input, gotNorm, err2, wantNorm, err1)
				}
			}
			return
		}
		for _, tok := range vocab {
			seq[depth] = tok
			rec(depth+1, target, seq)
		}
	}

	for l := 1; l <= 5; l++ {
		rec(0, l, make([]string, l))
	}
	if failCount > 0 {
		t.Errorf("PostgreSQL IS predicate oracle failed on %d sequences; minimal counterexample: %s", failCount, firstFail)
	}

	obfOff := NewObfuscator(WithReplaceBoolean(true), WithReplaceNull(true), WithKeepISPredicate(false))
	probe := "SELECT x IS TRUE, y IS NOT FALSE, z IS NULL, w IS DISTINCT FROM TRUE"
	for _, dbms := range allDBMS {
		if dbms == DBMSPostgres {
			continue
		}
		if got, want := obf.Obfuscate(probe, WithDBMS(dbms)), obfOff.Obfuscate(probe, WithDBMS(dbms)); got != want {
			t.Errorf("non-PostgreSQL dbms=%s altered by KeepISPredicate: got=%q want=%q", dbmsLabel(dbms), got, want)
		}
	}
}

func TestFormalVerifyPipelineLaws(t *testing.T) {
	t.Run("RealSQLCorpusLaws", func(t *testing.T) {
		type corpusEntry struct {
			path  string
			dbms  DBMSType
			input string
		}
		var corpus []corpusEntry

		err := fs.WalkDir(testdata, "testdata", func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || filepath.Ext(path) != ".json" {
				return nil
			}
			parts := strings.Split(path, "/")
			if len(parts) < 3 {
				return nil
			}
			dbms := DBMSType(parts[1])
			raw, err := testdata.ReadFile(path)
			if err != nil {
				return err
			}
			var tc testcase
			if err := json.Unmarshal(raw, &tc); err != nil {
				return fmt.Errorf("unmarshal %s: %w", path, err)
			}
			corpus = append(corpus, corpusEntry{
				path:  path,
				dbms:  dbms,
				input: tc.Input,
			})
			return nil
		})
		if err != nil {
			t.Fatalf("walk testdata: %v", err)
		}
		if len(corpus) == 0 {
			t.Fatal("expected non-empty testdata corpus")
		}
		t.Logf("Loaded %d real-world SQL queries from testdata/", len(corpus))

		checkDelimsBalanced := func(sql string, dbms DBMSType) bool {
			pDepth, bDepth := 0, 0
			lexer := New(sql, WithDBMS(dbms))
			for {
				tok := lexer.Scan()
				if tok.Type == EOF {
					break
				}
				if tok.Type == PUNCTUATION {
					switch tok.Value {
					case "(":
						pDepth++
					case ")":
						pDepth--
						if pDepth < 0 {
							return false
						}
					case "[":
						bDepth++
					case "]":
						bDepth--
						if bDepth < 0 {
							return false
						}
					}
				}
			}
			return pDepth == 0 && bDepth == 0
		}

		obf := NewObfuscator(
			WithDollarQuotedFunc(true),
			WithReplaceDigits(true),
			WithReplacePositionalParameter(true),
			WithReplaceBoolean(true),
			WithReplaceNull(true),
		)
		normAll := NewNormalizer(
			WithCollectTables(true),
			WithCollectCommands(true),
			WithCollectComments(true),
			WithCollectProcedures(true),
			WithKeepSQLAlias(false),
		)
		normNone := NewNormalizer(WithKeepSQLAlias(false))

		var (
			lexFails      []string
			idempObfFails []string
			purityFails   []string
			metaFails     []string
			syntaxFails   []string
			pinFails      []string
			truncFails    []string
		)

		pad := "/*" + strings.Repeat("p", 16*1024) + "*/ "

		for _, entry := range corpus {
			tokens, cursor, problem := scanAll(entry.input, entry.dbms)
			if problem != nil {
				lexFails = append(lexFails, fmt.Sprintf("%s: %v", entry.path, problem))
			} else if cursor != len(entry.input) {
				lexFails = append(lexFails, fmt.Sprintf("%s: cursor=%d != len=%d", entry.path, cursor, len(entry.input)))
			} else if err := checkLosslessPartition(entry.input, entry.dbms, tokens); err != nil {
				lexFails = append(lexFails, fmt.Sprintf("%s: %v", entry.path, err))
			}

			o1 := obf.Obfuscate(entry.input, WithDBMS(entry.dbms))
			o2 := obf.Obfuscate(o1, WithDBMS(entry.dbms))
			if o1 != o2 {
				idempObfFails = append(idempObfFails, fmt.Sprintf("%s:\n    o1=%q\n    o2=%q", entry.path, o1, o2))
			}

			_, nMeta, err1 := normAll.Normalize(entry.input, WithDBMS(entry.dbms))
			if err1 != nil {
				t.Fatalf("%s Normalize err: %v", entry.path, err1)
			}
			if err := checkMetadataAccounting(nMeta); err != nil {
				metaFails = append(metaFails, fmt.Sprintf("%s (Normalize): %v", entry.path, err))
			}

			on1, onMeta, err3 := ObfuscateAndNormalize(entry.input, obf, normAll, WithDBMS(entry.dbms))
			if err3 != nil {
				t.Fatalf("%s ObfuscateAndNormalize err: %v", entry.path, err3)
			}
			if err := checkMetadataAccounting(onMeta); err != nil {
				metaFails = append(metaFails, fmt.Sprintf("%s (ObfuscateAndNormalize): %v", entry.path, err))
			}

			onNoMeta, _, err5 := ObfuscateAndNormalize(entry.input, obf, normNone, WithDBMS(entry.dbms))
			if err5 != nil {
				t.Fatalf("%s ObfuscateAndNormalize(noMeta) err: %v", entry.path, err5)
			}
			if on1 != onNoMeta {
				purityFails = append(purityFails, fmt.Sprintf("%s:\n    withMeta=%q\n    noMeta  =%q", entry.path, on1, onNoMeta))
			}

			if checkDelimsBalanced(entry.input, entry.dbms) && !checkDelimsBalanced(on1, entry.dbms) {
				syntaxFails = append(syntaxFails, fmt.Sprintf("%s broke ()/[] balance: out=%q", entry.path, on1))
			}
			if strings.HasPrefix(on1, ",") ||
				(!strings.Contains(entry.input, ",)") && !strings.Contains(entry.input, ", )") && strings.Contains(on1, ", )")) ||
				(!strings.Contains(entry.input, ",]") && !strings.Contains(entry.input, ", ]") && strings.Contains(on1, ", ]")) {
				syntaxFails = append(syntaxFails, fmt.Sprintf("%s invented broken comma syntax: out=%q", entry.path, on1))
			}

			padded := pad + entry.input
			pOut, pMeta, err7 := ObfuscateAndNormalize(padded, obf, normAll, WithDBMS(entry.dbms))
			if err7 != nil {
				t.Fatalf("%s padded err: %v", entry.path, err7)
			}
			if stringSharesMemory(pOut, padded) {
				pinFails = append(pinFails, fmt.Sprintf("%s: SQL output pins padded input", entry.path))
			}
			for _, s := range pMeta.Tables {
				if stringSharesMemory(s, padded) {
					pinFails = append(pinFails, fmt.Sprintf("%s: Table %q pins padded input", entry.path, s))
					break
				}
			}

			n := len(entry.input)
			for k := 1; k <= n; k++ {
				if k > 96 && k < n-32 && k%17 != 0 {
					continue
				}
				prefix := entry.input[:k]
				tToks, tCur, tProb := scanAll(prefix, entry.dbms)
				if tProb != nil || tCur != len(prefix) || checkLosslessPartition(prefix, entry.dbms, tToks) != nil {
					truncFails = append(truncFails, fmt.Sprintf("%s cut=%d: lexer problem=%v cursor=%d/%d", entry.path, k, tProb, tCur, len(prefix)))
					break
				}
				_, tMeta, tErr := ObfuscateAndNormalize(prefix, obf, normAll, WithDBMS(entry.dbms))
				if tErr != nil {
					truncFails = append(truncFails, fmt.Sprintf("%s cut=%d: err=%v", entry.path, k, tErr))
					break
				}
				if mErr := checkMetadataAccounting(tMeta); mErr != nil {
					truncFails = append(truncFails, fmt.Sprintf("%s cut=%d: %v", entry.path, k, mErr))
					break
				}
			}
		}

		report := func(name string, fails []string) {
			if len(fails) > 0 {
				t.Errorf("%s failed on %d/%d testdata queries (showing up to 5):\n  %s",
					name, len(fails), len(corpus), strings.Join(fails[:min(5, len(fails))], "\n  "))
			}
		}
		report("LexerSoundness", lexFails)
		report("ObfuscateIdempotence", idempObfFails)
		report("MetadataCollectionPurity", purityFails)
		report("MetadataAccounting", metaFails)
		report("WorkingSQLSyntax", syntaxFails)
		report("BackingArrayNonPinning", pinFails)
		report("TruncationSafety", truncFails)
	})

	t.Run("SinglePassEqualsTwoPassAndMultiCTEExclusion", func(t *testing.T) {
		obf := NewObfuscator(
			WithReplaceDigits(true),
			WithReplaceBoolean(true),
			WithReplaceNull(true),
			WithReplacePositionalParameter(true),
			WithDollarQuotedFunc(true),
		)
		normKeep := NewNormalizer(WithKeepSQLAlias(true))
		normStrip := NewNormalizer(WithCollectTables(true), WithKeepSQLAlias(false))

		queries := []string{
			`SELECT data->'a'->>'b' FROM orders`,
			`INSERT INTO shipments (status) VALUES ('pending'::shipment_status)`,
			`SELECT a AS "col1" FROM t`,
			`SELECT * FROM dynamic_query('SELECT * FROM users WHERE id = 1') AS t(id integer, name text)`,
			`WITH c AS MATERIALIZED (SELECT 1 AS v) SELECT * FROM c`,
		}
		for _, dbms := range allDBMS {
			for _, q := range queries {
				s1, _, err1 := ObfuscateAndNormalize(q, obf, normKeep, WithDBMS(dbms))
				o1 := obf.Obfuscate(q, WithDBMS(dbms))
				t1, _, err2 := normKeep.Normalize(o1, WithDBMS(dbms))
				if err1 != nil || err2 != nil {
					t.Fatalf("dbms=%s q=%q: %v %v", dbmsLabel(dbms), q, err1, err2)
				}
				if s1 != t1 {
					t.Errorf("singlePass != twoPass [dbms=%s] %q:\n  single=%q\n  two   =%q", dbmsLabel(dbms), q, s1, t1)
				}
				n1, _, err3 := ObfuscateAndNormalize(q, obf, normStrip, WithDBMS(dbms))
				n2, _, err4 := ObfuscateAndNormalize(n1, obf, normStrip, WithDBMS(dbms))
				if err3 != nil || err4 != nil || n1 != n2 {
					t.Errorf("ObfuscateAndNormalize not idempotent [dbms=%s] %q: n1=%q n2=%q", dbmsLabel(dbms), q, n1, n2)
				}
			}
		}

		for nCTEs := 1; nCTEs <= 4; nCTEs++ {
			var defs []string
			for i := 1; i <= nCTEs; i++ {
				src := "real_base"
				if i > 1 {
					src = fmt.Sprintf("cte_%c", 'a'+i-2)
				}
				defs = append(defs, fmt.Sprintf("cte_%c AS (SELECT * FROM %s)", 'a'+i-1, src))
			}
			lastCTE := fmt.Sprintf("cte_%c", 'a'+nCTEs-1)
			q := "WITH " + strings.Join(defs, ", ") + " SELECT * FROM " + lastCTE + " JOIN real_leaf ON " + lastCTE + ".id = real_leaf.id"
			_, meta, err := ObfuscateAndNormalize(q, obf, normStrip, WithDBMS(DBMSPostgres))
			if err != nil {
				t.Fatalf("nCTEs=%d err: %v", nCTEs, err)
			}
			for _, tbl := range meta.Tables {
				if strings.HasPrefix(tbl, "cte_") {
					t.Errorf("nCTEs=%d: CTE %q leaked into Tables=%v", nCTEs, tbl, meta.Tables)
				}
			}
		}
	})

	t.Run("EveryOffsetPrefixNonLeakage", func(t *testing.T) {
		type truncCase struct {
			name   string
			dbms   DBMSType
			query  string
			secret string
		}
		cases := []truncCase{
			{"pg_string", DBMSPostgres, `SELECT * FROM users WHERE pw = 'TOPSECRET99' AND id = 987654`, "TOPSECRET99"},
			{"pg_doubled_quote", DBMSPostgres, `SELECT * FROM users WHERE note = 'Bob''s TOPSECRET99'`, "TOPSECRET99"},
			{"pg_escape_string", DBMSPostgres, `SELECT * FROM users WHERE note = E'Bob\'s TOPSECRET99'`, "TOPSECRET99"},
			{"pg_dollar_empty", DBMSPostgres, `SELECT * FROM users WHERE body = $$TOPSECRET99$$`, "TOPSECRET99"},
			{"pg_dollar_tag", DBMSPostgres, `SELECT * FROM users WHERE body = $tag$TOPSECRET99$tag$`, "TOPSECRET99"},
			{"pg_dollar_unicode_tag", DBMSPostgres, `SELECT * FROM users WHERE body = $é$TOPSECRET99$é$`, "TOPSECRET99"},
			{"pg_dollar_func", DBMSPostgres, `SELECT $func$SELECT * FROM t WHERE pw = 'TOPSECRET99'$func$`, "TOPSECRET99"},
			{"pg_hex_num", DBMSPostgres, `SELECT * FROM users WHERE mask = 0xDEADBEEF`, "DEADBEEF"},
			{"pg_bin_num", DBMSPostgres, `SELECT * FROM users WHERE bits = 0b1011010110`, "10110101"},
			{"pg_oct_num", DBMSPostgres, `SELECT * FROM users WHERE perm = 0o7654321`, "7654321"},
			{"mysql_double_quote", DBMSMySQL, `SELECT * FROM users WHERE pw = "TOPSECRET99"`, "TOPSECRET99"},
			{"mysql_backslash_escape", DBMSMySQL, `SELECT * FROM users WHERE pw = 'a\'TOPSECRET99'`, "TOPSECRET99"},
			{"mysql_hash_comment_then_secret", DBMSMySQL, "SELECT * FROM users # cmt\nWHERE pw = 'TOPSECRET99'", "TOPSECRET99"},
			{"mssql_bracket_and_escape", DBMSSQLServer, `SELECT [pw] FROM [dbo].[users] WHERE col LIKE '%a%' ESCAPE '\' AND pw = 'TOPSECRET99'`, "TOPSECRET99"},
			{"oracle_alt_quote_bracket", DBMSOracle, `SELECT * FROM users WHERE pw = q'[it's TOPSECRET99]'`, "TOPSECRET99"},
			{"oracle_alt_quote_brace", DBMSOracle, `SELECT * FROM users WHERE pw = nq'{a'b TOPSECRET99}'`, "TOPSECRET99"},
			{"db2_backslash_literal", DBMSDB2, `SELECT * FROM users WHERE a = '\' AND pw = 'TOPSECRET99'`, "TOPSECRET99"},
			{"snowflake_stage_and_secret", DBMSSnowflake, `COPY INTO db.sch.tbl FROM @db.sch.stg/path/ WHERE key = 'TOPSECRET99'`, "TOPSECRET99"},
			{"leading_paren_cte_union", DBMSPostgres, `(WITH c AS MATERIALIZED (SELECT CAST(1 AS int), 'TOPSECRET99') SELECT * FROM c) UNION (SELECT 1, 'TOPSECRET99')`, "TOPSECRET99"},
		}
		obf := NewObfuscator(WithDollarQuotedFunc(true))
		norm := NewNormalizer(
			WithCollectTables(true),
			WithCollectCommands(true),
			WithCollectComments(true),
			WithCollectProcedures(true),
		)
		for _, tc := range cases {
			secretIdx := strings.Index(tc.query, tc.secret)
			for k := 1; k <= len(tc.query); k++ {
				prefix := tc.query[:k]
				tokens, cursor, problem := scanAll(prefix, tc.dbms)
				if problem != nil || cursor != len(prefix) || checkLosslessPartition(prefix, tc.dbms, tokens) != nil {
					t.Errorf("%s cut=%d: lexer problem=%v cursor=%d/%d", tc.name, k, problem, cursor, len(prefix))
					break
				}
				gotObf := obf.Obfuscate(prefix, WithDBMS(tc.dbms))
				gotNorm, meta, err := ObfuscateAndNormalize(prefix, obf, norm, WithDBMS(tc.dbms))
				if err != nil || checkMetadataAccounting(meta) != nil {
					t.Errorf("%s cut=%d: err=%v", tc.name, k, err)
					break
				}
				if k >= secretIdx+4 {
					secretPrefix := tc.secret[:min(k-secretIdx, len(tc.secret))]
					if strings.Contains(gotObf, secretPrefix) || strings.Contains(gotNorm, secretPrefix) {
						t.Errorf("%s cut=%d leaked %q: obf=%q norm=%q", tc.name, k, secretPrefix, gotObf, gotNorm)
						break
					}
				}
			}
		}
	})
}

func TestFormalVerifyTokenComposition(t *testing.T) {
	type tokenClass struct {
		name     string
		text     string
		wantType TokenType
		dialects []DBMSType
		isWord   bool
		isOp     bool
		isNum    bool
		isStr    bool
		isCmt    bool
		secret   string
	}

	classes := []tokenClass{
		{name: "command", text: "SELECT", wantType: COMMAND, isWord: true},
		{name: "keyword", text: "FROM", wantType: KEYWORD, isWord: true},
		{name: "boolean", text: "TRUE", wantType: BOOLEAN, isWord: true, secret: "TRUE"},
		{name: "null", text: "NULL", wantType: NULL, isWord: true, secret: "NULL"},
		{name: "ident", text: "col", wantType: IDENT, isWord: true},
		{name: "mysql_intro_utf8", text: "_utf8", wantType: IDENT, dialects: []DBMSType{DBMSMySQL}, isWord: true},
		{name: "mysql_intro_n", text: "N", wantType: IDENT, dialects: []DBMSType{DBMSMySQL}, isWord: true},
		{name: "dquote_ident", text: `"tbl"`, wantType: QUOTED_IDENT, dialects: []DBMSType{"", DBMSPostgres, DBMSSQLServer, DBMSOracle, DBMSDB2, DBMSSnowflake}},
		{name: "backtick_ident", text: "`tbl`", wantType: QUOTED_IDENT, dialects: []DBMSType{DBMSMySQL}},
		{name: "bracket_ident", text: `[tbl]`, wantType: QUOTED_IDENT, dialects: []DBMSType{DBMSSQLServer}},
		{name: "single_str", text: `'SECRET99'`, wantType: STRING, isStr: true, secret: "SECRET99"},
		{name: "mysql_dquote_str", text: `"SECRET99"`, wantType: STRING, dialects: []DBMSType{DBMSMySQL}, isStr: true, secret: "SECRET99"},
		{name: "pg_dollar_str", text: `$$SECRET99$$`, wantType: DOLLAR_QUOTED_STRING, dialects: []DBMSType{DBMSPostgres}, isStr: true, secret: "SECRET99"},
		{name: "oracle_q_str", text: `q'[SECRET99]'`, wantType: STRING, dialects: []DBMSType{DBMSOracle}, isWord: true, isStr: true, secret: "SECRET99"},
		{name: "decimal", text: "987654", wantType: NUMBER, isNum: true, secret: "987654"},
		{name: "neg_num", text: "-42", wantType: NUMBER, isNum: true, secret: "42"},
		{name: "leading_zero_sci", text: "01e987654", wantType: NUMBER, isNum: true, secret: "987654"},
		{name: "hex", text: "0x987654", wantType: NUMBER, isNum: true, secret: "987654"},
		{name: "binary", text: "0b101101", wantType: NUMBER, isNum: true, secret: "101101"},
		{name: "octal", text: "0o765432", wantType: NUMBER, isNum: true, secret: "765432"},
		{name: "at_bind", text: "@p1", wantType: BIND_PARAMETER, dialects: []DBMSType{"", DBMSPostgres, DBMSMySQL, DBMSSQLServer, DBMSOracle, DBMSDB2}},
		{name: "colon_bind", text: ":p1", wantType: BIND_PARAMETER, dialects: []DBMSType{DBMSOracle}},
		{name: "pos_param", text: "$1", wantType: POSITIONAL_PARAMETER},
		{name: "placeholder", text: "?", wantType: OPERATOR},
		{name: "op_eq", text: "=", wantType: OPERATOR, isOp: true},
		{name: "op_gt", text: ">", wantType: OPERATOR, isOp: true},
		{name: "op_plus", text: "+", wantType: OPERATOR, isOp: true},
		{name: "op_div", text: "/", wantType: OPERATOR, isOp: true},
		{name: "op_neq", text: "!=", wantType: OPERATOR, isOp: true},
		{name: "op_cast", text: "::", wantType: OPERATOR, isOp: true},
		{name: "json_arrow", text: "->", wantType: JSON_OP, isOp: true},
		{name: "json_arrow2", text: "->>", wantType: JSON_OP, isOp: true},
		{name: "lparen", text: "(", wantType: PUNCTUATION},
		{name: "rparen", text: ")", wantType: PUNCTUATION},
		{name: "comma", text: ",", wantType: PUNCTUATION},
		{name: "semicolon", text: ";", wantType: PUNCTUATION},
		{name: "multiline_cmt", text: "/*CMT99*/", wantType: MULTILINE_COMMENT, isCmt: true, secret: "CMT99"},
		{name: "line_cmt", text: "--CMT99\n", wantType: COMMENT, isCmt: true, secret: "CMT99"},
		{name: "mysql_hash_cmt", text: "#CMT99\n", wantType: COMMENT, dialects: []DBMSType{DBMSMySQL}, isCmt: true, secret: "CMT99"},
	}

	allowed := func(ds []DBMSType, d DBMSType) bool {
		if len(ds) == 0 {
			return true
		}
		for _, x := range ds {
			if x == d {
				return true
			}
		}
		return false
	}

	mayMerge := func(a, b tokenClass, dbms DBMSType) bool {
		if a.isWord && (b.isWord || b.isNum) && b.name != "neg_num" {
			return true
		}
		if a.isWord && b.name == "lparen" && a.wantType == IDENT {
			return true
		}
		if a.wantType == IDENT && (b.name == "dquote_ident" || b.name == "pg_dollar_str" || b.name == "at_bind" || b.name == "pos_param" || b.name == "placeholder") {
			return true
		}
		if a.isWord && a.wantType != IDENT && (b.name == "at_bind" || b.name == "pos_param" || b.name == "placeholder") {
			return true
		}
		if a.wantType == IDENT && b.name == "mysql_dquote_str" && a.name != "mysql_intro_utf8" && a.name != "mysql_intro_n" {
			return true
		}
		if a.isNum && (b.isNum || b.isWord) && b.name != "neg_num" {
			return true
		}
		if (a.name == "at_bind" || a.name == "colon_bind" || a.name == "pos_param") && (b.isWord || b.isNum) && b.name != "neg_num" {
			return true
		}
		if a.isOp && b.isOp {
			return true
		}
		if a.name == "op_cast" && b.name == "colon_bind" {
			return true
		}
		if a.name == "op_plus" && b.isNum && b.name != "neg_num" {
			return true
		}
		if a.name == "single_str" && b.name == "single_str" {
			return true
		}
		if a.name == "mysql_dquote_str" && b.name == "mysql_dquote_str" {
			return true
		}
		if a.name == "dquote_ident" && b.name == "dquote_ident" {
			return true
		}
		return false
	}

	obf := NewObfuscator(WithReplaceBoolean(true), WithReplaceNull(true))
	norm := NewNormalizer(WithCollectComments(true))

	t.Run("AdjacentTokenPairLaw", func(t *testing.T) {
		var fails []string
		for _, dbms := range allDBMS {
			for _, a := range classes {
				if !allowed(a.dialects, dbms) {
					continue
				}
				for _, b := range classes {
					if !allowed(b.dialects, dbms) || mayMerge(a, b, dbms) {
						continue
					}
					pair := a.text + b.text
					toksA, _, errA := scanAll(a.text, dbms)
					toksB, _, errB := scanAll(b.text, dbms)
					toksAB, _, errAB := scanAll(pair, dbms)
					if errA != nil || errB != nil || errAB != nil {
						fails = append(fails, fmt.Sprintf("[dbms=%s %s+%s] scan err: %v %v %v", dbmsLabel(dbms), a.name, b.name, errA, errB, errAB))
						continue
					}
					wantLen := len(toksA) + len(toksB)
					matched := len(toksAB) == wantLen
					if matched {
						for i, w := range toksA {
							if toksAB[i].Type != w.Type || toksAB[i].Value != w.Value {
								matched = false
								break
							}
						}
					}
					if matched {
						for i, w := range toksB {
							g := toksAB[len(toksA)+i]
							if g.Type != w.Type || g.Value != w.Value {
								matched = false
								break
							}
						}
					}
					if !matched {
						fails = append(fails, fmt.Sprintf("[dbms=%s %s+%s] %q: Scan(A+B)=%d toks != Scan(A)++Scan(B)=%d toks",
							dbmsLabel(dbms), a.name, b.name, pair, len(toksAB), wantLen))
						continue
					}
					if b.secret != "" && !b.isCmt {
						gotObf := obf.Obfuscate(pair, WithDBMS(dbms))
						if strings.Contains(gotObf, b.secret) {
							fails = append(fails, fmt.Sprintf("[dbms=%s %s+%s] Obfuscate(%q) leaked %q -> %q",
								dbmsLabel(dbms), a.name, b.name, pair, b.secret, gotObf))
						}
					}
					if b.isCmt {
						gotNorm, meta, err := norm.Normalize(pair, WithDBMS(dbms))
						if err != nil || strings.Contains(gotNorm, b.secret) || len(meta.Comments) == 0 {
							fails = append(fails, fmt.Sprintf("[dbms=%s %s+%s] Normalize(%q) failed comment strip: out=%q comments=%v err=%v",
								dbmsLabel(dbms), a.name, b.name, pair, gotNorm, meta.Comments, err))
						}
					}
				}
			}
		}
		if len(fails) > 0 {
			t.Errorf("Token composition law failed on %d pairs (showing up to 10):\n  %s",
				len(fails), strings.Join(fails[:min(10, len(fails))], "\n  "))
		}
	})

	t.Run("NestedMultilineCommentDepthLaw", func(t *testing.T) {
		obfPlain := NewObfuscator()
		for _, dbms := range []DBMSType{DBMSPostgres, DBMSSQLServer, DBMSDB2} {
			for depth := 1; depth <= 4; depth++ {
				cmt := strings.Repeat("/* ", depth) + "inner" + strings.Repeat(" ' */", depth)
				sql := "SELECT " + cmt + " 'SECRET99'"
				gotObf := obfPlain.Obfuscate(sql, WithDBMS(dbms))
				if strings.Contains(gotObf, "SECRET99") {
					t.Errorf("dbms=%s depth=%d leaked SECRET99: %q -> %q", dbmsLabel(dbms), depth, sql, gotObf)
				}
			}
		}
	})
}
