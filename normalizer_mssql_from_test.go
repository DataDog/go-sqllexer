// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Datadog (https://www.datadoghq.com/).
// Copyright 2023-present Datadog, Inc.

package sqllexer

import (
	"reflect"
	"strings"
	"testing"
)

func TestMSSQLFromCommaList(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []string
		unset []string
		other []string
	}{
		{"alias then comma", `SELECT * FROM dbo.a x, dbo.b y`, []string{"dbo.a", "dbo.b"}, []string{"dbo.a", "dbo.b"}, []string{"dbo.a", "dbo.b"}},
		{"hint then comma", `SELECT * FROM sys.objects o WITH (NOLOCK), dbo.orders x`, []string{"sys.objects", "dbo.orders"}, []string{"sys.objects"}, []string{"sys.objects"}},
		{"hint no alias then comma", `SELECT * FROM dbo.a WITH (NOLOCK), dbo.b WITH (NOLOCK)`, []string{"dbo.a", "dbo.b"}, []string{"dbo.a"}, []string{"dbo.a"}},
		{"legacy hint then comma", `SELECT * FROM dbo.a(NOLOCK), dbo.b`, []string{"dbo.a", "dbo.b"}, []string{"dbo.a", "dbo.b"}, []string{}},
		{"join on then comma", `SELECT * FROM a JOIN b ON a.id = b.id, dbo.orders`, []string{"a", "b", "dbo.orders"}, []string{"a", "b"}, []string{"a", "b"}},
		{"join on and in list", `SELECT * FROM a JOIN b ON a.id = b.id AND a.k IN (1, 2), c`, []string{"a", "b", "c"}, []string{"a", "b"}, []string{"a", "b"}},
		{"left join hints then comma", `SELECT * FROM a x WITH (NOLOCK) LEFT JOIN b y WITH (NOLOCK) ON x.id = y.id, c`, []string{"a", "b", "c"}, []string{"a", "b"}, []string{"a", "b"}},
		{"tvf then comma", `SELECT * FROM sys.dm_exec_sql_text(?) , dbo.orders`, []string{"dbo.orders"}, []string{}, []string{}},
		{"tvf alias then comma", `SELECT * FROM sys.dm_exec_sql_text(?) t, dbo.orders`, []string{"dbo.orders"}, []string{}, []string{}},
		{"tvf with args then comma", `SELECT * FROM dbo.fn(a, b) f, dbo.orders`, []string{"dbo.orders"}, []string{}, []string{}},
		{"derived then comma", `SELECT * FROM (SELECT id FROM dbo.a) d, dbo.orders`, []string{"dbo.a", "dbo.orders"}, []string{"dbo.a"}, []string{"dbo.a"}},
		{"derived then comma then derived", `SELECT * FROM (SELECT id FROM dbo.a) d, dbo.b, (SELECT id FROM dbo.c) e, dbo.d2`, []string{"dbo.a", "dbo.b", "dbo.c", "dbo.d2"}, []string{"dbo.a", "dbo.c"}, []string{"dbo.a", "dbo.c"}},
		{"nested derived", `SELECT * FROM (SELECT * FROM (SELECT id FROM dbo.a) i, dbo.b) o, dbo.c`, []string{"dbo.a", "dbo.b", "dbo.c"}, []string{"dbo.a"}, []string{"dbo.a"}},
		{"values then comma", `SELECT * FROM (VALUES (1, 2), (3, 4)) v(a, b), dbo.t`, []string{"dbo.t"}, []string{}, []string{}},
		{"cross apply then comma", `SELECT * FROM dbo.a CROSS APPLY dbo.f(a.id) x, dbo.b`, []string{"dbo.a", "dbo.b"}, []string{"dbo.a"}, []string{"dbo.a"}},
		{"pivot then comma", `SELECT * FROM dbo.a PIVOT (SUM(x) FOR y IN ([a], [b])) p, dbo.c`, []string{"dbo.a", "dbo.c"}, []string{"dbo.a"}, []string{"dbo.a"}},
		{"three tables", `SELECT * FROM a x WITH (NOLOCK), b y, c z WHERE x.id = y.id`, []string{"a", "b", "c"}, []string{"a"}, []string{"a"}},
		{"update from list", `UPDATE t SET a = 1 FROM dbo.x x WITH (NOLOCK), dbo.y y WHERE x.id = y.id`, []string{"t", "dbo.x", "dbo.y"}, []string{"t", "dbo.x"}, []string{"t", "dbo.x"}},
		{"delete from list", `DELETE o FROM dbo.x o WITH (NOLOCK), dbo.y y WHERE o.id = y.id`, []string{"dbo.x", "dbo.y"}, []string{"dbo.x"}, []string{"dbo.x"}},
		{"insert select list", `INSERT INTO dbo.t (a) SELECT x.a FROM dbo.x x WITH (NOLOCK), dbo.y y`, []string{"dbo.t", "dbo.x", "dbo.y"}, []string{"dbo.t", "dbo.x"}, []string{"dbo.t", "dbo.x"}},
		{"union second select", `SELECT a FROM dbo.x x WITH (NOLOCK), dbo.y y UNION SELECT b FROM dbo.z z, dbo.w w`, []string{"dbo.x", "dbo.y", "dbo.z", "dbo.w"}, []string{"dbo.x", "dbo.z", "dbo.w"}, []string{"dbo.x", "dbo.z", "dbo.w"}},
		{"subquery in where", `SELECT * FROM a x, b y WHERE x.id IN (SELECT id FROM c z, d w)`, []string{"a", "b", "c", "d"}, []string{"a", "b", "c", "d"}, []string{"a", "b", "c", "d"}},
		{"group by list", `SELECT a, COUNT(*) FROM dbo.x GROUP BY a, b`, []string{"dbo.x"}, []string{"dbo.x"}, []string{"dbo.x"}},
		{"order by list", `SELECT * FROM dbo.x x ORDER BY a, b`, []string{"dbo.x"}, []string{"dbo.x"}, []string{"dbo.x"}},
		{"order by after join", `SELECT * FROM dbo.x x JOIN dbo.y y ON x.id = y.id ORDER BY x.a, y.b`, []string{"dbo.x", "dbo.y"}, []string{"dbo.x", "dbo.y"}, []string{"dbo.x", "dbo.y"}},
		{"having list", `SELECT a FROM dbo.x x GROUP BY a HAVING COUNT(*) > 1, b`, []string{"dbo.x"}, []string{"dbo.x"}, []string{"dbo.x"}},
		{"where list", `SELECT * FROM dbo.x x WHERE a IN (1, 2), b`, []string{"dbo.x"}, []string{"dbo.x"}, []string{"dbo.x"}},
		{"option clause", `SELECT * FROM dbo.x x OPTION (RECOMPILE, MAXDOP 1)`, []string{"dbo.x"}, []string{"dbo.x"}, []string{"dbo.x"}},
		{"option then comma", `SELECT * FROM dbo.x x OPTION (RECOMPILE), b`, []string{"dbo.x"}, []string{"dbo.x"}, []string{"dbo.x"}},
		{"for xml", `SELECT * FROM dbo.x x FOR XML PATH('r'), TYPE, ROOT('x')`, []string{"dbo.x"}, []string{"dbo.x"}, []string{"dbo.x"}},
		{"for json", `SELECT * FROM dbo.x x FOR JSON PATH, WITHOUT_ARRAY_WRAPPER`, []string{"dbo.x"}, []string{"dbo.x"}, []string{"dbo.x"}},
		{"for system time ends list (known miss)", `SELECT * FROM dbo.x FOR SYSTEM_TIME AS OF ?, b`, []string{"dbo.x"}, []string{"dbo.x"}, []string{"dbo.x"}},
		{"union then order", `SELECT a FROM dbo.x UNION SELECT b FROM dbo.y ORDER BY 1, 2`, []string{"dbo.x", "dbo.y"}, []string{"dbo.x", "dbo.y"}, []string{"dbo.x", "dbo.y"}},
		{"except list", `SELECT a FROM dbo.x EXCEPT SELECT b, c FROM dbo.y`, []string{"dbo.x", "dbo.y"}, []string{"dbo.x", "dbo.y"}, []string{"dbo.x", "dbo.y"}},
		{"select list subquery", `SELECT (SELECT TOP 1 id FROM dbo.a), b FROM dbo.c`, []string{"dbo.a", "dbo.c"}, []string{"dbo.a", "dbo.c"}, []string{"dbo.a", "dbo.c"}},
		{"select list subquery two", `SELECT (SELECT x FROM dbo.a), (SELECT y FROM dbo.b), c FROM dbo.d`, []string{"dbo.a", "dbo.b", "dbo.d"}, []string{"dbo.a", "dbo.b", "dbo.d"}, []string{"dbo.a", "dbo.b", "dbo.d"}},
		{"cte columns", `WITH c (a, b) AS (SELECT 1, 2) SELECT * FROM c, dbo.t`, []string{"dbo.t"}, []string{"dbo.t"}, []string{"dbo.t"}},
		{"cte body list", `WITH c AS (SELECT * FROM dbo.a x, dbo.b y) SELECT * FROM c`, []string{"dbo.a", "dbo.b"}, []string{"dbo.a", "dbo.b"}, []string{"dbo.a", "dbo.b"}},
		{"cte name in list", `WITH c AS (SELECT id FROM dbo.a) SELECT * FROM c, dbo.t`, []string{"dbo.a", "dbo.t"}, []string{"dbo.a", "dbo.t"}, []string{"dbo.a", "dbo.t"}},
		{"next statement no semicolon", `SELECT * FROM dbo.x SET @a = 1, @b = 2`, []string{"dbo.x"}, []string{"dbo.x"}, []string{"dbo.x"}},
		{"next statement declare", `SELECT * FROM dbo.x DECLARE @a INT, @b INT`, []string{"dbo.x"}, []string{"dbo.x"}, []string{"dbo.x"}},
		{"next statement if", `SELECT * FROM dbo.x IF @a = 1 SELECT b, c`, []string{"dbo.x"}, []string{"dbo.x"}, []string{"dbo.x"}},
		{"next statement insert", `SELECT * FROM dbo.x INSERT INTO dbo.y (a, b) VALUES (1, 2)`, []string{"dbo.x", "dbo.y"}, []string{"dbo.x", "dbo.y"}, []string{"dbo.x", "dbo.y"}},
		{"semicolon", `SELECT * FROM dbo.x; SELECT a, b FROM dbo.y`, []string{"dbo.x", "dbo.y"}, []string{"dbo.x", "dbo.y"}, []string{"dbo.x", "dbo.y"}},
		{"restore from variable device", `RESTORE DATABASE d FROM @device, DISK = 'b'`, []string{}, []string{}, []string{}},
		{"restore from variable device with move", `RESTORE DATABASE d FROM @device WITH MOVE 'x' TO 'y', MOVE 'z' TO 'w'`, []string{}, []string{}, []string{}},
		{"backup after from list", `SELECT * FROM dbo.a WITH (NOLOCK) BACKUP DATABASE d TO DISK = 'a', DISK = 'b'`, []string{"dbo.a"}, []string{"dbo.a"}, []string{"dbo.a"}},
		{"backup log after from list", `SELECT * FROM dbo.a BACKUP LOG d TO DISK = 'a', DISK = 'b'`, []string{"dbo.a"}, []string{"dbo.a"}, []string{"dbo.a"}},
		{"restore after from list", `SELECT * FROM dbo.a RESTORE DATABASE d FROM @device, DISK = 'b'`, []string{"dbo.a"}, []string{"dbo.a"}, []string{"dbo.a"}},
		{"open cursor after from list", `SELECT * FROM dbo.a OPEN c1, c2`, []string{"dbo.a"}, []string{"dbo.a"}, []string{"dbo.a"}},
		{"close cursor after from list", `SELECT * FROM dbo.a CLOSE c1, c2`, []string{"dbo.a"}, []string{"dbo.a"}, []string{"dbo.a"}},
		{"deallocate after from list", `SELECT * FROM dbo.a DEALLOCATE c1, c2`, []string{"dbo.a"}, []string{"dbo.a"}, []string{"dbo.a"}},
		{"enable trigger after from list", `SELECT * FROM dbo.a ENABLE TRIGGER t1, t2 ON dbo.a`, []string{"dbo.a"}, []string{"dbo.a"}, []string{"dbo.a"}},
		{"disable trigger after from list", `SELECT * FROM dbo.a DISABLE TRIGGER t1, t2 ON dbo.a`, []string{"dbo.a"}, []string{"dbo.a"}, []string{"dbo.a"}},
		{"from string literal", `SELECT * FROM 'a', dbo.b`, []string{}, []string{}, []string{}},
		{"bracket where name", `SELECT * FROM dbo.x x, [where] w`, []string{"dbo.x", "where"}, []string{"dbo.x"}, []string{"dbo.x"}},
		{"bracket order name", `SELECT * FROM dbo.x x JOIN [order] o ON x.id = o.id, dbo.y`, []string{"dbo.x", "order", "dbo.y"}, []string{"dbo.x"}, []string{"dbo.x"}},
		{"trim from", `SELECT TRIM(LEADING 'x' FROM a), b FROM dbo.x`, []string{"dbo.x"}, []string{"dbo.x"}, []string{"dbo.x"}},
		{"fetch from", `FETCH NEXT FROM c INTO @a, @b`, []string{}, []string{}, []string{}},
	}

	run := func(t *testing.T, input string, opts ...lexerOption) []string {
		n := NewNormalizer(WithCollectTables(true), WithCollectCommands(true))
		_, md, err := n.Normalize(input, opts...)
		if err != nil {
			t.Fatal(err)
		}
		return md.Tables
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, alias := range []DBMSType{DBMSSQLServer, DBMSSQLServerAlias1, DBMSSQLServerAlias2} {
				if got := run(t, tt.input, WithDBMS(alias)); !reflect.DeepEqual(got, tt.want) {
					t.Errorf("%s: tables = %v, want %v", alias, got, tt.want)
				}
			}
			if got := run(t, tt.input); !reflect.DeepEqual(got, tt.unset) {
				t.Errorf("dbms unset: tables = %v, want unchanged %v", got, tt.unset)
			}
			for _, d := range []DBMSType{DBMSPostgres, DBMSMySQL, DBMSOracle, DBMSSnowflake, DBMSDB2} {
				if d == DBMSSnowflake && strings.Contains(tt.input, "@") {
					continue
				}
				if got := run(t, tt.input, WithDBMS(d)); !reflect.DeepEqual(got, tt.other) {
					t.Errorf("dbms %q: tables = %v, want unchanged %v", d, got, tt.other)
				}
			}
		})
	}
}
