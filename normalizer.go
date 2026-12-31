// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Datadog (https://www.datadoghq.com/).
// Copyright 2023-present Datadog, Inc.

package sqllexer

import (
	"fmt"
	"strings"
)

type normalizerConfig struct {
	// CollectTables specifies whether the normalizer should also extract the table names that a query addresses
	CollectTables bool `json:"collect_tables"`

	// CollectCommands specifies whether the normalizer should extract and return commands as SQL metadata
	CollectCommands bool `json:"collect_commands"`

	// CollectComments specifies whether the normalizer should extract and return comments as SQL metadata
	CollectComments bool `json:"collect_comments"`

	// CollectProcedure specifies whether the normalizer should extract and return procedure name as SQL metadata
	CollectProcedure bool `json:"collect_procedure"`

	// KeepSQLAlias specifies whether SQL aliases ("AS") should be truncated.
	KeepSQLAlias bool `json:"keep_sql_alias"`

	// UppercaseKeywords specifies whether SQL keywords should be uppercased.
	UppercaseKeywords bool `json:"uppercase_keywords"`

	// RemoveSpaceBetweenParentheses specifies whether spaces should be kept between parentheses.
	// Spaces are inserted between parentheses by default. but this can be disabled by setting this to true.
	RemoveSpaceBetweenParentheses bool `json:"remove_space_between_parentheses"`

	// KeepTrailingSemicolon specifies whether the normalizer should keep the trailing semicolon.
	// The trailing semicolon is removed by default, but this can be disabled by setting this to true.
	// PL/SQL requires a trailing semicolon, so this should be set to true when normalizing PL/SQL.
	KeepTrailingSemicolon bool `json:"keep_trailing_semicolon"`

	// KeepIdentifierQuotation specifies whether the normalizer should keep the quotation of identifiers.
	KeepIdentifierQuotation bool `json:"keep_identifier_quotation"`
}

type normalizerOption func(*normalizerConfig)

var (
	optCollectTablesTrue                  = func(c *normalizerConfig) { c.CollectTables = true }
	optCollectTablesFalse                 = func(c *normalizerConfig) { c.CollectTables = false }
	optCollectCommandsTrue                = func(c *normalizerConfig) { c.CollectCommands = true }
	optCollectCommandsFalse               = func(c *normalizerConfig) { c.CollectCommands = false }
	optCollectCommentsTrue                = func(c *normalizerConfig) { c.CollectComments = true }
	optCollectCommentsFalse               = func(c *normalizerConfig) { c.CollectComments = false }
	optKeepSQLAliasTrue                   = func(c *normalizerConfig) { c.KeepSQLAlias = true }
	optKeepSQLAliasFalse                  = func(c *normalizerConfig) { c.KeepSQLAlias = false }
	optUppercaseKeywordsTrue              = func(c *normalizerConfig) { c.UppercaseKeywords = true }
	optUppercaseKeywordsFalse             = func(c *normalizerConfig) { c.UppercaseKeywords = false }
	optCollectProceduresTrue              = func(c *normalizerConfig) { c.CollectProcedure = true }
	optCollectProceduresFalse             = func(c *normalizerConfig) { c.CollectProcedure = false }
	optRemoveSpaceBetweenParenthesesTrue  = func(c *normalizerConfig) { c.RemoveSpaceBetweenParentheses = true }
	optRemoveSpaceBetweenParenthesesFalse = func(c *normalizerConfig) { c.RemoveSpaceBetweenParentheses = false }
	optKeepTrailingSemicolonTrue          = func(c *normalizerConfig) { c.KeepTrailingSemicolon = true }
	optKeepTrailingSemicolonFalse         = func(c *normalizerConfig) { c.KeepTrailingSemicolon = false }
	optKeepIdentifierQuotationTrue        = func(c *normalizerConfig) { c.KeepIdentifierQuotation = true }
	optKeepIdentifierQuotationFalse       = func(c *normalizerConfig) { c.KeepIdentifierQuotation = false }
)

func WithCollectTables(collectTables bool) normalizerOption {
	if collectTables {
		return optCollectTablesTrue
	}
	return optCollectTablesFalse
}

func WithCollectCommands(collectCommands bool) normalizerOption {
	if collectCommands {
		return optCollectCommandsTrue
	}
	return optCollectCommandsFalse
}

func WithCollectComments(collectComments bool) normalizerOption {
	if collectComments {
		return optCollectCommentsTrue
	}
	return optCollectCommentsFalse
}

func WithKeepSQLAlias(keepSQLAlias bool) normalizerOption {
	if keepSQLAlias {
		return optKeepSQLAliasTrue
	}
	return optKeepSQLAliasFalse
}

func WithUppercaseKeywords(uppercaseKeywords bool) normalizerOption {
	if uppercaseKeywords {
		return optUppercaseKeywordsTrue
	}
	return optUppercaseKeywordsFalse
}

func WithCollectProcedures(collectProcedure bool) normalizerOption {
	if collectProcedure {
		return optCollectProceduresTrue
	}
	return optCollectProceduresFalse
}

func WithRemoveSpaceBetweenParentheses(removeSpaceBetweenParentheses bool) normalizerOption {
	if removeSpaceBetweenParentheses {
		return optRemoveSpaceBetweenParenthesesTrue
	}
	return optRemoveSpaceBetweenParenthesesFalse
}

func WithKeepTrailingSemicolon(keepTrailingSemicolon bool) normalizerOption {
	if keepTrailingSemicolon {
		return optKeepTrailingSemicolonTrue
	}
	return optKeepTrailingSemicolonFalse
}

func WithKeepIdentifierQuotation(keepIdentifierQuotation bool) normalizerOption {
	if keepIdentifierQuotation {
		return optKeepIdentifierQuotationTrue
	}
	return optKeepIdentifierQuotationFalse
}

type StatementMetadata struct {
	Size       int      `json:"size"`
	Tables     []string `json:"tables"`
	Comments   []string `json:"comments"`
	Commands   []string `json:"commands"`
	Procedures []string `json:"procedures"`
}

const metadataMapThreshold = 8

type metadataSet struct {
	size          int
	commandsMask  uint64
	tablesSet     map[string]struct{}
	commentsSet   map[string]struct{}
	commandsSet   map[string]struct{}
	proceduresSet map[string]struct{}
}

// addMetadata adds a value to a metadata slice if it doesn't exist in the set.
// Small metadata lists (<= metadataMapThreshold) are deduplicated via linear scan
// to avoid heap-allocating maps on typical queries; larger lists spill into a map.
// The value is cloned to prevent retaining references to the original input string's
// backing array, which could cause memory retention issues if the caller holds on to the result.
func (m *metadataSet) addMetadata(value string, set *map[string]struct{}, slice *[]string) {
	if *set == nil {
		for _, existing := range *slice {
			if existing == value {
				return
			}
		}
		cloned := strings.Clone(value)
		*slice = append(*slice, cloned)
		m.size += len(value)
		if len(*slice) >= metadataMapThreshold {
			s := make(map[string]struct{}, metadataMapThreshold*2)
			for _, item := range *slice {
				s[item] = struct{}{}
			}
			*set = s
		}
		return
	}
	if _, exists := (*set)[value]; !exists {
		cloned := strings.Clone(value)
		(*set)[cloned] = struct{}{}
		*slice = append(*slice, cloned)
		m.size += len(value)
	}
}

func (m *metadataSet) addCommand(token *Token, slice *[]string) {
	if idx := token.commandIdx; idx > 0 && int(idx) <= len(commands) && idx <= 64 {
		bit := uint64(1) << (idx - 1)
		if m.commandsMask&bit == 0 {
			m.commandsMask |= bit
			cmd := commands[idx-1]
			*slice = append(*slice, cmd)
			m.size += len(cmd)
		}
		return
	}
	m.addMetadata(strings.ToUpper(token.Value), &m.commandsSet, slice)
}

type colonContext struct {
	// Track the token type before a colon operator to distinguish between
	// Oracle bind variables (:param) vs MySQL labels (label:) vs Snowflake semi-structured (obj:field)
	tokenTypeBeforeColon TokenType
	hasColon             bool
}

type groupablePlaceholder struct {
	groupable bool
}

type headState struct {
	readFirstNonSpaceNonComment         bool
	inLeadingParenthesesExpression      bool
	foundLeadingExpressionInParentheses bool
	standaloneExpressionInParentheses   bool
	expressionInParentheses             strings.Builder
	hasCommandInLeadingParentheses      bool
	parenthesesDepth                    int
	// pendingAlias holds a discarded AS that preceded MATERIALIZED.
	pendingAlias string
	// aliasParenDepth and castParens track which open parentheses belong to a
	// CAST-like function, where AS separates the expression from the target type.
	// Bit n is set when the parenthesis at depth n is a cast; depths >= 64 are not tracked.
	aliasParenDepth int
	castParens      uint64
}

func (h *headState) trackCastParens(token *Token, lastValueToken *LastValueToken) {
	switch token.Value {
	case "(":
		h.aliasParenDepth++
		if lastValueToken != nil && isCastFunction(lastValueToken.Value) {
			h.castParens |= 1 << h.aliasParenDepth
		}
	case ")":
		h.castParens &^= 1 << h.aliasParenDepth
		if h.aliasParenDepth > 0 {
			h.aliasParenDepth--
		}
	case ";":
		h.aliasParenDepth = 0
		h.castParens = 0
	}
}

func (h *headState) inCastParens() bool {
	return h.castParens&(1<<h.aliasParenDepth) != 0
}

// isCastFunction reports whether name is a function whose arguments use AS
// before a type: CAST, TRY_CAST (SQL Server, Snowflake), SAFE_CAST, XMLCAST
// (Oracle, Db2), TREAT (Oracle), PARSE and TRY_PARSE (SQL Server), and
// XMLSERIALIZE (PostgreSQL, Oracle, Db2).
func isCastFunction(name string) bool {
	switch len(name) {
	case 4:
		return strings.EqualFold(name, "CAST")
	case 5:
		return strings.EqualFold(name, "TREAT") || strings.EqualFold(name, "PARSE")
	case 7:
		return strings.EqualFold(name, "XMLCAST")
	case 8:
		return strings.EqualFold(name, "TRY_CAST")
	case 9:
		return strings.EqualFold(name, "SAFE_CAST") || strings.EqualFold(name, "TRY_PARSE")
	case 12:
		return strings.EqualFold(name, "XMLSERIALIZE")
	}
	return false
}

// isNonTableFromFunction reports whether name is a SQL function whose FROM
// keyword introduces an input expression rather than a table list
// (e.g. EXTRACT(EPOCH FROM ts), TRIM(BOTH ' ' FROM col), SUBSTRING(s FROM 1 FOR 3),
// OVERLAY(s PLACING 'x' FROM 2 FOR 3)).
func isNonTableFromFunction(name string) bool {
	switch len(name) {
	case 4:
		return strings.EqualFold(name, "TRIM")
	case 7:
		return strings.EqualFold(name, "EXTRACT") || strings.EqualFold(name, "OVERLAY")
	case 9:
		return strings.EqualFold(name, "SUBSTRING")
	}
	return false
}

// isMSSQLTableHint reports whether name is a SQL Server table hint that can appear
// inside legacy space-less hint syntax such as dbo.Orders(NOLOCK) or dbo.Orders(INDEX(IX_1)).
func isMSSQLTableHint(name string) bool {
	switch len(name) {
	case 5:
		return strings.EqualFold(name, "XLOCK") || strings.EqualFold(name, "INDEX")
	case 6:
		return strings.EqualFold(name, "NOLOCK") || strings.EqualFold(name, "NOWAIT")
	case 7:
		return strings.EqualFold(name, "ROWLOCK") || strings.EqualFold(name, "UPDLOCK") ||
			strings.EqualFold(name, "PAGLOCK") || strings.EqualFold(name, "TABLOCK")
	case 8:
		return strings.EqualFold(name, "HOLDLOCK") || strings.EqualFold(name, "TABLOCKX") ||
			strings.EqualFold(name, "READPAST") || strings.EqualFold(name, "NOEXPAND") ||
			strings.EqualFold(name, "SNAPSHOT")
	case 9:
		return strings.EqualFold(name, "FORCESEEK") || strings.EqualFold(name, "FORCESCAN")
	case 12:
		return strings.EqualFold(name, "SERIALIZABLE") || strings.EqualFold(name, "FASTFIRSTROW") ||
			strings.EqualFold(name, "KEEPDEFAULTS") || strings.EqualFold(name, "KEEPIDENTITY")
	case 13:
		return strings.EqualFold(name, "READCOMMITTED")
	case 14:
		return strings.EqualFold(name, "REPEATABLEREAD")
	case 15:
		return strings.EqualFold(name, "READUNCOMMITTED") || strings.EqualFold(name, "IGNORE_TRIGGERS")
	case 17:
		return strings.EqualFold(name, "READCOMMITTEDLOCK")
	}
	return false
}

func isRevokePrivilegeCommand(name string) bool {
	switch len(name) {
	case 3:
		return strings.EqualFold(name, "USE")
	case 4:
		return strings.EqualFold(name, "DROP") || strings.EqualFold(name, "EXEC")
	case 5:
		return strings.EqualFold(name, "ALTER") || strings.EqualFold(name, "GRANT")
	case 6:
		return strings.EqualFold(name, "SELECT") || strings.EqualFold(name, "INSERT") ||
			strings.EqualFold(name, "UPDATE") || strings.EqualFold(name, "DELETE") ||
			strings.EqualFold(name, "CREATE") || strings.EqualFold(name, "REVOKE")
	case 7:
		return strings.EqualFold(name, "EXECUTE")
	case 8:
		return strings.EqualFold(name, "TRUNCATE")
	}
	return false
}

type tableListState uint8

const (
	tableListNone        tableListState = iota
	tableListAfterTable                 // Collected a table name; may see alias, AS, or ','
	tableListAfterAs                    // Saw AS after a table name; expecting alias
	tableListAfterAlias                 // Saw alias after a table name; only ',' continues the list
	tableListExpectTable                // Saw ',' after a table/alias; next table ident is a table
)

type cteParseState uint8

const (
	cteNone       cteParseState = iota
	cteInBody                   // Inside CTE body '( ... )'; only ')' or nested WITH can act (stays on fast path)
	cteExpectName               // After WITH, WITH RECURSIVE, or ',' following a CTE body
	cteAfterName                // Saw candidate CTE name; scanning optional (cols) and AS [NOT] [MATERIALIZED] before '('
	cteAfterBody                // After closing ')' of a CTE body; ',' starts next CTE
)

type funcHintState uint8

const (
	funcHintNone        funcHintState = iota
	funcHintInParens                  // Confirmed T-SQL table hint; waiting for closing ')' (stays on fast path)
	funcHintExpectParen               // Saw FUNCTION in table position (MSSQL/default); expecting '('
	funcHintExpectHint                // Saw '(' after candidate table FUNCTION; checking first token for hint
)

const (
	metaPrevTableIndicator uint8 = 1 << iota
	metaPrevAllowsTableList
	metaPrevAllowsFuncAsTable
	metaAfterTableForIfExists
)

const (
	stmtInSelect uint8 = 1 << iota
	stmtInDelete
	stmtInMerge
	stmtInRevoke
	stmtInFetch
)

type metadataState struct {
	ctes map[string]struct{} // Lazily initialized only when a query defines more than len(inlineCTEs) CTEs

	// Compact bitmask + enum state (packed together for a single-instruction idle check).
	flags                   uint8
	tableList               tableListState
	cteState                cteParseState
	funcHint                funcHintState
	cteSawAs                bool
	funcHintAllowsTableList bool
	stmtFlags               uint8
	cteCount                uint8
	cteBodyDepthTop         uint8

	// Parenthesis depth and bitmask for EXTRACT/TRIM/SUBSTRING/OVERLAY calls.
	// Bit n is set when depth n was opened by a non-table FROM function; depths >= 64 are not tracked.
	parenDepth         int32
	cteColListDepth    int32
	funcHintEndDepth   int32
	nonTableFromParens uint64
	fromMask           uint64
	cteBodyEndDepths   [8]int32

	fromWithPending  bool
	fromJustStarted  bool
	pendingCTEName   string
	pendingFuncTable string
	inlineCTEs       [4]string
	dbms             DBMSType
}

func (m *metadataState) isIdle() bool {
	return (m.flags|uint8(m.tableList)) == 0 && m.cteState <= cteInBody && m.funcHint <= funcHintInParens
}

func (m *metadataState) resetStatement() {
	m.flags = 0
	m.fromMask = 0
	m.fromWithPending = false
	m.fromJustStarted = false
	m.stmtFlags = 0
	m.tableList = tableListNone
	m.parenDepth = 0
	m.nonTableFromParens = 0
	m.cteState = cteNone
	m.pendingCTEName = ""
	m.cteSawAs = false
	m.cteColListDepth = 0
	m.cteBodyDepthTop = 0
	m.funcHint = funcHintNone
	m.pendingFuncTable = ""
	m.funcHintAllowsTableList = false
	m.funcHintEndDepth = 0
}

func (m *metadataState) exitCTEParse() {
	if m.cteBodyDepthTop > 0 {
		m.cteState = cteInBody
	} else {
		m.cteState = cteNone
	}
}

func (m *metadataState) updateStmtFlags(token *Token) {
	if m.stmtFlags&stmtInRevoke != 0 {
		// Privilege names inside REVOKE (SELECT, INSERT, UPDATE, DELETE, TRUNCATE, etc.)
		// are COMMAND tokens and must not clear stmtInRevoke before FROM or ';'.
		if isRevokePrivilegeCommand(token.Value) {
			return
		}
	}
	switch len(token.Value) {
	case 4:
		if strings.EqualFold(token.Value, "JOIN") {
			return
		}
	case 5:
		if strings.EqualFold(token.Value, "MERGE") {
			m.stmtFlags = stmtInMerge
			return
		}
		if strings.EqualFold(token.Value, "CLONE") {
			return
		}
	case 6:
		if strings.EqualFold(token.Value, "SELECT") {
			m.stmtFlags = stmtInSelect
			return
		}
		if strings.EqualFold(token.Value, "DELETE") {
			m.stmtFlags = stmtInDelete
			return
		}
		if strings.EqualFold(token.Value, "REVOKE") {
			m.stmtFlags = stmtInRevoke
			return
		}
	case 13:
		if strings.EqualFold(token.Value, "STRAIGHT_JOIN") {
			return
		}
	}
	m.stmtFlags = 0
}

func isFetchPredecessor(lastValueToken *LastValueToken) bool {
	if lastValueToken == nil {
		return true
	}
	switch lastValueToken.Type {
	case PUNCTUATION:
		return lastValueToken.Value == ";"
	case COMMAND:
		return len(lastValueToken.Value) == 5 && strings.EqualFold(lastValueToken.Value, "BEGIN")
	case KEYWORD:
		return len(lastValueToken.Value) == 4 && strings.EqualFold(lastValueToken.Value, "ELSE")
	case IDENT:
		switch len(lastValueToken.Value) {
		case 2:
			return strings.EqualFold(lastValueToken.Value, "DO")
		case 4:
			return strings.EqualFold(lastValueToken.Value, "LOOP") || strings.EqualFold(lastValueToken.Value, "THEN")
		}
	}
	return false
}

func (m *metadataState) isTableIndicatorToken(token *Token) bool {
	return token.isTableIndicator ||
		(m.stmtFlags&(stmtInDelete|stmtInMerge) != 0 && token.Type == KEYWORD &&
			len(token.Value) == 5 && strings.EqualFold(token.Value, "USING"))
}

func (m *metadataState) openParen(lastValueToken *LastValueToken) {
	m.parenDepth++
	if lastValueToken != nil && (lastValueToken.Type == FUNCTION || lastValueToken.Type == IDENT) &&
		m.parenDepth < 64 && isNonTableFromFunction(lastValueToken.Value) {
		m.nonTableFromParens |= 1 << uint(m.parenDepth)
	}
}

func (m *metadataState) closeParen() {
	if m.parenDepth < 64 {
		m.nonTableFromParens &^= 1 << uint(m.parenDepth)
	}
	if m.parenDepth > 0 {
		m.parenDepth--
	}
	if m.funcHint == funcHintInParens && m.parenDepth == m.funcHintEndDepth {
		m.funcHint = funcHintNone
		if m.funcHintAllowsTableList {
			m.tableList = tableListAfterTable
		}
		m.funcHintAllowsTableList = false
	}
	if m.cteState == cteInBody && m.cteBodyDepthTop > 0 && m.parenDepth == m.cteBodyEndDepths[m.cteBodyDepthTop-1] {
		m.cteBodyDepthTop--
		m.cteState = cteAfterBody
	}
}

func (m *metadataState) inNonTableFromParens() bool {
	return m.parenDepth > 0 && m.parenDepth < 64 && m.nonTableFromParens&(1<<uint(m.parenDepth)) != 0
}

func (m *metadataState) isCTE(name string) bool {
	if m.cteCount == 0 {
		return false
	}
	for i := uint8(0); i < m.cteCount; i++ {
		if strings.EqualFold(m.inlineCTEs[i], name) {
			return true
		}
	}
	if len(m.ctes) == 0 {
		return false
	}
	_, ok := m.ctes[strings.ToLower(name)]
	return ok
}

func (m *metadataState) addCTE(name string) {
	for i := uint8(0); i < m.cteCount; i++ {
		if strings.EqualFold(m.inlineCTEs[i], name) {
			return
		}
	}
	if int(m.cteCount) < len(m.inlineCTEs) {
		m.inlineCTEs[m.cteCount] = name
		m.cteCount++
		return
	}
	if m.ctes == nil {
		m.ctes = make(map[string]struct{}, 4)
	}
	m.ctes[strings.ToLower(name)] = struct{}{}
}

func (m *metadataState) updateCTE(token *Token, tokenVal string) {
	switch m.cteState {
	case cteNone, cteInBody:
		if token.Type == CTE_INDICATOR {
			m.cteState = cteExpectName
			m.pendingCTEName = ""
			m.cteSawAs = false
			m.cteColListDepth = 0
		}
	case cteExpectName:
		if token.Type == KEYWORD && strings.EqualFold(token.Value, "RECURSIVE") {
			return
		}
		if token.Type == IDENT || token.Type == QUOTED_IDENT || token.Type == FUNCTION {
			m.pendingCTEName = tokenVal
			m.cteState = cteAfterName
			m.cteSawAs = false
			m.cteColListDepth = 0
			return
		}
		m.exitCTEParse()
	case cteAfterName:
		if m.cteColListDepth > 0 {
			if token.Type == PUNCTUATION {
				if token.Value == "(" {
					m.cteColListDepth++
				} else if token.Value == ")" {
					m.cteColListDepth--
				}
			}
			return
		}
		if !m.cteSawAs {
			if token.Type == PUNCTUATION && token.Value == "(" {
				m.cteColListDepth = 1
			} else if token.Type == ALIAS_INDICATOR {
				m.cteSawAs = true
			} else {
				m.exitCTEParse()
			}
			return
		}
		if token.Type == PUNCTUATION && token.Value == "(" {
			m.addCTE(m.pendingCTEName)
			m.pendingCTEName = ""
			m.cteState = cteInBody
			// parenDepth will be incremented by the PUNCTUATION '(' handler right after updateCTE.
			if int(m.cteBodyDepthTop) < len(m.cteBodyEndDepths) {
				m.cteBodyEndDepths[m.cteBodyDepthTop] = m.parenDepth
				m.cteBodyDepthTop++
			}
			return
		}
		if (token.Type == KEYWORD && strings.EqualFold(token.Value, "NOT")) ||
			(token.Type == IDENT && strings.EqualFold(token.Value, "MATERIALIZED")) {
			return
		}
		m.exitCTEParse()
	case cteAfterBody:
		if token.Type == PUNCTUATION && token.Value == "," {
			m.cteState = cteExpectName
			m.pendingCTEName = ""
			m.cteSawAs = false
			m.cteColListDepth = 0
			return
		}
		if token.Type == CTE_INDICATOR {
			m.cteState = cteExpectName
			m.pendingCTEName = ""
			m.cteSawAs = false
			m.cteColListDepth = 0
			return
		}
		if token.Type == COMMAND ||
			(token.Type == KEYWORD && (strings.EqualFold(token.Value, "TABLE") || strings.EqualFold(token.Value, "VALUES"))) ||
			(token.Type == PUNCTUATION && (token.Value == "(" || token.Value == ")")) {
			m.exitCTEParse()
		}
	}
}

func (m *metadataState) classifyTableIndicator(token *Token, lastValueToken *LastValueToken, wasExpectTable bool) uint8 {
	switch token.Type {
	case COMMAND:
		if strings.EqualFold(token.Value, "UPDATE") {
			// Exclude non-table UPDATE clauses:
			//   - MySQL: INSERT ... ON DUPLICATE KEY UPDATE col = ?
			//   - Postgres/SQLite: INSERT ... ON CONFLICT DO UPDATE SET ...
			//   - Row locking: SELECT ... FOR UPDATE [NOWAIT | SKIP LOCKED]
			//   - Foreign key / trigger clauses: ON UPDATE CASCADE | RESTRICT | NO ACTION
			if m.stmtFlags&stmtInRevoke != 0 || (lastValueToken != nil &&
				(strings.EqualFold(lastValueToken.Value, "KEY") ||
					strings.EqualFold(lastValueToken.Value, "DO") ||
					strings.EqualFold(lastValueToken.Value, "FOR") ||
					strings.EqualFold(lastValueToken.Value, "ON"))) {
				return 0
			}
			return metaPrevTableIndicator | metaPrevAllowsTableList
		}
		// JOIN, STRAIGHT_JOIN, CLONE
		return metaPrevTableIndicator
	case KEYWORD:
		switch len(token.Value) {
		case 4:
			if strings.EqualFold(token.Value, "FROM") {
				// Exclude EXTRACT/TRIM/SUBSTRING/OVERLAY(... FROM expr),
				// IS [NOT] DISTINCT FROM expr, REVOKE ... FROM role, and FETCH ... FROM cursor.
				if m.stmtFlags&stmtInRevoke != 0 {
					// Clear stmtInRevoke once REVOKE's FROM clause is consumed so subsequent
					// statements in a semicolon-less batch (e.g. T-SQL) still extract tables.
					m.stmtFlags &^= stmtInRevoke
					return 0
				}
				if m.inNonTableFromParens() || m.stmtFlags&stmtInFetch != 0 {
					return 0
				}
				if lastValueToken != nil && lastValueToken.Type == KEYWORD && strings.EqualFold(lastValueToken.Value, "DISTINCT") {
					return 0
				}
				m.startFromList()
				return metaPrevTableIndicator | metaPrevAllowsTableList
			}
			if strings.EqualFold(token.Value, "INTO") {
				// Exclude cursor FETCH ... INTO var, Oracle PL/SQL BULK COLLECT INTO v1, v2,
				// and Oracle/MySQL SELECT ... INTO var (neither dialect supports SELECT INTO table).
				if m.stmtFlags&stmtInFetch != 0 ||
					(m.stmtFlags&stmtInSelect != 0 && (m.dbms == DBMSOracle || m.dbms == DBMSMySQL)) {
					return 0
				}
				if lastValueToken != nil && strings.EqualFold(lastValueToken.Value, "COLLECT") {
					return 0
				}
				// INTO targets a single table (INSERT INTO t, MERGE INTO t);
				// comma-separated lists after INTO are PL/SQL / PL/pgSQL variables.
				return metaPrevTableIndicator | metaPrevAllowsFuncAsTable
			}
			if strings.EqualFold(token.Value, "ONLY") {
				// ONLY is a table modifier only after a table indicator, comma in a table list,
				// or TRUNCATE (not FETCH FIRST N ROWS ONLY / FOR READ ONLY).
				if m.flags&metaPrevTableIndicator != 0 || wasExpectTable ||
					(lastValueToken != nil && lastValueToken.Type == COMMAND && strings.EqualFold(lastValueToken.Value, "TRUNCATE")) {
					if m.flags&metaPrevAllowsTableList != 0 || wasExpectTable {
						return metaPrevTableIndicator | metaPrevAllowsTableList
					}
					return metaPrevTableIndicator
				}
				return 0
			}
		case 5:
			if strings.EqualFold(token.Value, "TABLE") {
				return metaPrevTableIndicator | metaPrevAllowsTableList | metaPrevAllowsFuncAsTable | metaAfterTableForIfExists
			}
			if strings.EqualFold(token.Value, "USING") {
				if m.stmtFlags&stmtInDelete != 0 {
					return metaPrevTableIndicator | metaPrevAllowsTableList
				}
				if m.stmtFlags&stmtInMerge != 0 {
					return metaPrevTableIndicator
				}
				return 0
			}
		case 6:
			if strings.EqualFold(token.Value, "EXISTS") {
				// Only treat EXISTS as a table indicator for TABLE IF [NOT] EXISTS <tbl>,
				// not ADD COLUMN IF NOT EXISTS, CREATE INDEX IF NOT EXISTS, etc.
				if m.flags&metaAfterTableForIfExists != 0 {
					return metaPrevTableIndicator | metaPrevAllowsTableList | metaPrevAllowsFuncAsTable
				}
				return 0
			}
		}
	}
	return metaPrevTableIndicator
}

func (h *headState) outputBuilder(normalizedSQLBuilder *strings.Builder) *strings.Builder {
	if h.inLeadingParenthesesExpression {
		return &h.expressionInParentheses
	}
	return normalizedSQLBuilder
}

type Normalizer struct {
	config normalizerConfig
}

func NewNormalizer(opts ...normalizerOption) *Normalizer {
	normalizer := &Normalizer{}

	for _, opt := range opts {
		opt(&normalizer.config)
	}

	return normalizer
}

// normalizeToken is a helper function that handles the common normalization logic
func (n *Normalizer) normalizeToken(lexer *Lexer, normalizedSQLBuilder *strings.Builder, meta *metadataSet, statementMetadata *StatementMetadata, obfuscator *Obfuscator, lexerOpts ...lexerOption) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("error normalizing SQL token: %v", r)
		}
	}()

	var groupablePlaceholder groupablePlaceholder
	var headState headState
	var colonCtx colonContext
	metaState := metadataState{dbms: lexer.config.DBMS}

	var ec extractContext
	var predicate isPredicateContext
	keepISPredicate := obfuscator != nil && obfuscator.config.KeepISPredicate && lexer.config.DBMS == DBMSPostgres

	var lastValueToken *LastValueToken
	collectMeta := n.shouldCollectMetadata()

	for {
		token := lexer.Scan()
		if obfuscator != nil {
			if !keepISPredicate || !predicate.keep(token) {
				obfuscator.ObfuscateTokenValue(token, lastValueToken, lexerOpts...)
			}
			ec.maybeReplaceExtractField(token)
			ec.update(token)
		}
		if collectMeta && token.Type != SPACE && token.Type != EOF {
			n.collectMetadata(token, lastValueToken, meta, statementMetadata, &metaState)
		}
		n.normalizeSQL(token, lastValueToken, normalizedSQLBuilder, &groupablePlaceholder, &headState, &colonCtx, lexerOpts...)
		if token.Type == EOF {
			break
		}
		if isValueToken(token) {
			lastValueToken = token.getLastValueToken()
		}
	}

	return nil
}

func (n *Normalizer) Normalize(input string, lexerOpts ...lexerOption) (normalizedSQL string, statementMetadata *StatementMetadata, err error) {
	var lexer Lexer
	initLexer(&lexer, input, lexerOpts)
	return n.normalize(&lexer, nil, lexerOpts...)
}

// normalize processes a prepared lexer so the combined path can use its DBMS configuration.
// obfuscator, when non-nil, obfuscates each token before normalization.
func (n *Normalizer) normalize(lexer *Lexer, obfuscator *Obfuscator, lexerOpts ...lexerOption) (normalizedSQL string, statementMetadata *StatementMetadata, err error) {
	input := lexer.src
	var normalizedSQLBuilder strings.Builder
	normalizedSQLBuilder.Grow(len(input))

	var meta metadataSet

	statementMetadata = &StatementMetadata{
		Tables:     []string{},
		Comments:   []string{},
		Commands:   []string{},
		Procedures: []string{},
	}

	if err = n.normalizeToken(lexer, &normalizedSQLBuilder, &meta, statementMetadata, obfuscator, lexerOpts...); err != nil {
		return "", nil, err
	}

	normalizedSQL = shrinkBuilderString(&normalizedSQLBuilder, n.trimNormalizedSQL(normalizedSQLBuilder.String()))
	statementMetadata.Size = meta.size
	return normalizedSQL, statementMetadata, nil
}

func (n *Normalizer) shouldCollectMetadata() bool {
	return n.config.CollectTables || n.config.CollectCommands || n.config.CollectComments || n.config.CollectProcedure
}

func (n *Normalizer) collectMetadata(token *Token, lastValueToken *LastValueToken, meta *metadataSet, statementMetadata *StatementMetadata, state *metadataState) {
	if token.Type == COMMENT || token.Type == MULTILINE_COMMENT {
		if n.config.CollectComments {
			meta.addMetadata(token.Value, &meta.commentsSet, &statementMetadata.Comments)
		}
		return
	}

	// Ultra-fast idle path: when not after a table indicator, not inside a comma
	// table list, not tracking a CTE, and not after TABLE [IF [NOT]], most tokens
	// (literals, placeholders, operators, commas, non-table keywords, plain idents)
	// need no state updates at all.
	if state.fromMask != 0 {
		state.fromListStep(token)
	}

	if state.isIdle() {
		switch token.Type {
		case IDENT:
			if n.config.CollectTables && len(token.Value) == 5 && (token.Value[0] == 'F' || token.Value[0] == 'f') &&
				strings.EqualFold(token.Value, "FETCH") && isFetchPredecessor(lastValueToken) {
				state.stmtFlags = stmtInFetch
			}
			if n.config.CollectProcedure && lastValueToken != nil && lastValueToken.Type == PROC_INDICATOR {
				meta.addMetadata(token.Value, &meta.proceduresSet, &statementMetadata.Procedures)
			}
			return
		case FUNCTION:
			if n.config.CollectProcedure && lastValueToken != nil && lastValueToken.Type == PROC_INDICATOR {
				meta.addMetadata(token.Value, &meta.proceduresSet, &statementMetadata.Procedures)
			}
			return
		case QUOTED_IDENT:
			tokenVal := trimQuotes(token)
			if n.shouldStripIdentifierQuotes(token, lastValueToken) {
				token.Value = tokenVal
				token.Type = IDENT
			}
			if n.config.CollectProcedure && lastValueToken != nil && lastValueToken.Type == PROC_INDICATOR {
				meta.addMetadata(tokenVal, &meta.proceduresSet, &statementMetadata.Procedures)
			}
			return
		case COMMAND:
			if n.config.CollectCommands {
				meta.addCommand(token, &statementMetadata.Commands)
			}
			if n.config.CollectTables {
				state.updateStmtFlags(token)
				if token.isTableIndicator {
					state.flags = state.classifyTableIndicator(token, lastValueToken, false)
				}
			}
			return
		case KEYWORD:
			if n.config.CollectTables && state.isTableIndicatorToken(token) {
				state.flags = state.classifyTableIndicator(token, lastValueToken, false)
			}
			return
		case PUNCTUATION:
			if !n.config.CollectTables {
				return
			}
			switch token.Value {
			case ",":
				if state.fromMask != 0 && state.inFromList() {
					state.tableList = tableListExpectTable
				}
			case "(":
				state.openParen(lastValueToken)
			case ")":
				state.closeParen()
			case ";":
				state.resetStatement()
			}
			return
		case CTE_INDICATOR:
			if n.config.CollectTables && (state.cteState == cteNone || state.cteState == cteInBody) {
				state.cteState = cteExpectName
				state.pendingCTEName = ""
				state.cteSawAs = false
				state.cteColListDepth = 0
			}
			return
		default:
			return
		}
	}

	tokenVal := token.Value
	if token.Type == QUOTED_IDENT {
		tokenVal = trimQuotes(token)
		if n.shouldStripIdentifierQuotes(token, lastValueToken) {
			// trim quotes and set the token type to IDENT
			token.Value = tokenVal
			token.Type = IDENT
		}
	}

	if token.Type == PUNCTUATION && token.Value == ";" {
		state.resetStatement()
		return
	}

	if state.cteState > cteInBody || ((state.cteState == cteNone || state.cteState == cteInBody) && token.Type == CTE_INDICATOR) {
		state.updateCTE(token, tokenVal)
	}

	switch state.funcHint {
	case funcHintExpectParen:
		if token.Type == PUNCTUATION && token.Value == "(" {
			// parenDepth will be incremented by the PUNCTUATION '(' handler below.
			state.funcHintEndDepth = state.parenDepth
			state.funcHint = funcHintExpectHint
		} else {
			state.funcHint = funcHintNone
			state.pendingFuncTable = ""
			state.funcHintAllowsTableList = false
		}
	case funcHintExpectHint:
		if (token.Type == IDENT || token.Type == KEYWORD || token.Type == FUNCTION) && isMSSQLTableHint(token.Value) {
			if !state.isCTE(state.pendingFuncTable) {
				meta.addMetadata(state.pendingFuncTable, &meta.tablesSet, &statementMetadata.Tables)
			}
			state.pendingFuncTable = ""
			state.funcHint = funcHintInParens
		} else {
			state.funcHint = funcHintNone
			state.pendingFuncTable = ""
			state.funcHintAllowsTableList = false
		}
	}

	wasExpectTable := state.tableList == tableListExpectTable

	switch token.Type {
	case IDENT, QUOTED_IDENT, FUNCTION:
		if state.flags&metaPrevTableIndicator != 0 {
			if token.Type != FUNCTION || state.flags&metaPrevAllowsFuncAsTable != 0 {
				if !state.isCTE(tokenVal) {
					meta.addMetadata(tokenVal, &meta.tablesSet, &statementMetadata.Tables)
				}
				if state.flags&metaPrevAllowsTableList != 0 {
					state.tableList = tableListAfterTable
				} else {
					state.tableList = tableListNone
				}
			} else if state.dbms == "" || state.dbms == DBMSSQLServer {
				// SQL Server legacy space-less table hints (e.g. dbo.Orders(NOLOCK))
				// are lexed as FUNCTION; defer collection until we inspect the token after '('.
				state.pendingFuncTable = tokenVal
				state.funcHint = funcHintExpectParen
				state.funcHintAllowsTableList = state.flags&metaPrevAllowsTableList != 0
				state.tableList = tableListNone
			}
		} else if state.tableList != tableListNone {
			if state.tableList == tableListExpectTable {
				if token.Type != FUNCTION {
					if !state.isCTE(tokenVal) {
						meta.addMetadata(tokenVal, &meta.tablesSet, &statementMetadata.Tables)
					}
					state.tableList = tableListAfterTable
				} else if state.dbms == "" || state.dbms == DBMSSQLServer {
					state.pendingFuncTable = tokenVal
					state.funcHint = funcHintExpectParen
					state.funcHintAllowsTableList = true
					state.tableList = tableListNone
				} else {
					state.tableList = tableListNone
				}
			} else if token.Type != FUNCTION && (state.tableList == tableListAfterTable || state.tableList == tableListAfterAs) {
				state.tableList = tableListAfterAlias
			} else {
				state.tableList = tableListNone
			}
		} else if n.config.CollectProcedure && lastValueToken != nil && lastValueToken.Type == PROC_INDICATOR {
			meta.addMetadata(tokenVal, &meta.proceduresSet, &statementMetadata.Procedures)
		}
	case PUNCTUATION:
		switch token.Value {
		case ",":
			if state.tableList == tableListAfterTable || state.tableList == tableListAfterAlias ||
				(state.fromMask != 0 && state.inFromList()) {
				state.tableList = tableListExpectTable
			} else {
				state.tableList = tableListNone
			}
		case "(":
			state.tableList = tableListNone
			state.openParen(lastValueToken)
		case ")":
			state.tableList = tableListNone
			state.closeParen()
		default:
			state.tableList = tableListNone
		}
	case COMMAND:
		state.tableList = tableListNone
		state.updateStmtFlags(token)
		if n.config.CollectCommands {
			meta.addCommand(token, &statementMetadata.Commands)
		}
	case ALIAS_INDICATOR:
		if state.tableList == tableListAfterTable {
			state.tableList = tableListAfterAs
		} else {
			state.tableList = tableListNone
		}
	default:
		state.tableList = tableListNone
	}

	if state.isTableIndicatorToken(token) {
		state.flags = state.classifyTableIndicator(token, lastValueToken, wasExpectTable)
	} else if state.flags&metaAfterTableForIfExists != 0 && token.Type == KEYWORD &&
		((len(token.Value) == 2 && strings.EqualFold(token.Value, "IF")) ||
			(len(token.Value) == 3 && strings.EqualFold(token.Value, "NOT"))) {
		state.flags = metaAfterTableForIfExists
	} else {
		state.flags = 0
	}
}

func (n *Normalizer) normalizeSQL(token *Token, lastValueToken *LastValueToken, normalizedSQLBuilder *strings.Builder, groupablePlaceholder *groupablePlaceholder, headState *headState, colonCtx *colonContext, lexerOpts ...lexerOption) {
	if token.Type != SPACE && token.Type != COMMENT && token.Type != MULTILINE_COMMENT {
		if token.Type == QUOTED_IDENT && !n.config.KeepIdentifierQuotation {
			if n.shouldStripIdentifierQuotes(token, lastValueToken) {
				token.Value = trimQuotes(token)
			}
		}

		// handle leading expression in parentheses
		if !headState.readFirstNonSpaceNonComment {
			headState.readFirstNonSpaceNonComment = true
			if token.Type == PUNCTUATION && token.Value == "(" {
				headState.inLeadingParenthesesExpression = true
				headState.standaloneExpressionInParentheses = true
				headState.parenthesesDepth = 1
				// Write the opening parenthesis to the buffer and return
				// to avoid double-processing it in the inLeadingParenthesesExpression block below
				headState.expressionInParentheses.WriteString(token.Value)
				return
			}
		}
		if token.Type == EOF {
			if headState.standaloneExpressionInParentheses {
				normalizedSQLBuilder.WriteString(headState.expressionInParentheses.String())
			}
			return
		} else if headState.foundLeadingExpressionInParentheses {
			// If the leading parentheses contained a SQL command (like SELECT),
			// it's a SQL statement, not a parameter declaration, so write it out
			if headState.hasCommandInLeadingParentheses {
				normalizedSQLBuilder.WriteString(headState.expressionInParentheses.String())
			}
			headState.standaloneExpressionInParentheses = false
			headState.foundLeadingExpressionInParentheses = false
		}

		if token.Type == DOLLAR_QUOTED_FUNCTION && token.Value != StringPlaceholder {
			// if the token is a dollar quoted function and it is not obfuscated,
			// we need to recusively normalize the content of the dollar quoted function
			quotedFunc := token.Value[6 : len(token.Value)-6] // remove the $func$ prefix and suffix
			normalizedQuotedFunc, _, err := n.Normalize(quotedFunc)
			if err == nil {
				// replace the content of the dollar quoted function with the normalized content
				// if there is an error, we just keep the original content
				var normalizedDollarQuotedFunc strings.Builder
				normalizedDollarQuotedFunc.Grow(len(normalizedQuotedFunc) + 12)
				normalizedDollarQuotedFunc.WriteString("$func$")
				normalizedDollarQuotedFunc.WriteString(normalizedQuotedFunc)
				normalizedDollarQuotedFunc.WriteString("$func$")
				token.Value = normalizedDollarQuotedFunc.String()
			}
		}

		if !n.config.KeepSQLAlias && token.Type == PUNCTUATION {
			headState.trackCastParens(token, lastValueToken)
		}

		if !n.config.KeepSQLAlias && !headState.inCastParens() {
			if headState.pendingAlias != "" {
				// AS MATERIALIZED is a CTE modifier only when the body follows.
				pendingAlias := headState.pendingAlias
				headState.pendingAlias = ""
				if token.Type == PUNCTUATION && token.Value == "(" {
					builder := headState.outputBuilder(normalizedSQLBuilder)
					builder.WriteByte(' ')
					n.writeToken(ALIAS_INDICATOR, pendingAlias, builder)
					builder.WriteByte(' ')
					n.writeToken(lastValueToken.Type, lastValueToken.Value, builder)
				}
			}

			// discard SQL alias
			if token.Type == ALIAS_INDICATOR {
				return
			}

			if lastValueToken != nil && lastValueToken.Type == ALIAS_INDICATOR {
				if token.Type == IDENT || token.Type == QUOTED_IDENT {
					if token.Type == IDENT && strings.EqualFold(token.Value, "MATERIALIZED") {
						headState.pendingAlias = lastValueToken.Value
					}
					return
				} else {
					// if the last token is AS and the current token is not IDENT,
					// this could be a CTE like WITH ... AS (...),
					// so we do not discard the current token
					builder := headState.outputBuilder(normalizedSQLBuilder)
					n.appendSpace(token, lastValueToken, builder, colonCtx)
					n.writeToken(lastValueToken.Type, lastValueToken.Value, builder)
				}
			}
		}

		// group consecutive obfuscated values into single placeholder
		if n.isObfuscatedValueGroupable(token, lastValueToken, groupablePlaceholder, normalizedSQLBuilder) {
			// return the token but not write it to the normalizedSQLBuilder
			return
		}

		if headState.inLeadingParenthesesExpression {
			n.appendSpace(token, lastValueToken, &headState.expressionInParentheses, colonCtx)
			n.writeToken(token.Type, token.Value, &headState.expressionInParentheses)
			// Track if we find a SQL command in the leading parentheses
			if token.Type == COMMAND {
				headState.hasCommandInLeadingParentheses = true
			}
			if token.Type == PUNCTUATION && token.Value == "(" {
				headState.parenthesesDepth++
			} else if token.Type == PUNCTUATION && token.Value == ")" {
				headState.parenthesesDepth--
				if headState.parenthesesDepth == 0 {
					headState.inLeadingParenthesesExpression = false
					headState.foundLeadingExpressionInParentheses = true
				}
			}
		} else {
			n.appendSpace(token, lastValueToken, normalizedSQLBuilder, colonCtx)
			n.writeToken(token.Type, token.Value, normalizedSQLBuilder)
		}

		// Track colon context for next token
		if token.Value == ":" {
			colonCtx.hasColon = true
			if lastValueToken != nil {
				colonCtx.tokenTypeBeforeColon = lastValueToken.Type
			} else {
				colonCtx.tokenTypeBeforeColon = EOF // Use EOF as "no token"
			}
		} else if colonCtx.hasColon {
			// Reset after processing the token following the colon
			colonCtx.hasColon = false
			colonCtx.tokenTypeBeforeColon = EOF
		}
	}
}

func (n *Normalizer) shouldStripIdentifierQuotes(token *Token, lastValueToken *LastValueToken) bool {
	if n.config.KeepIdentifierQuotation {
		return false
	}
	if token == nil {
		return true
	}
	if isAliasContext(lastValueToken) && !token.isSimpleIdentifier {
		return false
	}
	// Bracket-quoted identifiers whose content contains whitespace cannot be
	// safely unquoted: the stripped form would produce multiple SQL tokens.
	if strings.ContainsAny(token.Value, " \t\n\r") {
		return false
	}
	return true
}

func isAliasContext(lastValueToken *LastValueToken) bool {
	return lastValueToken != nil && lastValueToken.Type == ALIAS_INDICATOR
}

func (n *Normalizer) writeToken(tokenType TokenType, tokenValue string, normalizedSQLBuilder *strings.Builder) {
	if n.config.UppercaseKeywords && (tokenType == COMMAND || tokenType == KEYWORD) {
		writeASCIIUpper(normalizedSQLBuilder, tokenValue)
	} else {
		normalizedSQLBuilder.WriteString(tokenValue)
	}
}

func (n *Normalizer) isObfuscatedValueGroupable(token *Token, lastValueToken *LastValueToken, groupablePlaceholder *groupablePlaceholder, normalizedSQLBuilder *strings.Builder) bool {
	if token.Value == NumberPlaceholder || token.Value == StringPlaceholder {
		if lastValueToken == nil {
			// if the last token is nil, we know it's the start of groupable placeholders
			return false
		}
		if lastValueToken.Value == "(" || lastValueToken.Value == "[" {
			// if the last token is "(" or "[", and the current token is a placeholder,
			// we know it's the start of groupable placeholders
			// we don't return here because we still need to write the first placeholder
			groupablePlaceholder.groupable = true
		} else if lastValueToken.Value == "," && groupablePlaceholder.groupable {
			return true
		}
	}

	if lastValueToken != nil && (lastValueToken.Value == NumberPlaceholder || lastValueToken.Value == StringPlaceholder) && token.Value == "," && groupablePlaceholder.groupable {
		return true
	}

	if groupablePlaceholder.groupable && (token.Value == ")" || token.Value == "]") {
		// end of groupable placeholders
		groupablePlaceholder.groupable = false
		return false
	}

	if groupablePlaceholder.groupable && token.Value != NumberPlaceholder && token.Value != StringPlaceholder && lastValueToken != nil && lastValueToken.Value == "," {
		// This is a tricky edge case. If we are inside a groupbale block, and the current token is not a placeholder,
		// we not only want to write the current token to the normalizedSQLBuilder, but also write the last comma that we skipped.
		// For example, (?, ARRAY[?, ?, ?]) should be normalized as (?, ARRAY[?])
		normalizedSQLBuilder.WriteString(lastValueToken.Value)
		return false
	}

	return false
}

func (n *Normalizer) appendSpace(token *Token, lastValueToken *LastValueToken, normalizedSQLBuilder *strings.Builder, colonCtx *colonContext) {
	// do not add a space between parentheses if RemoveSpaceBetweenParentheses is true
	if n.config.RemoveSpaceBetweenParentheses && lastValueToken != nil && (lastValueToken.Type == FUNCTION || lastValueToken.Value == "(" || lastValueToken.Value == "[") {
		return
	}

	if n.config.RemoveSpaceBetweenParentheses && (token.Value == ")" || token.Value == "]") {
		return
	}

	// do not add a space between a dot-suffixed identifier and the following identifier,
	// because the lexer splits e.g. t.[Col] into "t." and "[Col]" as separate tokens
	if lastValueToken != nil && len(lastValueToken.Value) > 1 && lastValueToken.Value[len(lastValueToken.Value)-1] == '.' && (token.Type == IDENT || token.Type == QUOTED_IDENT) {
		return
	}

	// do not add a space after a colon when followed by an identifier or quoted identifier,
	// BUT only if the token before the colon was NOT an identifier (to preserve MySQL labels and Snowflake semi-structured access)
	// This handles Oracle bind variables like :param or :"param"
	if lastValueToken != nil && lastValueToken.Value == ":" && (token.Type == IDENT || token.Type == QUOTED_IDENT) {
		if colonCtx.hasColon && colonCtx.tokenTypeBeforeColon != IDENT && colonCtx.tokenTypeBeforeColon != QUOTED_IDENT {
			// This is likely a bind variable (e.g., = :param), not a label (e.g., label : LOOP)
			return
		}
	}

	switch token.Value {
	case ",", ";":
		return
	case "=":
		if lastValueToken != nil && lastValueToken.Value == ":" {
			return
		}
		fallthrough
	default:
		normalizedSQLBuilder.WriteString(" ")
	}
}

func (n *Normalizer) trimNormalizedSQL(normalizedSQL string) string {
	if !n.config.KeepTrailingSemicolon {
		// Remove trailing semicolon
		normalizedSQL = strings.TrimSuffix(normalizedSQL, ";")
	}
	return strings.TrimSpace(normalizedSQL)
}
