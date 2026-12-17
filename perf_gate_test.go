// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Datadog (https://www.datadoghq.com/).
// Copyright 2026-present Datadog, Inc.

//go:build !race

package sqllexer

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

func measureAllocsAndBytes(fn func()) (float64, uint64) {
	allocs := testing.AllocsPerRun(50, fn)
	const iters = 50
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for range iters {
		fn()
	}
	runtime.ReadMemStats(&after)
	return allocs, (after.TotalAlloc - before.TotalAlloc) / iters
}

func TestAllocationBudgets(t *testing.T) {
	plainSQL := `SELECT u.id, u.name, o.total FROM users u JOIN orders o ON u.id = o.user_id WHERE u.org_id = 42 AND o.status IN ('paid', 'shipped', 'delivered') AND u.active = true`
	quotedSQL := `SELECT "u"."id", "u"."name" FROM "public"."users" AS "u" WHERE "u"."id" = 123`
	castSQL := `SELECT CAST(created_at AS TIMESTAMP WITH TIME ZONE) AS ts, id AS user_id FROM events AS e WHERE e.org_id = 7`
	cteSQL := `WITH active_users AS MATERIALIZED (SELECT id, org_id FROM users WHERE active = true) SELECT a.id FROM active_users a JOIN orders o ON a.id = o.user_id WHERE o.total > 100`
	extractSQL := `SELECT EXTRACT(epoch FROM created_at), EXTRACT(year FROM updated_at) FROM events WHERE id = 42`
	isPredSQL := `SELECT TRUE, e.enabled IS TRUE, e.deleted_at IS NOT NULL, e.flag IS DISTINCT FROM FALSE FROM events e WHERE e.id = $1`
	dollarFuncSQL := `SELECT $func$SELECT * FROM audit_log WHERE org_id = 42 AND action = 'login'$func$ FROM users WHERE id = 7`
	mysqlSQL := "SELECT `u`.`id` FROM `app` . `users` WHERE `u`.`name` = \"alice\" AND `u`.`id` = 99"
	mssqlSQL := `SELECT [u].[id] FROM [dbo].[users] WHERE [u].[name] LIKE '%a%' ESCAPE '\' AND [u].[id] = @p1`
	oracleSQL := `SELECT col FROM tbl WHERE note = q'[it's ok]' AND id = :p1`
	db2SQL := `SELECT col FROM tbl WHERE col LIKE '%a%' ESCAPE '\' AND name = 'Bob''s' AND id = 7`
	snowflakeSQL := `COPY INTO db.sch.tbl FROM @db.sch.stg/path/2026/01/ file_format=(type=CSV SKIP_HEADER=1)`
	largeSQL := "SELECT " + strings.Repeat("u.id, u.name, o.total, ", 120) + "u.created_at FROM users u JOIN orders o ON u.id = o.user_id WHERE u.org_id IN (" + strings.Repeat("42, ", 120) + "99) AND o.note = '" + strings.Repeat("a", 1024) + "'"

	obf := NewObfuscator(
		WithReplaceDigits(true),
		WithReplaceBoolean(true),
		WithReplaceNull(true),
		WithReplacePositionalParameter(true),
		WithKeepISPredicate(true),
		WithDollarQuotedFunc(true),
	)
	normMeta := NewNormalizer(
		WithCollectTables(true),
		WithCollectCommands(true),
		WithCollectComments(true),
		WithCollectProcedures(true),
		WithKeepSQLAlias(false),
	)
	normNoMeta := NewNormalizer(WithKeepSQLAlias(false))

	cases := []struct {
		name      string
		mode      string
		dbms      DBMSType
		sql       string
		maxAllocs float64
		maxBytes  uint64
	}{
		{"Lexer/plain_postgres", "lex", DBMSPostgres, plainSQL, 3, 160},
		{"Lexer/quoted_postgres", "lex", DBMSPostgres, quotedSQL, 3, 160},
		{"Lexer/mysql_spaced_ident", "lex", DBMSMySQL, mysqlSQL, 4, 192},
		{"Lexer/mssql_bracket", "lex", DBMSSQLServer, mssqlSQL, 3, 160},
		{"Lexer/oracle_alt_quote", "lex", DBMSOracle, oracleSQL, 3, 160},
		{"Lexer/db2", "lex", DBMSDB2, db2SQL, 3, 160},
		{"Lexer/snowflake_stage", "lex", DBMSSnowflake, snowflakeSQL, 3, 160},
		{"Lexer/large_4kb", "lex", DBMSPostgres, largeSQL, 3, 160},
		{"Obfuscate/plain_postgres", "obf", DBMSPostgres, plainSQL, 5, 640},
		{"Obfuscate/quoted_postgres", "obf", DBMSPostgres, quotedSQL, 5, 448},
		{"Obfuscate/extract_postgres", "obf", DBMSPostgres, extractSQL, 5, 448},
		{"Obfuscate/is_predicate_postgres", "obf", DBMSPostgres, isPredSQL, 5, 512},
		{"Obfuscate/dollar_func_postgres", "obf", DBMSPostgres, dollarFuncSQL, 11, 896},
		{"NormalizeNoMeta/cast_postgres", "norm_nometa", DBMSPostgres, castSQL, 6, 512},
		{"NormalizeMeta/cte_postgres", "norm_meta", DBMSPostgres, cteSQL, 16, 1280},
		{"ObfuscateAndNormalize/plain_postgres", "both", DBMSPostgres, plainSQL, 14, 1024},
		{"ObfuscateAndNormalize/quoted_postgres", "both", DBMSPostgres, quotedSQL, 15, 768},
		{"ObfuscateAndNormalize/cast_postgres", "both", DBMSPostgres, castSQL, 12, 896},
		{"ObfuscateAndNormalize/extract_postgres", "both", DBMSPostgres, extractSQL, 14, 896},
		{"ObfuscateAndNormalize/is_predicate_postgres", "both", DBMSPostgres, isPredSQL, 10, 896},
		{"ObfuscateAndNormalize/mssql", "both", DBMSSQLServer, mssqlSQL, 14, 768},
		{"ObfuscateAndNormalize/db2", "both", DBMSDB2, db2SQL, 10, 768},
		{"ObfuscateAndNormalize/snowflake", "both", DBMSSnowflake, snowflakeSQL, 11, 704},
		{"ObfuscateAndNormalize/large_4kb", "both", DBMSPostgres, largeSQL, 14, 9600},
	}

	var sink string
	var sinkMeta *StatementMetadata
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opt := WithDBMS(tc.dbms)
			allocs, bOp := measureAllocsAndBytes(func() {
				switch tc.mode {
				case "lex":
					for l := New(tc.sql, opt); l.Scan().Type != EOF; {
					}
				case "obf":
					sink = obf.Obfuscate(tc.sql, opt)
				case "norm_nometa":
					sink, sinkMeta, _ = normNoMeta.Normalize(tc.sql, opt)
				case "norm_meta":
					sink, sinkMeta, _ = normMeta.Normalize(tc.sql, opt)
				case "both":
					sink, sinkMeta, _ = ObfuscateAndNormalize(tc.sql, obf, normMeta, opt)
				}
			})
			if allocs > tc.maxAllocs {
				t.Errorf("perf gate failed: %s allocated %.0f allocs/op (budget <= %.0f)\n"+
					"  why: go-sqllexer runs per query in telemetry pipelines where extra heap allocations raise GC pressure\n"+
					"  next: run `go build -gcflags='-m' .` or `go test -run='^TestAllocationBudgets/%s$' -memprofile=mem.out .` to find the escape; if intentional, raise maxAllocs in perf_gate_test.go and explain why in your PR",
					tc.name, allocs, tc.maxAllocs, tc.name)
			}
			if bOp > tc.maxBytes {
				t.Errorf("perf gate failed: %s allocated %d B/op (budget <= %d B/op)\n"+
					"  why: higher byte allocation on hot paths indicates redundant buffer growth or string copying\n"+
					"  next: run `go test -run='^TestAllocationBudgets/%s$' -memprofile=mem.out .` to inspect allocations; if intentional, raise maxBytes in perf_gate_test.go and explain why in your PR",
					tc.name, bOp, tc.maxBytes, tc.name)
			}
		})
	}
	_, _ = sink, sinkMeta
}

func TestLinearComplexity(t *testing.T) {
	patterns := []struct {
		name               string
		dbms               DBMSType
		unit               string
		allowCompactingLex bool
	}{
		{"dollar_var", DBMSPostgres, "$a ", false},
		{"dollar_empty", DBMSPostgres, "$$a$$ ", false},
		{"dollar_unclosed_tag", DBMSPostgres, "$tag ", false},
		{"mixed_quote_ident", DBMSPostgres, `a."b" `, false},
		{"unclosed_mixed_quote", DBMSPostgres, `a." `, false},
		{"oracle_alt_quote", DBMSOracle, "q'[x]' ", false},
		{"oracle_unclosed_alt", DBMSOracle, "q'[ ", false},
		{"multiline_comment", DBMSPostgres, "/*a*/ ", false},
		{"singleline_comment", DBMSPostgres, "--a\n", false},
		{"groupable_placeholders", DBMSPostgres, "1, ", false},
		{"nested_cast", DBMSPostgres, "CAST(x AS int), ", false},
		{"mysql_spaced_ident", DBMSMySQL, "`a` . `b`, ", true},
		{"operator_comment", DBMSPostgres, "a=/*x*/1 ", false},
	}

	obf := NewObfuscator(WithReplaceDigits(true), WithReplaceBoolean(true), WithReplaceNull(true))
	norm := NewNormalizer(WithCollectTables(true), WithCollectCommands(true), WithKeepSQLAlias(false))

	measure := func(t *testing.T, input string, dbms DBMSType) (time.Duration, uint64) {
		t.Helper()
		runtime.GC()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		start := time.Now()
		if _, _, err := ObfuscateAndNormalize(input, obf, norm, WithDBMS(dbms)); err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		elapsed := time.Since(start)
		runtime.ReadMemStats(&after)
		return elapsed, after.TotalAlloc - before.TotalAlloc
	}

	for _, p := range patterns {
		t.Run(p.name, func(t *testing.T) {
			small := "SELECT " + strings.Repeat(p.unit, 1000) + "1"
			large := "SELECT " + strings.Repeat(p.unit, 4000) + "1"

			if !p.allowCompactingLex {
				scan := func(s string) func() {
					return func() {
						for l := New(s, WithDBMS(p.dbms)); l.Scan().Type != EOF; {
						}
					}
				}
				if aS, aL := testing.AllocsPerRun(5, scan(small)), testing.AllocsPerRun(5, scan(large)); aL > aS {
					t.Errorf("perf gate failed: %s Lexer.Scan allocations grew with input size: %.0f allocs (N=1000) -> %.0f allocs (4N=4000)\n"+
						"  why: Lexer reuses one *Token and slices input bytes directly, so scanning must stay O(1) allocations regardless of query length (only MySQL spaced-identifier compaction may allocate)\n"+
						"  next: run `go build -gcflags='-m' .` and remove per-token heap allocations (such as []rune conversions or builders) from the scan loop",
						p.name, aS, aL)
				}
			}

			_, _ = measure(t, small, p.dbms)
			_, bSmall := measure(t, small, p.dbms)
			dLarge, bLarge := measure(t, large, p.dbms)

			if ratio := float64(bLarge) / float64(max(bSmall, 1)); ratio > 6.0 {
				t.Errorf("perf gate failed: %s memory grew %.2fx for a 4x larger input (%d B -> %d B, limit <= 6.0x)\n"+
					"  why: ObfuscateAndNormalize must scale linearly O(N) in memory; ratios above 6x indicate quadratic O(N^2) buffer copying on repeated tokens\n"+
					"  next: profile with `go test -run='^TestLinearComplexity/%s$' -memprofile=mem.out .`",
					p.name, ratio, bSmall, bLarge, p.name)
			}
			if dLarge > 50*time.Millisecond {
				t.Errorf("perf gate failed: %s took %v on 4N (%d bytes), exceeding 50ms cap\n"+
					"  why: scanning and normalizing <=64KB of repeated tokens must finish in linear O(N) time (~0.1-2ms typical); >50ms indicates quadratic O(N^2) rescanning (such as repeated lookahead to EOF)\n"+
					"  next: profile with `go test -run='^TestLinearComplexity/%s$' -cpuprofile=cpu.out .`",
					p.name, dLarge, len(large), p.name)
			}
		})
	}
}
