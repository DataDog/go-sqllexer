//go:build !race

package sqllexer

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestAllocationBudgets(t *testing.T) {
	type budgetCase struct {
		name      string
		maxAllocs float64
		fn        func()
	}

	plainSQL := `SELECT u.id, u.name, o.total FROM users u JOIN orders o ON u.id = o.user_id WHERE u.org_id = 42 AND o.status IN ('paid', 'shipped', 'delivered') AND u.active = true`
	quotedSQL := `SELECT "u"."id", "u"."name" FROM "public"."users" AS "u" WHERE "u"."id" = 123`
	castSQL := `SELECT CAST(created_at AS TIMESTAMP WITH TIME ZONE) AS ts, id AS user_id FROM events AS e WHERE e.org_id = 7`
	mysqlSQL := "SELECT `u`.`id` FROM `app` . `users` WHERE `u`.`name` = \"alice\" AND `u`.`id` = 99"
	mssqlSQL := `SELECT [u].[id] FROM [dbo].[users] WHERE [u].[name] LIKE '%a%' ESCAPE '\' AND [u].[id] = @p1`
	oracleSQL := `SELECT col FROM tbl WHERE note = q'[it's ok]' AND id = :p1`
	extractSQL := `SELECT EXTRACT(epoch FROM created_at), EXTRACT(year FROM updated_at) FROM events WHERE id = 42`
	isPredSQL := `SELECT TRUE, e.enabled IS TRUE, e.deleted_at IS NOT NULL, e.flag IS DISTINCT FROM FALSE FROM events e WHERE e.id = $1`

	obf := NewObfuscator(
		WithReplaceDigits(true),
		WithReplaceBoolean(true),
		WithReplaceNull(true),
		WithReplacePositionalParameter(true),
		WithKeepISPredicate(true),
	)
	normMeta := NewNormalizer(
		WithCollectTables(true),
		WithCollectCommands(true),
		WithCollectComments(true),
		WithCollectProcedures(true),
		WithKeepSQLAlias(false),
	)
	normNoMeta := NewNormalizer(WithKeepSQLAlias(false))

	var sink string
	var sinkMeta *StatementMetadata

	cases := []budgetCase{
		{
			name:      "Lexer/plain_postgres",
			maxAllocs: 3,
			fn: func() {
				l := New(plainSQL, WithDBMS(DBMSPostgres))
				for l.Scan().Type != EOF {
				}
			},
		},
		{
			name:      "Lexer/quoted_postgres",
			maxAllocs: 3,
			fn: func() {
				l := New(quotedSQL, WithDBMS(DBMSPostgres))
				for l.Scan().Type != EOF {
				}
			},
		},
		{
			name:      "Lexer/mysql_spaced_ident",
			maxAllocs: 4,
			fn: func() {
				l := New(mysqlSQL, WithDBMS(DBMSMySQL))
				for l.Scan().Type != EOF {
				}
			},
		},
		{
			name:      "Lexer/mssql_bracket",
			maxAllocs: 3,
			fn: func() {
				l := New(mssqlSQL, WithDBMS(DBMSSQLServer))
				for l.Scan().Type != EOF {
				}
			},
		},
		{
			name:      "Lexer/oracle_alt_quote",
			maxAllocs: 3,
			fn: func() {
				l := New(oracleSQL, WithDBMS(DBMSOracle))
				for l.Scan().Type != EOF {
				}
			},
		},
		{
			name:      "Obfuscate/plain_postgres",
			maxAllocs: 5,
			fn: func() {
				sink = obf.Obfuscate(plainSQL, WithDBMS(DBMSPostgres))
			},
		},
		{
			name:      "Obfuscate/quoted_postgres",
			maxAllocs: 5,
			fn: func() {
				sink = obf.Obfuscate(quotedSQL, WithDBMS(DBMSPostgres))
			},
		},
		{
			name:      "Obfuscate/extract_postgres",
			maxAllocs: 5,
			fn: func() {
				sink = obf.Obfuscate(extractSQL, WithDBMS(DBMSPostgres))
			},
		},
		{
			name:      "Obfuscate/is_predicate_postgres",
			maxAllocs: 5,
			fn: func() {
				sink = obf.Obfuscate(isPredSQL, WithDBMS(DBMSPostgres))
			},
		},
		{
			name:      "NormalizeNoMeta/cast_postgres",
			maxAllocs: 6,
			fn: func() {
				sink, sinkMeta, _ = normNoMeta.Normalize(castSQL, WithDBMS(DBMSPostgres))
			},
		},
		{
			name:      "ObfuscateAndNormalize/plain_postgres",
			maxAllocs: 14,
			fn: func() {
				sink, sinkMeta, _ = ObfuscateAndNormalize(plainSQL, obf, normMeta, WithDBMS(DBMSPostgres))
			},
		},
		{
			name:      "ObfuscateAndNormalize/quoted_postgres",
			maxAllocs: 15,
			fn: func() {
				sink, sinkMeta, _ = ObfuscateAndNormalize(quotedSQL, obf, normMeta, WithDBMS(DBMSPostgres))
			},
		},
		{
			name:      "ObfuscateAndNormalize/cast_postgres",
			maxAllocs: 12,
			fn: func() {
				sink, sinkMeta, _ = ObfuscateAndNormalize(castSQL, obf, normMeta, WithDBMS(DBMSPostgres))
			},
		},
		{
			name:      "ObfuscateAndNormalize/mssql",
			maxAllocs: 14,
			fn: func() {
				sink, sinkMeta, _ = ObfuscateAndNormalize(mssqlSQL, obf, normMeta, WithDBMS(DBMSSQLServer))
			},
		},
		{
			name:      "ObfuscateAndNormalize/extract_postgres",
			maxAllocs: 14,
			fn: func() {
				sink, sinkMeta, _ = ObfuscateAndNormalize(extractSQL, obf, normMeta, WithDBMS(DBMSPostgres))
			},
		},
		{
			name:      "ObfuscateAndNormalize/is_predicate_postgres",
			maxAllocs: 10,
			fn: func() {
				sink, sinkMeta, _ = ObfuscateAndNormalize(isPredSQL, obf, normMeta, WithDBMS(DBMSPostgres))
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			allocs := testing.AllocsPerRun(50, tc.fn)
			if allocs > tc.maxAllocs {
				t.Errorf("%s allocated %.0f allocs/op, exceeding budget %.0f", tc.name, allocs, tc.maxAllocs)
			}
		})
	}
	_ = sink
	_ = sinkMeta
}

func TestLinearComplexity(t *testing.T) {
	type patternCase struct {
		name string
		dbms DBMSType
		unit string
	}
	patterns := []patternCase{
		{"dollar_var", DBMSPostgres, "$a "},
		{"dollar_empty", DBMSPostgres, "$$a$$ "},
		{"dollar_unclosed_tag", DBMSPostgres, "$tag "},
		{"mixed_quote_ident", DBMSPostgres, `a."b" `},
		{"unclosed_mixed_quote", DBMSPostgres, `a." `},
		{"oracle_alt_quote", DBMSOracle, "q'[x]' "},
		{"oracle_unclosed_alt", DBMSOracle, "q'[ "},
		{"multiline_comment", DBMSPostgres, "/*a*/ "},
		{"singleline_comment", DBMSPostgres, "--a\n"},
		{"groupable_placeholders", DBMSPostgres, "1, "},
		{"nested_cast", DBMSPostgres, "CAST(x AS int), "},
		{"mysql_spaced_ident", DBMSMySQL, "`a` . `b`, "},
		{"operator_comment", DBMSPostgres, "a=/*x*/1 "},
	}

	obf := NewObfuscator(WithReplaceDigits(true), WithReplaceBoolean(true), WithReplaceNull(true))
	norm := NewNormalizer(WithCollectTables(true), WithCollectCommands(true), WithKeepSQLAlias(false))

	measure := func(input string, dbms DBMSType) (time.Duration, uint64) {
		runtime.GC()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		start := time.Now()
		_, _, err := ObfuscateAndNormalize(input, obf, norm, WithDBMS(dbms))
		elapsed := time.Since(start)
		runtime.ReadMemStats(&after)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		return elapsed, after.TotalAlloc - before.TotalAlloc
	}

	const smallN = 1000
	const largeN = 4000

	for _, p := range patterns {
		t.Run(p.name, func(t *testing.T) {
			small := "SELECT " + strings.Repeat(p.unit, smallN) + "1"
			large := "SELECT " + strings.Repeat(p.unit, largeN) + "1"

			_, _ = measure(small, p.dbms)
			_, bSmall := measure(small, p.dbms)
			dLarge, bLarge := measure(large, p.dbms)

			memRatio := float64(bLarge) / float64(max(bSmall, 1))
			if memRatio > 6.0 {
				t.Errorf("%s superlinear memory growth: %.2fx for 4x input (%d B -> %d B)", p.name, memRatio, bSmall, bLarge)
			}
			if dLarge > 100*time.Millisecond {
				t.Errorf("%s exceeded linear time cap: 4N (%d bytes) took %v (> 100ms)", p.name, len(large), dLarge)
			}
		})
	}
}
