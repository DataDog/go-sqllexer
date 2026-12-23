// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Datadog (https://www.datadoghq.com/).
// Copyright 2023-present Datadog, Inc.

package sqllexer

import "testing"

func BenchmarkNormalizerSQLServerFrom(b *testing.B) {
	benchmarks := []struct {
		name  string
		query string
	}{
		{"Select", "SELECT o.id, c.name FROM dbo.orders o WITH (NOLOCK) INNER JOIN dbo.customers c WITH (NOLOCK) ON o.customer_id = c.id WHERE o.status = ? AND c.region IN (?, ?) ORDER BY o.id"},
		{"CommaList", "SELECT o.id, c.name, p.sku FROM dbo.orders o WITH (NOLOCK), dbo.customers c WITH (NOLOCK), dbo.products p WHERE o.customer_id = c.id AND o.product_id = p.id AND o.status = ? ORDER BY o.id, c.name"},
		{"DerivedAndTVF", "SELECT d.id, t.text FROM (SELECT id, sql_handle FROM sys.dm_exec_requests WHERE session_id > ?) d, sys.dm_exec_sql_text(d.sql_handle) t, dbo.orders x WHERE x.id = d.id"},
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
