// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Datadog (https://www.datadoghq.com/).
// Copyright 2023-present Datadog, Inc.

package sqllexer

import (
	"fmt"
	"testing"
)

// TokenSpec is a simplified token specification for testing
type TokenSpec struct {
	Type  TokenType
	Value string
}

func TestLexer(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		expected  []TokenSpec
		lexerOpts []lexerOption
	}{
		{
			name:  "simple select",
			input: "SELECT * FROM users",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
			},
		},
		{
			name:  "simple select with mixed case keywords",
			input: "sElEcT * fRoM users",
			expected: []TokenSpec{
				{COMMAND, "sElEcT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "fRoM"},
				{SPACE, " "},
				{IDENT, "users"},
			},
		},
		{
			name:  "select with number",
			input: "SELECT id FROM users WHERE id = 1",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{IDENT, "id"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
				{SPACE, " "},
				{KEYWORD, "WHERE"},
				{SPACE, " "},
				{IDENT, "id"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{NUMBER, "1"},
			},
		},
		{
			name:  "simple select with number",
			input: "SELECT * FROM users where id = 1",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
				{SPACE, " "},
				{KEYWORD, "where"},
				{SPACE, " "},
				{IDENT, "id"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{NUMBER, "1"},
			},
		},
		{
			name:  "simple select with number in quotes",
			input: "SELECT * FROM users where id = '1'",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
				{SPACE, " "},
				{KEYWORD, "where"},
				{SPACE, " "},
				{IDENT, "id"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{STRING, "'1'"},
			},
		},
		{
			name:  "simple select with negative number",
			input: "SELECT * FROM users where id = -1",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
				{SPACE, " "},
				{KEYWORD, "where"},
				{SPACE, " "},
				{IDENT, "id"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{NUMBER, "-1"},
			},
		},
		{
			name:  "simple select with string",
			input: "SELECT * FROM users where id = '12'",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
				{SPACE, " "},
				{KEYWORD, "where"},
				{SPACE, " "},
				{IDENT, "id"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{STRING, "'12'"},
			},
		},
		{
			name:  "simple select with boolean",
			input: "SELECT * FROM users where id = true",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
				{SPACE, " "},
				{KEYWORD, "where"},
				{SPACE, " "},
				{IDENT, "id"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{BOOLEAN, "true"},
			},
		},
		{
			name:  "simple select with null",
			input: "SELECT * FROM users where id = null",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
				{SPACE, " "},
				{KEYWORD, "where"},
				{SPACE, " "},
				{IDENT, "id"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{NULL, "null"},
			},
		},
		{
			name:  "simple select with double quoted identifier",
			input: "SELECT * FROM \"users`table\" where id = 1",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{QUOTED_IDENT, "\"users`table\""},
				{SPACE, " "},
				{KEYWORD, "where"},
				{SPACE, " "},
				{IDENT, "id"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{NUMBER, "1"},
			},
		},
		{
			name:  "simple select with single line comment",
			input: "SELECT * FROM users where id = 1 -- comment here",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
				{SPACE, " "},
				{KEYWORD, "where"},
				{SPACE, " "},
				{IDENT, "id"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{NUMBER, "1"},
				{SPACE, " "},
				{COMMENT, "-- comment here"},
			},
		},
		{
			name: "simple select with multi line comment",
			input: `SELECT * /* comment here */ FROM users where id = 1/* comment ` + `
here */`,
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{MULTILINE_COMMENT, "/* comment here */"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
				{SPACE, " "},
				{KEYWORD, "where"},
				{SPACE, " "},
				{IDENT, "id"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{NUMBER, "1"},
				{MULTILINE_COMMENT, "/* comment \nhere */"},
			},
		},
		{
			name:  "simple malformed select",
			input: "SELECT * FROM users where id = 1 and name = 'j",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
				{SPACE, " "},
				{KEYWORD, "where"},
				{SPACE, " "},
				{IDENT, "id"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{NUMBER, "1"},
				{SPACE, " "},
				{KEYWORD, "and"},
				{SPACE, " "},
				{IDENT, "name"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{INCOMPLETE_STRING, "'j"},
			},
		},
		{
			name:  "truncated sql",
			input: "SELECT * FROM users where id = ",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
				{SPACE, " "},
				{KEYWORD, "where"},
				{SPACE, " "},
				{IDENT, "id"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
			},
		},
		{
			name:  "simple select with array of literals",
			input: "SELECT * FROM users where id in (1, '2')",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
				{SPACE, " "},
				{KEYWORD, "where"},
				{SPACE, " "},
				{IDENT, "id"},
				{SPACE, " "},
				{KEYWORD, "in"},
				{SPACE, " "},
				{PUNCTUATION, "("},
				{NUMBER, "1"},
				{PUNCTUATION, ","},
				{SPACE, " "},
				{STRING, "'2'"},
				{PUNCTUATION, ")"},
			},
		},
		{
			name:  "dollar quoted function",
			input: "SELECT $func$INSERT INTO table VALUES ('a', 1, 2)$func$ FROM users",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{DOLLAR_QUOTED_FUNCTION, "$func$INSERT INTO table VALUES ('a', 1, 2)$func$"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
			},
		},
		{
			name:  "dollar quoted string",
			input: "SELECT * FROM users where id = $tag$test$tag$",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
				{SPACE, " "},
				{KEYWORD, "where"},
				{SPACE, " "},
				{IDENT, "id"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{DOLLAR_QUOTED_STRING, "$tag$test$tag$"},
			},
		},
		{
			name:  "dollar quoted string",
			input: "SELECT * FROM users where id = $$test$$",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
				{SPACE, " "},
				{KEYWORD, "where"},
				{SPACE, " "},
				{IDENT, "id"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{DOLLAR_QUOTED_STRING, "$$test$$"},
			},
		},
		{
			name:  "dollar quoted string with underscore and digit in the tag",
			input: "SELECT $tag_name1$secret$tag_name1$",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{DOLLAR_QUOTED_STRING, "$tag_name1$secret$tag_name1$"},
			},
		},
		{
			name:  "dollar quoted string with an underscore tag",
			input: "SELECT $_$x$_$",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{DOLLAR_QUOTED_STRING, "$_$x$_$"},
			},
		},
		{
			name:  "dollar quoted string with a non-ASCII tag",
			input: "SELECT * FROM users where id = $é$test$é$ and a = 1",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
				{SPACE, " "},
				{KEYWORD, "where"},
				{SPACE, " "},
				{IDENT, "id"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{DOLLAR_QUOTED_STRING, "$é$test$é$"},
				{SPACE, " "},
				{KEYWORD, "and"},
				{SPACE, " "},
				{IDENT, "a"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{NUMBER, "1"},
			},
		},
		{
			name:  "truncated dollar quoted string",
			input: "SELECT * FROM users where id = $tag$test",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
				{SPACE, " "},
				{KEYWORD, "where"},
				{SPACE, " "},
				{IDENT, "id"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{INCOMPLETE_STRING, "$tag$test"},
			},
		},
		{
			name:  "dollar sign variable",
			input: "SELECT * FROM users where id = $user_id and name = 'j'",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
				{SPACE, " "},
				{KEYWORD, "where"},
				{SPACE, " "},
				{IDENT, "id"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{IDENT, "$user_id"},
				{SPACE, " "},
				{KEYWORD, "and"},
				{SPACE, " "},
				{IDENT, "name"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{STRING, "'j'"},
			},
		},
		{
			name:  "numbered parameter",
			input: "SELECT * FROM users where id = $1",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
				{SPACE, " "},
				{KEYWORD, "where"},
				{SPACE, " "},
				{IDENT, "id"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{POSITIONAL_PARAMETER, "$1"},
			},
		},
		{
			name:  "identifier with underscore and period",
			input: "SELECT * FROM users where user_id = 2 and users.name = 'j'",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
				{SPACE, " "},
				{KEYWORD, "where"},
				{SPACE, " "},
				{IDENT, "user_id"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{NUMBER, "2"},
				{SPACE, " "},
				{KEYWORD, "and"},
				{SPACE, " "},
				{IDENT, "users.name"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{STRING, "'j'"},
			},
		},
		{
			name:  "select with hex and octal numbers",
			input: "SELECT * FROM users where id = 0x123 and id = 0123",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
				{SPACE, " "},
				{KEYWORD, "where"},
				{SPACE, " "},
				{IDENT, "id"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{NUMBER, "0x123"},
				{SPACE, " "},
				{KEYWORD, "and"},
				{SPACE, " "},
				{IDENT, "id"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{NUMBER, "0123"},
			},
		},
		{
			name:  "select with binary and prefixed octal numbers",
			input: "SELECT * FROM users where flags = 0b1010 and mode = 0O755",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
				{SPACE, " "},
				{KEYWORD, "where"},
				{SPACE, " "},
				{IDENT, "flags"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{NUMBER, "0b1010"},
				{SPACE, " "},
				{KEYWORD, "and"},
				{SPACE, " "},
				{IDENT, "mode"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{NUMBER, "0O755"},
			},
		},
		{
			name:  "select with float numbers and scientific notation",
			input: "SELECT 1.2,1.2e3,1.2e-3,1.2E3,1.2E-3 FROM users",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{NUMBER, "1.2"},
				{PUNCTUATION, ","},
				{NUMBER, "1.2e3"},
				{PUNCTUATION, ","},
				{NUMBER, "1.2e-3"},
				{PUNCTUATION, ","},
				{NUMBER, "1.2E3"},
				{PUNCTUATION, ","},
				{NUMBER, "1.2E-3"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
			},
		},
		{
			name:  "select with double quoted identifier",
			input: `SELECT * FROM "users table"`,
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{QUOTED_IDENT, "\"users table\""},
			},
		},
		{
			name:  "select with double quoted identifier with period",
			input: `SELECT * FROM "public"."users table"`,
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{QUOTED_IDENT, "\"public\".\"users table\""},
			},
		},
		{
			name:  "select with escaped string",
			input: "SELECT * FROM users where id = 'j\\'s'",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
				{SPACE, " "},
				{KEYWORD, "where"},
				{SPACE, " "},
				{IDENT, "id"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{STRING, "'j\\'s'"},
			},
		},
		{
			name:  "select with escaped string",
			input: "SELECT * FROM users where id =?",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
				{SPACE, " "},
				{KEYWORD, "where"},
				{SPACE, " "},
				{IDENT, "id"},
				{SPACE, " "},
				{OPERATOR, "="},
				{OPERATOR, "?"},
			},
		},
		{
			name:  "select with bind parameter",
			input: "SELECT * FROM users where id = :id and name = :1",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
				{SPACE, " "},
				{KEYWORD, "where"},
				{SPACE, " "},
				{IDENT, "id"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{BIND_PARAMETER, ":id"},
				{SPACE, " "},
				{KEYWORD, "and"},
				{SPACE, " "},
				{IDENT, "name"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{BIND_PARAMETER, ":1"},
			},
			lexerOpts: []lexerOption{WithDBMS(DBMSOracle)},
		},
		{
			name:  "select with bind parameter",
			input: "SELECT * FROM users where id = @id and name = @1",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
				{SPACE, " "},
				{KEYWORD, "where"},
				{SPACE, " "},
				{IDENT, "id"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{BIND_PARAMETER, "@id"},
				{SPACE, " "},
				{KEYWORD, "and"},
				{SPACE, " "},
				{IDENT, "name"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{BIND_PARAMETER, "@1"},
			},
		},
		{
			name:  "select with bind parameter using underscore",
			input: "SELECT * FROM users where id = @__my_id",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
				{SPACE, " "},
				{KEYWORD, "where"},
				{SPACE, " "},
				{IDENT, "id"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{BIND_PARAMETER, "@__my_id"},
			},
		},
		{
			name:  "select with system variable",
			input: "SELECT @@VERSION AS SqlServerVersion",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{SYSTEM_VARIABLE, "@@VERSION"},
				{SPACE, " "},
				{ALIAS_INDICATOR, "AS"},
				{SPACE, " "},
				{IDENT, "SqlServerVersion"},
			},
		},
		{
			name:  "SQL Server quoted identifier",
			input: "SELECT [user] FROM [test].[table] WHERE [id] = 1",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{QUOTED_IDENT, "[user]"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{QUOTED_IDENT, "[test].[table]"},
				{SPACE, " "},
				{KEYWORD, "WHERE"},
				{SPACE, " "},
				{QUOTED_IDENT, "[id]"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{NUMBER, "1"},
			},
			lexerOpts: []lexerOption{WithDBMS(DBMSSQLServer)},
		},
		{
			name:  "MySQL backtick quoted identifier",
			input: "SELECT `user` FROM `test`.`table` WHERE `id` = 1",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{QUOTED_IDENT, "`user`"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{QUOTED_IDENT, "`test`.`table`"},
				{SPACE, " "},
				{KEYWORD, "WHERE"},
				{SPACE, " "},
				{QUOTED_IDENT, "`id`"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{NUMBER, "1"},
			},
			lexerOpts: []lexerOption{WithDBMS(DBMSMySQL)},
		},
		{
			name:  "Quoted identifier with non-ascii characters",
			input: `SELECT "test" FROM "fóo"."bar" WHERE "id" = 1`,
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{QUOTED_IDENT, `"test"`},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{QUOTED_IDENT, `"fóo"."bar"`},
				{SPACE, " "},
				{KEYWORD, "WHERE"},
				{SPACE, " "},
				{QUOTED_IDENT, `"id"`},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{NUMBER, "1"},
			},
		},
		{
			name:  "Tokenize function",
			input: "SELECT count(*) FROM users",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{FUNCTION, "count"},
				{PUNCTUATION, "("},
				{WILDCARD, "*"},
				{PUNCTUATION, ")"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
			},
		},
		{
			name:  "Tokenize temp table",
			input: `SELECT * FROM #temp`,
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "#temp"},
			},
			lexerOpts: []lexerOption{WithDBMS(DBMSSQLServer)},
		},
		{
			name:  "MySQL comment",
			input: `SELECT * FROM users # comment`,
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
				{SPACE, " "},
				{COMMENT, "# comment"},
			},
			lexerOpts: []lexerOption{WithDBMS(DBMSMySQL)},
		},
		{
			name:  "drop table if exists",
			input: `DROP TABLE IF EXISTS users`,
			expected: []TokenSpec{
				{COMMAND, "DROP"},
				{SPACE, " "},
				{KEYWORD, "TABLE"},
				{SPACE, " "},
				{KEYWORD, "IF"},
				{SPACE, " "},
				{KEYWORD, "EXISTS"},
				{SPACE, " "},
				{IDENT, "users"},
			},
		},
		{
			name:  "select only",
			input: "SELECT * FROM ONLY tab1 where id = 1",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{KEYWORD, "ONLY"},
				{SPACE, " "},
				{IDENT, "tab1"},
				{SPACE, " "},
				{KEYWORD, "where"},
				{SPACE, " "},
				{IDENT, "id"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{NUMBER, "1"},
			},
		},
		{
			name:  "extracts n'th element of JSON array",
			input: `SELECT data::json -> 2 FROM users`,
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{IDENT, "data"},
				{OPERATOR, "::"},
				{IDENT, "json"},
				{SPACE, " "},
				{JSON_OP, "->"},
				{SPACE, " "},
				{NUMBER, "2"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
			},
		},
		{
			name:  "extracts JSON object field with the given key",
			input: `SELECT data::json -> 'key' FROM users`,
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{IDENT, "data"},
				{OPERATOR, "::"},
				{IDENT, "json"},
				{SPACE, " "},
				{JSON_OP, "->"},
				{SPACE, " "},
				{STRING, "'key'"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
			},
		},
		{
			name:  "extracts n'th element of JSON array, as text",
			input: `SELECT data::json ->> 2 FROM users`,
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{IDENT, "data"},
				{OPERATOR, "::"},
				{IDENT, "json"},
				{SPACE, " "},
				{JSON_OP, "->>"},
				{SPACE, " "},
				{NUMBER, "2"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
			},
		},
		{
			name:  "extracts JSON object field with the given key, as text",
			input: `SELECT data::json ->> 'key' FROM users`,
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{IDENT, "data"},
				{OPERATOR, "::"},
				{IDENT, "json"},
				{SPACE, " "},
				{JSON_OP, "->>"},
				{SPACE, " "},
				{STRING, "'key'"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
			},
		},
		{
			name:  "extracts JSON sub-object at the specified path",
			input: `SELECT data::json #> '{key1,key2}' FROM users`,
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{IDENT, "data"},
				{OPERATOR, "::"},
				{IDENT, "json"},
				{SPACE, " "},
				{JSON_OP, "#>"},
				{SPACE, " "},
				{STRING, "'{key1,key2}'"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
			},
		},
		{
			name:  "extracts JSON sub-object at the specified path as text",
			input: `SELECT data::json #>> '{key1,key2}' FROM users`,
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{IDENT, "data"},
				{OPERATOR, "::"},
				{IDENT, "json"},
				{SPACE, " "},
				{JSON_OP, "#>>"},
				{SPACE, " "},
				{STRING, "'{key1,key2}'"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
			},
		},
		{
			name:  "JSON path return any item for the specified JSON value",
			input: `SELECT data::jsonb @? '$.a[*] ? (@ > 2)' FROM users`,
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{IDENT, "data"},
				{OPERATOR, "::"},
				{IDENT, "jsonb"},
				{SPACE, " "},
				{JSON_OP, "@?"},
				{SPACE, " "},
				{STRING, "'$.a[*] ? (@ > 2)'"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
			},
		},
		{
			name:  "JSON path predicate check for the specified JSON value",
			input: `SELECT data::jsonb @@ '$.a[*] > 2' FROM users`,
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{IDENT, "data"},
				{OPERATOR, "::"},
				{IDENT, "jsonb"},
				{SPACE, " "},
				{JSON_OP, "@@"},
				{SPACE, " "},
				{STRING, "'$.a[*] > 2'"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "users"},
			},
		},
		{
			name:  "create procedure",
			input: `CREATE PROCEDURE test_proc (IN param1 INT, OUT param2 VARCHAR(255))`,
			expected: []TokenSpec{
				{COMMAND, "CREATE"},
				{SPACE, " "},
				{PROC_INDICATOR, "PROCEDURE"},
				{SPACE, " "},
				{IDENT, "test_proc"},
				{SPACE, " "},
				{PUNCTUATION, "("},
				{KEYWORD, "IN"},
				{SPACE, " "},
				{IDENT, "param1"},
				{SPACE, " "},
				{IDENT, "INT"},
				{PUNCTUATION, ","},
				{SPACE, " "},
				{KEYWORD, "OUT"},
				{SPACE, " "},
				{IDENT, "param2"},
				{SPACE, " "},
				{FUNCTION, "VARCHAR"},
				{PUNCTUATION, "("},
				{NUMBER, "255"},
				{PUNCTUATION, ")"},
				{PUNCTUATION, ")"},
			},
		},
		{
			name:  "escape character",
			input: `SELECT E'\c'`,
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{IDENT, "E"},
				{STRING, `'\c'`},
			},
		},
		{
			name:  "unknown character",
			input: `\c`, // \c is a psql command but not a valid postgres sql
			expected: []TokenSpec{
				{UNKNOWN, `\`},
				{IDENT, "c"},
			},
		},
		{
			name:  "mysql comment",
			input: "#1",
			expected: []TokenSpec{
				{COMMENT, "#1"},
			},
			lexerOpts: []lexerOption{WithDBMS(DBMSMySQL)},
		},
		{
			name:  "string with escaped characters",
			input: `SELECT 1 WHERE 'test_temp_test' LIKE '%\_temp\_%' ESCAPE '\'`,
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{NUMBER, "1"},
				{SPACE, " "},
				{KEYWORD, "WHERE"},
				{SPACE, " "},
				{STRING, "'test_temp_test'"},
				{SPACE, " "},
				{KEYWORD, "LIKE"},
				{SPACE, " "},
				{STRING, `'%\_temp\_%'`},
				{SPACE, " "},
				{KEYWORD, "ESCAPE"},
				{SPACE, " "},
				{STRING, `'\'`},
			},
		},
		{
			// In SQL Server, backslash is not a string escape character
			// (quotes are escaped by doubling: ''). A string literal containing a
			// lone backslash, e.g. ESCAPE '\', must terminate at its closing quote
			// even when more SQL follows.
			name:  "sqlserver escape backslash mid-query",
			input: `SELECT * FROM t WHERE x LIKE '%a%' ESCAPE '\' AND y = 1`,
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "t"},
				{SPACE, " "},
				{KEYWORD, "WHERE"},
				{SPACE, " "},
				{IDENT, "x"},
				{SPACE, " "},
				{KEYWORD, "LIKE"},
				{SPACE, " "},
				{STRING, `'%a%'`},
				{SPACE, " "},
				{KEYWORD, "ESCAPE"},
				{SPACE, " "},
				{STRING, `'\'`},
				{SPACE, " "},
				{KEYWORD, "AND"},
				{SPACE, " "},
				{IDENT, "y"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{NUMBER, "1"},
			},
			lexerOpts: []lexerOption{WithDBMS(DBMSSQLServer)},
		},
		{
			// Oracle also does not treat backslash as a string escape character.
			name:  "oracle escape backslash mid-query",
			input: `SELECT * FROM t WHERE x LIKE '%a%' ESCAPE '\' AND y = 1`,
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "t"},
				{SPACE, " "},
				{KEYWORD, "WHERE"},
				{SPACE, " "},
				{IDENT, "x"},
				{SPACE, " "},
				{KEYWORD, "LIKE"},
				{SPACE, " "},
				{STRING, `'%a%'`},
				{SPACE, " "},
				{KEYWORD, "ESCAPE"},
				{SPACE, " "},
				{STRING, `'\'`},
				{SPACE, " "},
				{KEYWORD, "AND"},
				{SPACE, " "},
				{IDENT, "y"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{NUMBER, "1"},
			},
			lexerOpts: []lexerOption{WithDBMS(DBMSOracle)},
		},
		{
			// Oracle alternative quoting: a quote inside q'[...]' does not end the
			// literal, only the closing delimiter followed by a quote does.
			name:  "oracle alternative quoted strings",
			input: "SELECT q'[it's]', nQ'{a 'b'}', q'!x!', q'[cut it's",
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{STRING, "q'[it's]'"},
				{PUNCTUATION, ","},
				{SPACE, " "},
				{STRING, "nQ'{a 'b'}'"},
				{PUNCTUATION, ","},
				{SPACE, " "},
				{STRING, "q'!x!'"},
				{PUNCTUATION, ","},
				{SPACE, " "},
				{INCOMPLETE_STRING, "q'[cut it's"},
			},
			lexerOpts: []lexerOption{WithDBMS(DBMSOracle)},
		},
		{
			// PostgreSQL standard strings (standard_conforming_strings, the default
			// since 9.1) do not treat backslash as an escape. A quote inside a
			// literal is written by doubling it, so '\' followed by another quote
			// is a literal backslash plus an embedded quote, not an escaped quote.
			// https://github.com/DataDog/go-sqllexer/issues/63
			name:  "postgres backslash before quote stays inside the literal",
			input: `INSERT INTO restaurants VALUES ('Bob\''s Burgers');`,
			expected: []TokenSpec{
				{COMMAND, "INSERT"},
				{SPACE, " "},
				{KEYWORD, "INTO"},
				{SPACE, " "},
				{IDENT, "restaurants"},
				{SPACE, " "},
				{KEYWORD, "VALUES"},
				{SPACE, " "},
				{PUNCTUATION, "("},
				{STRING, `'Bob\''s Burgers'`},
				{PUNCTUATION, ")"},
				{PUNCTUATION, ";"},
			},
			lexerOpts: []lexerOption{WithDBMS(DBMSPostgres)},
		},
		{
			// Same rule as SQL Server and Oracle: ESCAPE '\' must end at the
			// closing quote when more SQL follows.
			name:  "postgres escape backslash mid-query",
			input: `SELECT * FROM t WHERE x LIKE '%a%' ESCAPE '\' AND y = 1`,
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "t"},
				{SPACE, " "},
				{KEYWORD, "WHERE"},
				{SPACE, " "},
				{IDENT, "x"},
				{SPACE, " "},
				{KEYWORD, "LIKE"},
				{SPACE, " "},
				{STRING, `'%a%'`},
				{SPACE, " "},
				{KEYWORD, "ESCAPE"},
				{SPACE, " "},
				{STRING, `'\'`},
				{SPACE, " "},
				{KEYWORD, "AND"},
				{SPACE, " "},
				{IDENT, "y"},
				{SPACE, " "},
				{OPERATOR, "="},
				{SPACE, " "},
				{NUMBER, "1"},
			},
			lexerOpts: []lexerOption{WithDBMS(DBMSPostgres)},
		},
		{
			// '' is the standard-SQL escaped quote. The pair is one literal,
			// not two adjacent strings.
			name:  "postgres doubled quote is one string",
			input: `INSERT INTO restaurants VALUES ('Bob''s Burgers');`,
			expected: []TokenSpec{
				{COMMAND, "INSERT"},
				{SPACE, " "},
				{KEYWORD, "INTO"},
				{SPACE, " "},
				{IDENT, "restaurants"},
				{SPACE, " "},
				{KEYWORD, "VALUES"},
				{SPACE, " "},
				{PUNCTUATION, "("},
				{STRING, `'Bob''s Burgers'`},
				{PUNCTUATION, ")"},
				{PUNCTUATION, ";"},
			},
			lexerOpts: []lexerOption{WithDBMS(DBMSPostgres)},
		},
		{
			// Escape-string syntax (E'...') still uses backslash escapes.
			// A fix for ordinary strings must leave this form intact.
			name:  "postgres escape string keeps backslash escapes",
			input: `SELECT E'Bob\'s Burgers'`,
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{IDENT, "E"},
				{STRING, `'Bob\'s Burgers'`},
			},
			lexerOpts: []lexerOption{WithDBMS(DBMSPostgres)},
		},
		{
			name:  "postgres lowercase escape string keeps backslash escapes",
			input: `SELECT e'Bob\'s Burgers'`,
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{IDENT, "e"},
				{STRING, `'Bob\'s Burgers'`},
			},
			lexerOpts: []lexerOption{WithDBMS(DBMSPostgres)},
		},
		{
			// '' is also an escaped quote inside an escape string.
			name:  "postgres escape string doubled quote is one string",
			input: `SELECT E'Bob''s Burgers'`,
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{IDENT, "E"},
				{STRING, `'Bob''s Burgers'`},
			},
			lexerOpts: []lexerOption{WithDBMS(DBMSPostgres)},
		},
		{
			// The E in someValue is the tail of an identifier, not an escape-string marker.
			name:  "postgres identifier ending in E is not an escape string",
			input: `SELECT someValue'Bob\''s Burgers'`,
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{IDENT, "someValue"},
				{STRING, `'Bob\''s Burgers'`},
			},
			lexerOpts: []lexerOption{WithDBMS(DBMSPostgres)},
		},
		{
			name:  "simple select with multiline comments as separators",
			input: `SELECT/**/*/**/FROM/**/test`,
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{MULTILINE_COMMENT, "/**/"},
				{WILDCARD, "*"},
				{MULTILINE_COMMENT, "/**/"},
				{KEYWORD, "FROM"},
				{MULTILINE_COMMENT, "/**/"},
				{IDENT, "test"},
			},
		},
		{
			name:  "VACUUM should be classified as COMMAND",
			input: "VACUUM ANALYZE my_table",
			expected: []TokenSpec{
				{COMMAND, "VACUUM"},
				{SPACE, " "},
				{KEYWORD, "ANALYZE"},
				{SPACE, " "},
				{IDENT, "my_table"},
			},
		},
		{
			name:  "vacuum lowercase should be classified as COMMAND",
			input: "vacuum analyze my_table",
			expected: []TokenSpec{
				{COMMAND, "vacuum"},
				{SPACE, " "},
				{KEYWORD, "analyze"},
				{SPACE, " "},
				{IDENT, "my_table"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lexer := New(tt.input, tt.lexerOpts...)
			i := 0

			for {
				got := lexer.Scan()
				if got.Type == EOF {
					if i != len(tt.expected) {
						t.Errorf("got %d tokens, want %d", i, len(tt.expected))
					}
					break
				}

				if i >= len(tt.expected) {
					t.Errorf("got more tokens than expected at position %d", i)
					break
				}

				want := tt.expected[i]
				if got.Type != want.Type {
					t.Errorf("token[%d] got type %v, want %v", i, got.Type, want.Type)
				}
				if got.Value != want.Value {
					t.Errorf("token[%d] got value %q, want %q", i, got.Value, want.Value)
				}

				i++
			}
		})
	}
}

func TestLexerSignedPrefixedAndSeparatedNumbers(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []TokenSpec
	}{
		{name: "signed binary", input: "-0b1010", expected: []TokenSpec{{NUMBER, "-0b1010"}}},
		{name: "signed hex", input: "-0X1f", expected: []TokenSpec{{NUMBER, "-0X1f"}}},
		{name: "positive octal", input: "+0o17", expected: []TokenSpec{{NUMBER, "+0o17"}}},
		{name: "signed decimal is unchanged", input: "-1.2e-3", expected: []TokenSpec{{NUMBER, "-1.2e-3"}}},
		{name: "signed leading zero stays decimal", input: "-0129", expected: []TokenSpec{{NUMBER, "-0129"}}},
		{name: "binary separators", input: "0b1010_1010", expected: []TokenSpec{{NUMBER, "0b1010_1010"}}},
		{name: "binary separator before first digit", input: "0B_10", expected: []TokenSpec{{NUMBER, "0B_10"}}},
		{name: "octal separators", input: "0o7_55", expected: []TokenSpec{{NUMBER, "0o7_55"}}},
		{name: "octal separator before first digit", input: "0O_7", expected: []TokenSpec{{NUMBER, "0O_7"}}},
		{name: "hex separators", input: "0xFF_FF", expected: []TokenSpec{{NUMBER, "0xFF_FF"}}},
		{name: "hex separator before first digit", input: "0x_ff", expected: []TokenSpec{{NUMBER, "0x_ff"}}},
		{name: "decimal separators", input: "1_000_000", expected: []TokenSpec{{NUMBER, "1_000_000"}}},
		{name: "fraction and exponent separators", input: "1_000.50e-1_2", expected: []TokenSpec{{NUMBER, "1_000.50e-1_2"}}},
		{name: "signed decimal separator", input: "-1_000", expected: []TokenSpec{{NUMBER, "-1_000"}}},
		{name: "legacy octal separator", input: "012_3", expected: []TokenSpec{{NUMBER, "012_3"}}},
		// A separator counts only when a digit follows it.
		{name: "trailing separator", input: "1_000_", expected: []TokenSpec{{NUMBER, "1_000"}, {IDENT, "_"}}},
		{name: "doubled separator", input: "1__000", expected: []TokenSpec{{NUMBER, "1"}, {IDENT, "__000"}}},
		{name: "bare binary prefix", input: "0b", expected: []TokenSpec{{NUMBER, "0"}, {IDENT, "b"}}},
		{name: "binary prefix without a binary digit", input: "0b2", expected: []TokenSpec{{NUMBER, "0"}, {IDENT, "b2"}}},
		{name: "binary prefix with only a separator", input: "0b_", expected: []TokenSpec{{NUMBER, "0"}, {IDENT, "b_"}}},
		{name: "octal prefix without an octal digit", input: "0o8", expected: []TokenSpec{{NUMBER, "0"}, {IDENT, "o8"}}},
		{name: "signed bare prefix", input: "-0b", expected: []TokenSpec{{NUMBER, "-0"}, {IDENT, "b"}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lexer := New(tt.input)
			for i, want := range tt.expected {
				got := lexer.Scan()
				if got.Type != want.Type || got.Value != want.Value {
					t.Fatalf("token[%d] got {%v %q}, want {%v %q}", i, got.Type, got.Value, want.Type, want.Value)
				}
			}
			if got := lexer.Scan(); got.Type != EOF {
				t.Fatalf("got extra token {%v %q}", got.Type, got.Value)
			}
		})
	}
}

func TestLexerMySQLQualifiedIdentifiersWithSpaces(t *testing.T) {
	tests := []struct {
		name           string
		input          string
		expectedType   TokenType
		expectedValue  string
		expectedNext   *TokenSpec
		expectedDigits bool
	}{
		{
			name:          "unquoted",
			input:         "mydb . table",
			expectedType:  IDENT,
			expectedValue: "mydb.table",
		},
		{
			name:          "quoted and partially quoted",
			input:         "`mydb` . table . `column`",
			expectedType:  QUOTED_IDENT,
			expectedValue: "`mydb`.table.`column`",
		},
		{
			name:          "keyword component",
			input:         "mydb . select",
			expectedType:  IDENT,
			expectedValue: "mydb.select",
		},
		{
			name:          "unicode components",
			input:         "édb . 表 . column",
			expectedType:  IDENT,
			expectedValue: "édb.表.column",
		},
		{
			name:          "space after consumed dot",
			input:         "mydb. table",
			expectedType:  IDENT,
			expectedValue: "mydb.table",
		},
		{
			name:           "digit metadata",
			input:          "mydb . tenant42",
			expectedType:   IDENT,
			expectedValue:  "mydb.tenant42",
			expectedDigits: true,
		},
		{
			name:          "unquoted name before parentheses",
			input:         "mydb . table(id)",
			expectedType:  FUNCTION,
			expectedValue: "mydb.table",
			expectedNext:  &TokenSpec{Type: PUNCTUATION, Value: "("},
		},
		{
			name:          "qualified wildcard",
			input:         "mydb . table . *",
			expectedType:  IDENT,
			expectedValue: "mydb.table.",
			expectedNext:  &TokenSpec{Type: WILDCARD, Value: "*"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lexer := New(tt.input, WithDBMS(DBMSMySQL))
			token := lexer.Scan()
			if token.Type != tt.expectedType {
				t.Fatalf("got token type %v, want %v", token.Type, tt.expectedType)
			}
			if token.Value != tt.expectedValue {
				t.Fatalf("got token value %q, want %q", token.Value, tt.expectedValue)
			}
			if token.hasDigits != tt.expectedDigits {
				t.Fatalf("got hasDigits %v, want %v", token.hasDigits, tt.expectedDigits)
			}

			if tt.expectedNext == nil {
				if next := lexer.Scan(); next.Type != EOF {
					t.Fatalf("got trailing token %#v, want EOF", next)
				}
				return
			}

			next := lexer.Scan()
			if next.Type != tt.expectedNext.Type || next.Value != tt.expectedNext.Value {
				t.Fatalf("got next token %#v, want %#v", next, *tt.expectedNext)
			}
		})
	}
}

func TestLexerQualifiedIdentifierSpacingIsMySQLSpecific(t *testing.T) {
	lexer := New("mydb . table")
	expected := []TokenSpec{
		{Type: IDENT, Value: "mydb"},
		{Type: SPACE, Value: " "},
		{Type: PUNCTUATION, Value: "."},
		{Type: SPACE, Value: " "},
		{Type: KEYWORD, Value: "table"},
	}

	for i, want := range expected {
		got := lexer.Scan()
		if got.Type != want.Type || got.Value != want.Value {
			t.Fatalf("token[%d] got %#v, want %#v", i, got, want)
		}
	}
}

func TestLexerMySQLAdjacentQuotedRoutineKeepsTokenType(t *testing.T) {
	lexer := New("`database`.`func42`()", WithDBMS(DBMSMySQL))
	token := lexer.Scan()

	if token.Type != QUOTED_IDENT {
		t.Fatalf("got token type %v, want %v", token.Type, QUOTED_IDENT)
	}
	if token.Value != "`database`.`func42`" {
		t.Fatalf("got token value %q, want %q", token.Value, "`database`.`func42`")
	}
	if !token.hasDigits {
		t.Fatal("expected quoted routine token to retain its digit metadata")
	}
}

func TestLexerMySQLQualifiedIdentifierRequiresScannableComponent(t *testing.T) {
	lexer := New("mydb .߂", WithDBMS(DBMSMySQL))
	expected := []TokenSpec{
		{Type: IDENT, Value: "mydb"},
		{Type: SPACE, Value: " "},
		{Type: PUNCTUATION, Value: "."},
		{Type: UNKNOWN, Value: "߂"},
	}

	for i, want := range expected {
		got := lexer.Scan()
		if got.Type != want.Type || got.Value != want.Value {
			t.Fatalf("token[%d] got %#v, want %#v", i, got, want)
		}
	}
}

func TestLexerIdentifierWithDigits(t *testing.T) {
	tests := []struct {
		input          string
		expectedTokens []TokenSpec
		expectedDigits []bool
		lexerOpts      []lexerOption
	}{
		{
			input: `abc123`,
			expectedTokens: []TokenSpec{
				{IDENT, "abc123"},
			},
			expectedDigits: []bool{
				true,
			},
		},
		{
			input: `abc123def456`,
			expectedTokens: []TokenSpec{
				{IDENT, "abc123def456"},
			},
			expectedDigits: []bool{
				true,
			},
		},
		{
			input: `abc123 bc12d456, "c123ef"`,
			expectedTokens: []TokenSpec{
				{IDENT, "abc123"},
				{SPACE, " "},
				{IDENT, "bc12d456"},
				{PUNCTUATION, ","},
				{SPACE, " "},
				{QUOTED_IDENT, `"c123ef"`},
			},
			expectedDigits: []bool{
				true,
				false,
				true,
				false,
				false,
				true,
			},
		},
	}

	for _, tt := range tests {
		t.Run("", func(t *testing.T) {
			lexer := New(tt.input, tt.lexerOpts...)
			i := 0

			for {
				got := lexer.Scan()
				if got.Type == EOF {
					if i != len(tt.expectedTokens) {
						t.Errorf("got %d tokens, want %d", i, len(tt.expectedTokens))
					}
					break
				}

				if i >= len(tt.expectedTokens) {
					t.Errorf("got more tokens than expected at position %d", i)
					break
				}

				want := tt.expectedTokens[i]
				if got.Type != want.Type {
					t.Errorf("token[%d] got type %v, want %v", i, got.Type, want.Type)
				}
				if got.Value != want.Value {
					t.Errorf("token[%d] got value %q, want %q", i, got.Value, want.Value)
				}

				if i < len(tt.expectedDigits) {
					if got.hasDigits != tt.expectedDigits[i] {
						t.Errorf("token[%d] got %v digits, want %v", i, got.hasDigits, tt.expectedDigits[i])
					}
				}

				i++
			}
		})
	}
}

func TestLexerIdentifierWithQuotes(t *testing.T) {
	tests := []struct {
		input          string
		expectedTokens []TokenSpec
		expectedQuotes bool
		lexerOpts      []lexerOption
	}{
		{
			input: `"abc"`,
			expectedTokens: []TokenSpec{
				{QUOTED_IDENT, `"abc"`},
			},
			expectedQuotes: true,
		},
		{
			input: `"abc"."def"`,
			expectedTokens: []TokenSpec{
				{QUOTED_IDENT, `"abc"."def"`},
			},
			expectedQuotes: true,
		},
		{
			input: `"fóo"."bar"`,
			expectedTokens: []TokenSpec{
				{QUOTED_IDENT, `"fóo"."bar"`},
			},
			expectedQuotes: true,
		},
		{
			input: `SELECT "fóo"."`,
			expectedTokens: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{ERROR, `"fóo"."`},
			},
			expectedQuotes: false,
		},
	}

	for _, tt := range tests {
		t.Run("", func(t *testing.T) {
			lexer := New(tt.input, tt.lexerOpts...)
			i := 0

			for {
				got := lexer.Scan()
				if got.Type == EOF {
					if i != len(tt.expectedTokens) {
						t.Errorf("got %d tokens, want %d", i, len(tt.expectedTokens))
					}
					break
				}

				if i >= len(tt.expectedTokens) {
					t.Errorf("got more tokens than expected at position %d", i)
					break
				}

				want := tt.expectedTokens[i]
				if got.Type != want.Type {
					t.Errorf("token[%d] got type %v, want %v", i, got.Type, want.Type)
				}
				if got.Value != want.Value {
					t.Errorf("token[%d] got value %q, want %q", i, got.Value, want.Value)
				}

				if got.hasQuotes != tt.expectedQuotes {
					t.Errorf("token[%d] got %v quotes, want %v", i, got.hasQuotes, tt.expectedQuotes)
				}

				i++
			}
		})
	}
}

func TestLexerUnicode(t *testing.T) {
	tests := []struct {
		input     string
		expected  []TokenSpec
		lexerOpts []lexerOption
	}{
		{
			input: `abc`,
			expected: []TokenSpec{
				{IDENT, "abc"},
			},
		},
		{
			input: `Descripció_CAT`,
			expected: []TokenSpec{
				{IDENT, "Descripció_CAT"},
			},
		},
		{
			input: `世界`,
			expected: []TokenSpec{
				{IDENT, "世界"},
			},
		},
		{
			input: `こんにちは`,
			expected: []TokenSpec{
				{IDENT, "こんにちは"},
			},
		},
		{
			input: `안녕하세요`,
			expected: []TokenSpec{
				{IDENT, "안녕하세요"},
			},
		},
		{
			input: `über`,
			expected: []TokenSpec{
				{IDENT, `über`},
			},
		},
		{
			input: `résumé`,
			expected: []TokenSpec{
				{IDENT, "résumé"},
			},
		},
		{
			input: `"über"`,
			expected: []TokenSpec{
				{QUOTED_IDENT, `"über"`},
			},
		},
		// Multi-byte UTF-8 characters that are not valid identifiers should be
		// tokenized as single UNKNOWN tokens, not split into individual bytes.
		// This is a regression test for scanUnknown() byte-splitting bug.
		{
			input: "，", // Full-width comma U+FF0C (3 bytes)
			expected: []TokenSpec{
				{UNKNOWN, "，"},
			},
		},
		{
			input: "🔥", // Emoji U+1F525 (4 bytes)
			expected: []TokenSpec{
				{UNKNOWN, "🔥"},
			},
		},
		{
			input: "SELECT a， b FROM t", // Full-width comma in query
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{IDENT, "a"},
				{UNKNOWN, "，"},
				{SPACE, " "},
				{IDENT, "b"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "t"},
			},
		},
		// Quoted identifiers with multi-byte UTF-8 characters should be tokenized
		// correctly without splitting bytes. This is a regression test for
		// scanDoubleQuotedIdentifier() byte-splitting bug.
		{
			input: `"世界"`, // 3-byte UTF-8 characters
			expected: []TokenSpec{
				{QUOTED_IDENT, `"世界"`},
			},
		},
		{
			input: `"café"`, // 2-byte UTF-8 character
			expected: []TokenSpec{
				{QUOTED_IDENT, `"café"`},
			},
		},
		{
			input: `SELECT * FROM "日本語テーブル"`, // Japanese table name
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{WILDCARD, "*"},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{QUOTED_IDENT, `"日本語テーブル"`},
			},
		},
		// Truncated UTF-8 inside quoted identifier should not cause the lexer
		// to skip over the closing quote. This is a regression test for using
		// utf8.DecodeRuneInString() instead of utf8.RuneLen() which returns 3
		// for RuneError, causing bytes to be skipped incorrectly.
		{
			input: "SELECT \"ab\xe4\xb8\" FROM t", // 2 bytes of 3-byte UTF-8 char
			expected: []TokenSpec{
				{COMMAND, "SELECT"},
				{SPACE, " "},
				{QUOTED_IDENT, "\"ab\xe4\xb8\""},
				{SPACE, " "},
				{KEYWORD, "FROM"},
				{SPACE, " "},
				{IDENT, "t"},
			},
		},
	}

	for _, tt := range tests {
		t.Run("", func(t *testing.T) {
			lexer := New(tt.input, tt.lexerOpts...)
			i := 0
			for {
				got := lexer.Scan()
				if got.Type == EOF {
					break
				}
				want := tt.expected[i]
				if got.Type != want.Type {
					t.Errorf("token[%d] got type %v, want %v", i, got.Type, want.Type)
				}
				if got.Value != want.Value {
					t.Errorf("token[%d] got value %q, want %q", i, got.Value, want.Value)
				}
				i++
			}
		})
	}
}

func ExampleLexer() {
	query := "SELECT * FROM users WHERE id = 1"
	lexer := New(query)

	// Print tokens one by one
	for {
		token := lexer.Scan()
		if token.Type == EOF {
			break
		}
		fmt.Println(token)
	}
}

func TestLexerMixedQuoteQualifiedIdentifier(t *testing.T) {
	t.Run("unquoted schema, quoted table", func(t *testing.T) {
		lexer := New(`example_schema."orders-hyphen"`)
		token := lexer.Scan()
		if token.Type != IDENT || token.Value != `example_schema."orders-hyphen"` {
			t.Fatalf("expected complete qualified identifier, got %v %q", token.Type, token.Value)
		}
		if token := lexer.Scan(); token.Type != EOF {
			t.Fatalf("expected EOF, got %v %q", token.Type, token.Value)
		}
	})

	t.Run("quoted schema, unquoted table", func(t *testing.T) {
		lexer := New(`"example_schema".orders_underscore`) // unquoted hyphen would not be part of a table name, using underscore here
		token := lexer.Scan()
		if token.Type != QUOTED_IDENT || token.Value != `"example_schema".orders_underscore` {
			t.Fatalf("expected complete qualified identifier, got %v %q", token.Type, token.Value)
		}
		if token := lexer.Scan(); token.Type != EOF {
			t.Fatalf("expected EOF, got %v %q", token.Type, token.Value)
		}
	})

	t.Run("quoted schema, quoted table", func(t *testing.T) {
		lexer := New(`"example_schema"."orders-hyphen"`)
		token := lexer.Scan()
		if token.Type != QUOTED_IDENT || token.Value != `"example_schema"."orders-hyphen"` {
			t.Fatalf("expected complete qualified identifier, got %v %q", token.Type, token.Value)
		}
		if token := lexer.Scan(); token.Type != EOF {
			t.Fatalf("expected EOF, got %v %q", token.Type, token.Value)
		}
	})
	t.Run("several mixed quoted and unquoted components", func(t *testing.T) {
		input := `a."b".c."d-e"`
		lexer := New(input)
		token := lexer.Scan()
		if token.Type != IDENT || token.Value != input {
			t.Fatalf("expected complete qualified identifier, got %v %q", token.Type, token.Value)
		}
		if token := lexer.Scan(); token.Type != EOF {
			t.Fatalf("expected EOF, got %v %q", token.Type, token.Value)
		}
	})

	tests := []struct {
		name      string
		input     string
		lexerOpts []lexerOption
		expected  []TokenSpec
	}{
		{
			name:     "quote not after a dot is an identifier character",
			input:    `ab"cd-e`,
			expected: []TokenSpec{{IDENT, `ab"cd`}, {OPERATOR, "-"}, {IDENT, "e"}},
		},
		{
			name:     "unterminated quoted component",
			input:    `s."t-x`,
			expected: []TokenSpec{{IDENT, `s."t`}, {OPERATOR, "-"}, {IDENT, "x"}},
		},
		{
			name:      "mysql does not open a quoted component",
			input:     `s."t-x"`,
			lexerOpts: []lexerOption{WithDBMS(DBMSMySQL)},
			expected:  []TokenSpec{{IDENT, `s."t`}, {OPERATOR, "-"}, {IDENT, `x"`}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lexer := New(tt.input, tt.lexerOpts...)
			for _, want := range tt.expected {
				token := lexer.Scan()
				if token.Type != want.Type || token.Value != want.Value {
					t.Fatalf("expected %v %q, got %v %q", want.Type, want.Value, token.Type, token.Value)
				}
			}
			if token := lexer.Scan(); token.Type != EOF {
				t.Fatalf("expected EOF, got %v %q", token.Type, token.Value)
			}
		})
	}
}

func TestOptionsBehaviorAndZeroAllocs(t *testing.T) {
	t.Run("obfuscator options toggle both ways", func(t *testing.T) {
		o := NewObfuscator(
			WithReplaceDigits(true),
			WithReplacePositionalParameter(true),
			WithReplaceBoolean(true),
			WithReplaceNull(true),
			WithKeepISPredicate(true),
			WithDollarQuotedFunc(true),
			WithKeepJsonPath(true),
			WithReplaceBindParameter(true),
		)
		wantTrue := obfuscatorConfig{
			ReplaceDigits:              true,
			ReplacePositionalParameter: true,
			ReplaceBoolean:             true,
			ReplaceNull:                true,
			KeepISPredicate:            true,
			DollarQuotedFunc:           true,
			KeepJsonPath:               true,
			ReplaceBindParameter:       true,
		}
		assertEqual(t, wantTrue, o.config)

		oFalse := NewObfuscator(
			WithReplaceDigits(true), WithReplaceDigits(false),
			WithReplacePositionalParameter(true), WithReplacePositionalParameter(false),
			WithReplaceBoolean(true), WithReplaceBoolean(false),
			WithReplaceNull(true), WithReplaceNull(false),
			WithKeepISPredicate(true), WithKeepISPredicate(false),
			WithDollarQuotedFunc(true), WithDollarQuotedFunc(false),
			WithKeepJsonPath(true), WithKeepJsonPath(false),
			WithReplaceBindParameter(true), WithReplaceBindParameter(false),
		)
		assertEqual(t, obfuscatorConfig{}, oFalse.config)
	})

	t.Run("normalizer options toggle both ways", func(t *testing.T) {
		n := NewNormalizer(
			WithCollectTables(true),
			WithCollectCommands(true),
			WithCollectComments(true),
			WithKeepSQLAlias(true),
			WithUppercaseKeywords(true),
			WithCollectProcedures(true),
			WithRemoveSpaceBetweenParentheses(true),
			WithKeepTrailingSemicolon(true),
			WithKeepIdentifierQuotation(true),
		)
		wantTrue := normalizerConfig{
			CollectTables:                 true,
			CollectCommands:               true,
			CollectComments:               true,
			KeepSQLAlias:                  true,
			UppercaseKeywords:             true,
			CollectProcedure:              true,
			RemoveSpaceBetweenParentheses: true,
			KeepTrailingSemicolon:         true,
			KeepIdentifierQuotation:       true,
		}
		assertEqual(t, wantTrue, n.config)

		nFalse := NewNormalizer(
			WithCollectTables(true), WithCollectTables(false),
			WithCollectCommands(true), WithCollectCommands(false),
			WithCollectComments(true), WithCollectComments(false),
			WithKeepSQLAlias(true), WithKeepSQLAlias(false),
			WithUppercaseKeywords(true), WithUppercaseKeywords(false),
			WithCollectProcedures(true), WithCollectProcedures(false),
			WithRemoveSpaceBetweenParentheses(true), WithRemoveSpaceBetweenParentheses(false),
			WithKeepTrailingSemicolon(true), WithKeepTrailingSemicolon(false),
			WithKeepIdentifierQuotation(true), WithKeepIdentifierQuotation(false),
		)
		assertEqual(t, normalizerConfig{}, nFalse.config)
	})

	t.Run("WithDBMS resolves canonical names, aliases, empty, and custom", func(t *testing.T) {
		cases := []struct {
			in   DBMSType
			want DBMSType
		}{
			{"", ""},
			{DBMSSQLServer, DBMSSQLServer},
			{DBMSSQLServerAlias1, DBMSSQLServer},
			{DBMSSQLServerAlias2, DBMSSQLServer},
			{DBMSPostgres, DBMSPostgres},
			{DBMSPostgresAlias1, DBMSPostgres},
			{DBMSMySQL, DBMSMySQL},
			{DBMSOracle, DBMSOracle},
			{DBMSDB2, DBMSDB2},
			{DBMSSnowflake, DBMSSnowflake},
			{"custom_db", "custom_db"},
		}
		for _, tc := range cases {
			var cfg LexerConfig
			WithDBMS(tc.in)(&cfg)
			assertEqual(t, tc.want, cfg.DBMS)
		}
	})

	t.Run("option constructors do not allocate", func(t *testing.T) {
		var obfOpt obfuscatorOption
		var normOpt normalizerOption
		var lexOpt lexerOption
		allocs := testing.AllocsPerRun(100, func() {
			obfOpt = WithReplaceDigits(true)
			obfOpt = WithReplacePositionalParameter(false)
			obfOpt = WithReplaceBoolean(true)
			obfOpt = WithReplaceNull(false)
			obfOpt = WithKeepISPredicate(true)
			obfOpt = WithDollarQuotedFunc(false)
			obfOpt = WithKeepJsonPath(true)
			obfOpt = WithReplaceBindParameter(false)

			normOpt = WithCollectTables(true)
			normOpt = WithCollectCommands(false)
			normOpt = WithCollectComments(true)
			normOpt = WithKeepSQLAlias(false)
			normOpt = WithUppercaseKeywords(true)
			normOpt = WithCollectProcedures(false)
			normOpt = WithRemoveSpaceBetweenParentheses(true)
			normOpt = WithKeepTrailingSemicolon(false)
			normOpt = WithKeepIdentifierQuotation(true)

			lexOpt = WithDBMS("")
			lexOpt = WithDBMS(DBMSPostgres)
			lexOpt = WithDBMS(DBMSPostgresAlias1)
			lexOpt = WithDBMS(DBMSSQLServer)
			lexOpt = WithDBMS(DBMSSQLServerAlias1)
			lexOpt = WithDBMS(DBMSSQLServerAlias2)
			lexOpt = WithDBMS(DBMSMySQL)
			lexOpt = WithDBMS(DBMSOracle)
			lexOpt = WithDBMS(DBMSDB2)
			lexOpt = WithDBMS(DBMSSnowflake)
		})
		if obfOpt == nil || normOpt == nil || lexOpt == nil {
			t.Fatal("unexpected nil option")
		}
		if allocs != 0 {
			t.Errorf("expected 0 allocs for option constructors, got %v", allocs)
		}
	})
}

func TestLexerFastPathEdgeCases(t *testing.T) {
	t.Run("unicode number stops unquoted identifier", func(t *testing.T) {
		lexer := New("foo²")
		tok := lexer.Scan()
		assertEqual(t, IDENT, tok.Type)
		assertEqual(t, "foo", tok.Value)

		tok = lexer.Scan()
		assertEqual(t, UNKNOWN, tok.Type)
		assertEqual(t, "²", tok.Value)

		assertEqual(t, EOF, lexer.Scan().Type)
	})

	t.Run("commandIdx is cleared on subsequent non-command tokens", func(t *testing.T) {
		lexer := New("SELECT foo")
		tok := lexer.Scan()
		assertEqual(t, COMMAND, tok.Type)
		if tok.commandIdx == 0 {
			t.Fatalf("expected non-zero commandIdx for SELECT")
		}

		tok = lexer.Scan()
		assertEqual(t, SPACE, tok.Type)
		assertEqual(t, uint8(0), tok.commandIdx)

		tok = lexer.Scan()
		assertEqual(t, IDENT, tok.Type)
		assertEqual(t, uint8(0), tok.commandIdx)
	})

	t.Run("embedded NUL byte stops string and quoted identifier like EOF", func(t *testing.T) {
		lexer := New("'abc\x00def'")
		tok := lexer.Scan()
		assertEqual(t, INCOMPLETE_STRING, tok.Type)
		assertEqual(t, "'abc", tok.Value)
		assertEqual(t, EOF, lexer.Scan().Type)

		qLexer := New("\"abc\x00def\"")
		tok = qLexer.Scan()
		assertEqual(t, ERROR, tok.Type)
		assertEqual(t, "\"abc", tok.Value)
		assertEqual(t, false, tok.hasQuotes)
		assertEqual(t, EOF, qLexer.Scan().Type)
	})

	t.Run("truncated UTF-8 inside quoted identifier terminates without panic", func(t *testing.T) {
		lexer := New("\"\xc3")
		tok := lexer.Scan()
		assertEqual(t, ERROR, tok.Type)
		assertEqual(t, false, tok.hasQuotes)
		assertEqual(t, EOF, lexer.Scan().Type)
	})

	t.Run("keyword followed by non-ASCII UTF-8 rune", func(t *testing.T) {
		// Keyword followed by a Unicode letter stays a single IDENT.
		lexer := New("SELECTü")
		tok := lexer.Scan()
		assertEqual(t, IDENT, tok.Type)
		assertEqual(t, "SELECTü", tok.Value)
		assertEqual(t, EOF, lexer.Scan().Type)

		// Keyword followed by a Unicode number stops before the non-letter rune.
		lexer2 := New("SELECT²")
		tok = lexer2.Scan()
		assertEqual(t, IDENT, tok.Type)
		assertEqual(t, "SELECT", tok.Value)
		tok = lexer2.Scan()
		assertEqual(t, UNKNOWN, tok.Type)
		assertEqual(t, "²", tok.Value)
		assertEqual(t, EOF, lexer2.Scan().Type)
	})

	t.Run("mysql spaced qualified identifier with unclosed backtick emits ERROR", func(t *testing.T) {
		lexer := New("`db` . `unclosed", WithDBMS(DBMSMySQL))
		tok := lexer.Scan()
		assertEqual(t, ERROR, tok.Type)
		assertEqual(t, EOF, lexer.Scan().Type)
	})

	t.Run("embedded NUL byte after escaped quote emits STRING", func(t *testing.T) {
		lexer := New("'abc\\'\x00def'")
		tok := lexer.Scan()
		assertEqual(t, STRING, tok.Type)
		assertEqual(t, "'abc\\'", tok.Value)
		assertEqual(t, EOF, lexer.Scan().Type)
	})
}

func TestTokenValueCopyAndObfuscateTokenValue(t *testing.T) {
	query := "SELECT id, 'secret', 42, TRUE, NULL FROM users WHERE name = 'alice'"
	lexer := New(query, WithDBMS(DBMSPostgres))

	var tokens []Token
	for {
		tok := lexer.Scan()
		if tok.Type == EOF {
			break
		}
		tokens = append(tokens, *tok)
	}

	obf := NewObfuscator(
		WithReplaceDigits(false),
		WithReplaceBoolean(true),
		WithReplaceNull(true),
	)
	var out string
	for i := range tokens {
		obf.ObfuscateTokenValue(&tokens[i], nil, WithDBMS(DBMSPostgres))
		out += tokens[i].Value
	}

	assertEqual(t, "SELECT id, ?, ?, ?, ? FROM users WHERE name = ?", out)
}
