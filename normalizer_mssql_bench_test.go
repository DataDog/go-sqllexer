// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Datadog (https://www.datadoghq.com/).
// Copyright 2023-present Datadog, Inc.

package sqllexer

import "testing"

func BenchmarkNormalizerSQLServer(b *testing.B) {
	benchmarks := []struct {
		name  string
		query string
	}{
		{"Select", "SELECT o.id, c.name FROM dbo.orders o WITH (NOLOCK) INNER JOIN dbo.customers c WITH (NOLOCK) ON o.customer_id = c.id WHERE o.status = ? AND c.region IN (?, ?) ORDER BY o.id"},
		{"InsertInto", "INSERT INTO dbo.audit (id, name, created_at) VALUES (?, ?, ?)"},
		{"InsertNoInto", "INSERT dbo.audit (id, name, created_at) VALUES (?, ?, ?)"},
		{"DeleteNoFrom", "DELETE TOP (10) dbo.orders WHERE status = ? AND created_at < ?"},
		{"DeleteAliasFrom", "DELETE o FROM dbo.orders o INNER JOIN dbo.customers c ON o.customer_id = c.id WHERE c.region = ?"},
		{"UpdateTop", "UPDATE TOP (5) dbo.orders SET status = ? WHERE id = ?"},
		{"Merge", "MERGE dbo.t AS t USING dbo.s AS s ON t.id = s.id WHEN MATCHED THEN UPDATE SET a = s.a WHEN NOT MATCHED THEN INSERT (a) VALUES (s.a);"},
		{"CTEDelete", "WITH x AS (SELECT id FROM dbo.a WHERE b = ?) DELETE dbo.orders WHERE id IN (SELECT id FROM x)"},
		{"IfNotExistsInsert", "IF NOT EXISTS (SELECT 1 FROM sys.objects WHERE name = ?) INSERT dbo.audit VALUES (?)"},
	}
	normalizer := NewNormalizer(
		WithCollectComments(true),
		WithCollectCommands(true),
		WithCollectTables(true),
	)
	for _, bm := range benchmarks {
		b.Run(bm.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if _, _, err := normalizer.Normalize(bm.query, WithDBMS(DBMSSQLServer)); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
