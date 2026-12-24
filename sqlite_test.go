// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Datadog (https://www.datadoghq.com/).
// Copyright 2026-present Datadog, Inc.

package sqllexer

import "testing"

var sqliteDBMSNames = []DBMSType{DBMSType("sqlite"), DBMSType("sqlite3")}

// SQLite strings use doubled quotes and treat backslashes literally.
// https://www.sqlite.org/lang_expr.html#literal_values_constants_
func TestSQLiteStringBoundaries(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  []TokenSpec
	}{
		{`'C:\','hunter2'`, []TokenSpec{{STRING, `'C:\'`}, {PUNCTUATION, ","}, {STRING, `'hunter2'`}}},
		{`'O''Brien'`, []TokenSpec{{STRING, `'O''Brien'`}}},
		{`'path\\',1`, []TokenSpec{{STRING, `'path\\'`}, {PUNCTUATION, ","}, {NUMBER, "1"}}},
		{`'unfinished\`, []TokenSpec{{INCOMPLETE_STRING, `'unfinished\`}}},
	} {
		for _, dbms := range sqliteDBMSNames {
			t.Run(string(dbms)+"/"+tc.input, func(t *testing.T) {
				lexer := New(tc.input, WithDBMS(dbms))
				for _, want := range tc.want {
					got := lexer.Scan()
					requireEqual(t, want.Type, got.Type)
					requireEqual(t, want.Value, got.Value)
				}
				requireEqual(t, EOF, lexer.Scan().Type)
			})
		}
	}
}

// A trailing backslash must not escape the closing quote and expose the
// literals that follow it.
func TestSQLiteBackslashLiteral(t *testing.T) {
	const leak = `SELECT * FROM t WHERE path = 'C:\' AND password = 'hunter2' AND x = 1`
	// Control: an ordinary SQLite query is handled as before.
	const plain = `SELECT * FROM t WHERE name = 'O''Brien' AND x = 1`

	for _, dbms := range sqliteDBMSNames {
		t.Run(string(dbms), func(t *testing.T) {
			t.Run("obfuscate", func(t *testing.T) {
				requireEqual(t, `SELECT * FROM t WHERE path = ? AND password = ? AND x = ?`,
					NewObfuscator().Obfuscate(leak, WithDBMS(dbms)))
				requireEqual(t, `SELECT * FROM t WHERE name = ? AND x = ?`,
					NewObfuscator().Obfuscate(plain, WithDBMS(dbms)))
			})

			t.Run("normalize", func(t *testing.T) {
				got, _, err := NewNormalizer().Normalize(leak, WithDBMS(dbms))
				requireNoError(t, err)
				requireEqual(t, leak, got)

				got, _, err = NewNormalizer().Normalize(plain, WithDBMS(dbms))
				requireNoError(t, err)
				requireEqual(t, plain, got)
			})

			t.Run("obfuscate and normalize", func(t *testing.T) {
				got, _, err := ObfuscateAndNormalize(leak, NewObfuscator(), NewNormalizer(), WithDBMS(dbms))
				requireNoError(t, err)
				requireEqual(t, `SELECT * FROM t WHERE path = ? AND password = ? AND x = ?`, got)

				got, _, err = ObfuscateAndNormalize(plain, NewObfuscator(), NewNormalizer(), WithDBMS(dbms))
				requireNoError(t, err)
				requireEqual(t, `SELECT * FROM t WHERE name = ? AND x = ?`, got)
			})
		})
	}
}
