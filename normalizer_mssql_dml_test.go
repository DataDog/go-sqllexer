// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Datadog (https://www.datadoghq.com/).
// Copyright 2023-present Datadog, Inc.

package sqllexer

import (
	"reflect"
	"sort"
	"testing"
)

func TestMSSQLDMLTargets(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []string
		other []string
	}{
		{"insert select", "INSERT dbo.x SELECT * FROM sys.y", []string{"dbo.x", "sys.y"}, []string{"sys.y"}},
		{"insert column list", "INSERT dbo.x(id) VALUES (?)", []string{"dbo.x"}, []string{}},
		{"insert column list spaced", "INSERT dbo.x (id) VALUES (?)", []string{"dbo.x"}, []string{}},
		{"insert quoted", "INSERT [dbo].[x] (id) VALUES (?)", []string{"dbo.x"}, []string{}},
		{"insert default values", "INSERT dbo.x DEFAULT VALUES", []string{"dbo.x"}, []string{}},
		{"insert exec", "INSERT dbo.x EXEC dbo.p", []string{"dbo.x"}, []string{}},
		{"insert into unchanged", "INSERT INTO dbo.x(id) SELECT id FROM dbo.y", []string{"dbo.x", "dbo.y"}, []string{"dbo.x", "dbo.y"}},
		{"insert top", "INSERT TOP (10) dbo.x SELECT * FROM dbo.y", []string{"dbo.x", "dbo.y"}, []string{"dbo.y"}},
		{"insert top into", "INSERT TOP (10) INTO dbo.x SELECT * FROM dbo.y", []string{"dbo.x", "dbo.y"}, []string{"dbo.x", "dbo.y"}},
		{"insert temp table", "INSERT #tmp (a) VALUES (?)", []string{}, []string{}},
		{"insert table variable", "INSERT @tv (a) VALUES (?)", []string{}, []string{}},
		{"insert openquery", "INSERT OPENQUERY(srv, 'select 1') VALUES (?)", []string{}, []string{}},
		{"insert openrowset", "INSERT OPENROWSET(?, ?, ?) VALUES (?)", []string{}, []string{}},

		{"delete where", "DELETE dbo.x WHERE id = ?", []string{"dbo.x"}, []string{}},
		{"delete end of input", "DELETE dbo.x", []string{"dbo.x"}, []string{}},
		{"delete semicolon", "DELETE dbo.x; SELECT 1", []string{"dbo.x"}, []string{}},
		{"delete output", "DELETE dbo.x OUTPUT deleted.id WHERE id = ?", []string{"dbo.x"}, []string{}},
		{"delete top", "DELETE TOP (10) dbo.x WHERE id = ?", []string{"dbo.x"}, []string{}},
		{"delete top percent", "DELETE TOP (10) PERCENT dbo.x WHERE id = ?", []string{"dbo.x"}, []string{}},
		{"delete top bind", "DELETE TOP (@n) dbo.x WHERE id = ?", []string{"dbo.x"}, []string{}},
		{"delete top subquery", "DELETE TOP ((SELECT COUNT(*) FROM dbo.cfg)) dbo.x WHERE id = ?", []string{"dbo.cfg", "dbo.x"}, []string{"dbo.cfg"}},
		{"delete top from unchanged", "DELETE TOP (10) FROM dbo.x WHERE id = ?", []string{"dbo.x"}, []string{"dbo.x"}},
		{"delete from unchanged", "DELETE FROM dbo.x WHERE id = ?", []string{"dbo.x"}, []string{"dbo.x"}},
		{"delete alias from", "DELETE o FROM dbo.orders o INNER JOIN dbo.customers c ON o.cid = c.id", []string{"dbo.orders", "dbo.customers"}, []string{"dbo.orders", "dbo.customers"}},
		{"delete alias from top", "DELETE TOP (5) o FROM dbo.orders o", []string{"dbo.orders"}, []string{"dbo.orders"}},
		{"delete table from", "DELETE dbo.x FROM dbo.x JOIN dbo.y ON x.id = y.id", []string{"dbo.x", "dbo.y"}, []string{"dbo.x", "dbo.y"}},
		{"delete alias output from", "DELETE o OUTPUT deleted.id FROM dbo.orders o WHERE o.x = ?", []string{"dbo.orders"}, []string{"dbo.orders"}},
		{"delete top alias output into from", "DELETE TOP (5) o OUTPUT deleted.id FROM dbo.orders o", []string{"dbo.orders"}, []string{"dbo.orders"}},
		{"delete alias hint from", "DELETE o WITH (ROWLOCK) FROM dbo.orders o", []string{"dbo.orders"}, []string{"dbo.orders"}},
		{"delete output into table from", "DELETE o OUTPUT deleted.id INTO dbo.audit FROM dbo.orders o", []string{"dbo.audit", "dbo.orders"}, []string{"dbo.audit", "dbo.orders"}},
		{"delete target output where", "DELETE dbo.x OUTPUT deleted.id WHERE id = ?", []string{"dbo.x"}, []string{}},
		{"delete target option", "DELETE dbo.x OPTION (MAXDOP 1)", []string{"dbo.x"}, []string{}},
		{"delete target in subquery select", "DELETE dbo.x WHERE id IN (SELECT id FROM dbo.y)", []string{"dbo.x", "dbo.y"}, []string{"dbo.y"}},
		{"update top alias subquery set", "UPDATE TOP (5) o SET o.total = (SELECT SUM(x) FROM dbo.items i WHERE i.oid = o.id) FROM dbo.orders o", []string{"dbo.items", "dbo.orders"}, []string{"dbo.items", "dbo.orders"}},
		{"update top target subquery set", "UPDATE TOP (5) dbo.x SET a = (SELECT MAX(b) FROM dbo.y)", []string{"dbo.x", "dbo.y"}, []string{"dbo.y"}},
		{"update top trim from", "UPDATE TOP (5) dbo.x SET a = TRIM(' ' FROM b)", []string{"dbo.x"}, []string{}},
		{"update top subquery then where", "UPDATE TOP (5) dbo.x SET a = (SELECT MAX(b) FROM dbo.y) WHERE id = ?", []string{"dbo.x", "dbo.y"}, []string{"dbo.y"}},
		{"insert mixed quoting", "INSERT dbo.[Orders] (a) VALUES (?)", []string{}, []string{}},
		{"delete mixed quoting", "DELETE dbo.[Orders] WHERE id = ?", []string{}, []string{}},
		{"insert quoted temp", "INSERT [#tmp] (a) VALUES (?)", []string{}, []string{}},
		{"insert open prefixed table", "INSERT dbo.OpenOrders(id) VALUES (?)", []string{"dbo.OpenOrders"}, []string{}},
		{"insert openjson", "INSERT dbo.OPENJSON(?) VALUES (?)", []string{}, []string{}},
		{"truncated delete", "DELETE", []string{}, []string{}},
		{"truncated insert top", "INSERT TOP", []string{}, []string{}},
		{"truncated update top paren", "UPDATE TOP (", []string{}, []string{}},
		{"truncated delete top select", "DELETE TOP (SELECT", []string{}, []string{}},
		{"lowercase", "delete top (10) dbo.x where id = ?", []string{"dbo.x"}, []string{}},
		{"mixed case", "InSeRt dbo.x(id) VaLuEs (?)", []string{"dbo.x"}, []string{}},
		{"comments between tokens", "DELETE /* a */ TOP (1) /* b */ dbo.x -- c\n WHERE id = ?", []string{"dbo.x"}, []string{}},
		{"update top is distinct from", "UPDATE TOP (5) dbo.x SET a = CASE WHEN b IS DISTINCT FROM c THEN 1 ELSE 0 END", []string{"dbo.x"}, []string{}},
		{"update top is not distinct from", "UPDATE TOP (5) dbo.x SET a = CASE WHEN b IS NOT DISTINCT FROM c THEN 1 ELSE 0 END WHERE id = ?", []string{"dbo.x"}, []string{}},
		{"delete then fetch from keeps main cursor and variable", "DELETE dbo.x FETCH NEXT FROM cur INTO v", []string{"dbo.x", "cur", "v"}, []string{"cur", "v"}},
		{"delete then go then fetch keeps main cursor and variable", "DELETE dbo.x GO FETCH NEXT FROM cur INTO v", []string{"dbo.x", "cur", "v"}, []string{"cur", "v"}},
		{"alter partition function merge range", "ALTER PARTITION FUNCTION pf () MERGE RANGE (100)", []string{}, []string{}},
		{"alter partition function merge range tight", "ALTER PARTITION FUNCTION pf() MERGE RANGE (100)", []string{}, []string{}},
		{"insert bulk", "insert bulk dbo.T ([a] Int, [b] NVarChar(50)) with (TABLOCK)", []string{}, []string{}},
		{"insert bulk upper", "INSERT BULK dbo.T ([a] Int)", []string{}, []string{}},
		{"else fetch after delete", "IF @x = 1 DELETE t ELSE FETCH NEXT FROM cur INTO @a", []string{"t"}, []string{}},
		{"else fetch after update top", "IF @x = 1 UPDATE TOP (1) t SET x = 1 ELSE FETCH NEXT FROM cur INTO @a", []string{"t"}, []string{}},
		{"begin fetch after delete", "DELETE t BEGIN FETCH NEXT FROM cur INTO @a END", []string{"t"}, []string{}},
		{"option merge join", "SELECT * FROM dbo.a OPTION (MERGE JOIN)", []string{"dbo.a"}, []string{"dbo.a"}},
		{"left outer merge join", "SELECT * FROM dbo.a LEFT OUTER MERGE JOIN dbo.b ON a.id = b.id", []string{"dbo.a", "dbo.b"}, []string{"dbo.a", "dbo.b"}},
		{"delete then option merge join", "DELETE dbo.x WHERE id IN (SELECT id FROM dbo.y) OPTION (MERGE JOIN)", []string{"dbo.x", "dbo.y"}, []string{"dbo.y"}},
		{"delete cte name", "WITH x AS (SELECT id FROM dbo.a) DELETE x", []string{"dbo.a"}, []string{"dbo.a"}},
		{"cte delete", "WITH x AS (SELECT id FROM dbo.a) DELETE dbo.orders WHERE id IN (SELECT id FROM x)", []string{"dbo.a", "dbo.orders"}, []string{"dbo.a"}},
		{"cte insert", "WITH x AS (SELECT id FROM dbo.a) INSERT dbo.orders SELECT id FROM x", []string{"dbo.a", "dbo.orders"}, []string{"dbo.a"}},

		{"merge", "MERGE dbo.t AS t USING dbo.s AS s ON t.id = s.id WHEN MATCHED THEN UPDATE SET a = s.a", []string{"dbo.t", "dbo.s"}, []string{"dbo.s"}},
		{"merge into unchanged", "MERGE INTO dbo.t AS t USING dbo.s AS s ON t.id = s.id WHEN MATCHED THEN UPDATE SET a = s.a", []string{"dbo.t", "dbo.s"}, []string{"dbo.t", "dbo.s"}},
		{"merge top", "MERGE TOP (10) dbo.t AS t USING dbo.s AS s ON t.id = s.id WHEN MATCHED THEN UPDATE SET a = s.a", []string{"dbo.t", "dbo.s"}, []string{"dbo.s"}},
		{"merge then delete insert", "MERGE INTO dbo.t AS t USING dbo.s AS s ON t.id = s.id WHEN MATCHED THEN DELETE WHEN NOT MATCHED THEN INSERT (a) VALUES (s.a)", []string{"dbo.t", "dbo.s"}, []string{"dbo.t", "dbo.s"}},
		{"merge then delete output", "MERGE INTO dbo.t AS t USING dbo.s AS s ON t.id = s.id WHEN MATCHED THEN DELETE OUTPUT $action;", []string{"dbo.t", "dbo.s"}, []string{"dbo.t", "dbo.s"}},
		{"merge then insert values", "MERGE INTO dbo.t AS t USING dbo.s AS s ON t.id = s.id WHEN NOT MATCHED THEN INSERT VALUES (s.a)", []string{"dbo.t", "dbo.s"}, []string{"dbo.t", "dbo.s"}},

		{"update top", "UPDATE TOP (5) dbo.x SET a = ?", []string{"dbo.x"}, []string{}},
		{"update top where", "UPDATE TOP (5) dbo.x SET a = ? WHERE id = ?", []string{"dbo.x"}, []string{}},
		{"update top percent", "UPDATE TOP (5) PERCENT dbo.x SET a = ?", []string{"dbo.x"}, []string{}},
		{"update top alias from", "UPDATE TOP (5) o SET o.a = ? FROM dbo.orders o JOIN dbo.customers c ON o.cid = c.id", []string{"dbo.orders", "dbo.customers"}, []string{"dbo.orders", "dbo.customers"}},
		{"update top then next statement", "UPDATE TOP (5) dbo.x SET a = ? SELECT * FROM dbo.y", []string{"dbo.x", "dbo.y"}, []string{"dbo.y"}},
		{"update unchanged", "UPDATE dbo.x SET a = ? WHERE id = ?", []string{"dbo.x"}, []string{"dbo.x"}},
		{"select top unchanged", "SELECT TOP (10) * FROM dbo.x", []string{"dbo.x"}, []string{"dbo.x"}},

		{"if not exists insert", "IF NOT EXISTS (SELECT 1 FROM sys.objects WHERE name = ?) INSERT dbo.audit VALUES (?)", []string{"sys.objects", "dbo.audit"}, []string{"sys.objects"}},
		{"begin delete", "BEGIN DELETE dbo.x WHERE id = ? END", []string{"dbo.x"}, []string{}},
		{"else insert", "IF @a = 1 SELECT 1 ELSE INSERT dbo.x VALUES (?)", []string{"dbo.x"}, []string{}},

		{"fk on delete", "ALTER TABLE dbo.a ADD CONSTRAINT fk FOREIGN KEY (b) REFERENCES dbo.b (id) ON DELETE NO ACTION ON UPDATE CASCADE", []string{"dbo.a"}, []string{"dbo.a"}},
		{"fk on delete cascade", "ALTER TABLE dbo.a ADD CONSTRAINT fk FOREIGN KEY (b) REFERENCES dbo.b (id) ON DELETE CASCADE", []string{"dbo.a"}, []string{"dbo.a"}},
		{"fk on delete set null", "ALTER TABLE dbo.a ADD CONSTRAINT fk FOREIGN KEY (b) REFERENCES dbo.b (id) ON DELETE SET NULL", []string{"dbo.a"}, []string{"dbo.a"}},
		{"trigger after", "CREATE TRIGGER t ON dbo.x AFTER INSERT, DELETE AS SELECT 1", []string{}, []string{}},
		{"trigger after cascade", "CREATE TRIGGER t ON dbo.x AFTER DELETE AS SELECT 1", []string{}, []string{}},
		{"trigger for", "CREATE TRIGGER t ON dbo.x FOR INSERT, UPDATE, DELETE AS SELECT 1", []string{}, []string{}},
		{"trigger instead of", "CREATE TRIGGER t ON dbo.x INSTEAD OF DELETE AS SELECT 1", []string{}, []string{}},
		{"grant insert delete on", "GRANT INSERT, DELETE ON dbo.x TO u", []string{}, []string{}},
		{"grant insert to", "GRANT INSERT TO u", []string{}, []string{}},
		{"grant delete to", "GRANT DELETE TO u", []string{}, []string{}},
		{"deny delete to", "DENY DELETE TO u", []string{}, []string{}},
		{"revoke insert delete on", "REVOKE INSERT, DELETE ON dbo.x FROM u", []string{}, []string{}},
		{"revoke insert from", "REVOKE INSERT FROM u", []string{}, []string{}},
		{"revoke grant option for", "REVOKE GRANT OPTION FOR INSERT TO u", []string{}, []string{}},
		{"for system time", "SELECT * FROM dbo.x FOR SYSTEM_TIME AS OF ?", []string{"dbo.x"}, []string{"dbo.x"}},
		{"column list and values", "INSERT INTO dbo.x (insert_a, delete_b) VALUES (?, ?)", []string{"dbo.x"}, []string{"dbo.x"}},
		{"select list subquery", "SELECT (SELECT TOP 1 id FROM dbo.a), b FROM dbo.c", []string{"dbo.a", "dbo.c"}, []string{"dbo.a", "dbo.c"}},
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
				if got := run(t, tt.input, WithDBMS(alias)); !sameTables(got, tt.want) {
					t.Errorf("%s: tables = %v, want %v", alias, got, tt.want)
				}
			}
			for _, d := range []DBMSType{"", DBMSPostgres, DBMSMySQL, DBMSOracle, DBMSSnowflake, DBMSDB2} {
				if got := run(t, tt.input, WithDBMS(d)); !sameTables(got, tt.other) {
					t.Errorf("dbms %q: tables = %v, want unchanged %v", d, got, tt.other)
				}
			}
		})
	}
}

func TestMSSQLDMLTargetsConfigs(t *testing.T) {
	queries := map[string][]string{
		"INSERT [dbo].[x] (a) VALUES (1)":                                           {"dbo.x"},
		"DELETE TOP (10) dbo.x WHERE id = 1":                                        {"dbo.x"},
		"DELETE o OUTPUT deleted.id FROM dbo.orders o WHERE o.id = 1":               {"dbo.orders"},
		"UPDATE TOP (5) dbo.x SET a = (SELECT MAX(b) FROM dbo.y)":                   {"dbo.x", "dbo.y"},
		"MERGE dbo.t AS t USING dbo.s AS s ON t.id = s.id WHEN MATCHED THEN DELETE": {"dbo.t", "dbo.s"},
	}

	for q, want := range queries {
		t.Run(q, func(t *testing.T) {
			n := NewNormalizer(WithCollectTables(true), WithCollectCommands(true), WithKeepIdentifierQuotation(true))
			_, md, err := n.Normalize(q, WithDBMS(DBMSSQLServer))
			if err != nil {
				t.Fatal(err)
			}
			if !sameTables(md.Tables, want) {
				t.Errorf("keep quotation: tables = %v, want %v", md.Tables, want)
			}

			ob := NewObfuscator(WithReplaceDigits(true))
			n = NewNormalizer(WithCollectTables(true), WithCollectCommands(true), WithCollectProcedures(true), WithCollectComments(true))
			_, md, err = ObfuscateAndNormalize(q, ob, n, WithDBMS(DBMSSQLServer))
			if err != nil {
				t.Fatal(err)
			}
			if !sameTables(md.Tables, want) {
				t.Errorf("obfuscate+normalize: tables = %v, want %v", md.Tables, want)
			}

			n = NewNormalizer(WithCollectCommands(true), WithCollectComments(true), WithCollectProcedures(true))
			_, md, err = n.Normalize(q, WithDBMS(DBMSSQLServer))
			if err != nil {
				t.Fatal(err)
			}
			if len(md.Tables) != 0 || len(md.Commands) == 0 {
				t.Errorf("tables disabled: tables = %v, commands = %v", md.Tables, md.Commands)
			}
		})
	}
}

func sameTables(got, want []string) bool {
	g := append([]string(nil), got...)
	w := append([]string(nil), want...)
	sort.Strings(g)
	sort.Strings(w)
	return reflect.DeepEqual(g, w)
}
