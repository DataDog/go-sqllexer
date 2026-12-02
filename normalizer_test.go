package sqllexer

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNormalizer(t *testing.T) {
	tests := []struct {
		input             string
		expected          string
		statementMetadata StatementMetadata
	}{
		{
			input:    "SELECT ?",
			expected: "SELECT ?",
			statementMetadata: StatementMetadata{
				Tables:     []string{},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       6,
			},
		},
		{
			input: `
					/*dddbs='orders-mysql',dde='dbm-agent-integration',ddps='orders-app',ddpv='7825a16',traceparent='00-000000000000000068e229d784ee697c-569d1b940c1fb3ac-00'*/
					/* date='12%2F31',key='val' */
					SELECT * FROM users WHERE id = ?`,
			expected: "SELECT * FROM users WHERE id = ?",
			statementMetadata: StatementMetadata{
				Tables:     []string{"users"},
				Comments:   []string{"/*dddbs='orders-mysql',dde='dbm-agent-integration',ddps='orders-app',ddpv='7825a16',traceparent='00-000000000000000068e229d784ee697c-569d1b940c1fb3ac-00'*/", "/* date='12%2F31',key='val' */"},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       196,
			},
		},
		{
			input:    "SELECT * FROM users WHERE id IN (?, ?) and name IN ARRAY[?, ?]",
			expected: "SELECT * FROM users WHERE id IN ( ? ) and name IN ARRAY [ ? ]",
			statementMetadata: StatementMetadata{
				Tables:     []string{"users"},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       11,
			},
		},
		{
			input: `
					SELECT h.id, h.org_id, h.name, ha.name as alias, h.created
					FROM vs?.host h
						JOIN vs?.host_alias ha on ha.host_id = h.id
					WHERE ha.org_id = ? AND ha.name = ANY ( ?, ? )
					`,
			expected: "SELECT h.id, h.org_id, h.name, ha.name, h.created FROM vs?.host h JOIN vs?.host_alias ha on ha.host_id = h.id WHERE ha.org_id = ? AND ha.name = ANY ( ? )",
			statementMetadata: StatementMetadata{
				Tables:     []string{"vs?.host", "vs?.host_alias"},
				Comments:   []string{},
				Commands:   []string{"SELECT", "JOIN"},
				Procedures: []string{},
				Size:       32,
			},
		},
		{
			input:    "/* this is a comment */ SELECT * FROM users WHERE id = ?",
			expected: "SELECT * FROM users WHERE id = ?",
			statementMetadata: StatementMetadata{
				Tables:     []string{"users"},
				Comments:   []string{"/* this is a comment */"},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       34,
			},
		},
		{
			input: `
					/* this is a ` + `
multiline comment */
					SELECT * FROM users /* comment comment */ WHERE id = ?
					-- this is another comment
					`,
			expected: "SELECT * FROM users WHERE id = ?",
			statementMetadata: StatementMetadata{
				Tables:     []string{"users"},
				Comments:   []string{"/* this is a \nmultiline comment */", "/* comment comment */", "-- this is another comment"},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       92,
			},
		},
		{
			input:    "SELECT u.id as ID, u.name as Name FROM users as u WHERE u.id = ?",
			expected: "SELECT u.id, u.name FROM users WHERE u.id = ?",
			statementMetadata: StatementMetadata{
				Tables:     []string{"users"},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       11,
			},
		},
		{
			input:    "UPDATE users SET name = (SELECT name FROM test_users WHERE id = ?) WHERE id = ?",
			expected: "UPDATE users SET name = ( SELECT name FROM test_users WHERE id = ? ) WHERE id = ?",
			statementMetadata: StatementMetadata{
				Tables:     []string{"users", "test_users"},
				Comments:   []string{},
				Commands:   []string{"UPDATE", "SELECT"},
				Procedures: []string{},
				Size:       27,
			},
		},
		{
			input: `
					INSERT INTO order_status_change ( dbm_order_id, message, price, state )
					VALUES ( (
						SELECT id as dbm_order_id
						FROM dbm_order
						WHERE id = ?
					) (
						-- random comment
						SELECT ( t.price * t.quantity * d.discount_percent ) AS price
						FROM dbm_order o
							JOIN order_item t ON o.id = t.dbm_order_id
							JOIN discount d ON d.dbm_item_id = t.id
						WHERE o.id = ?
						LIMIT ?
					) )`,
			expected: "INSERT INTO order_status_change ( dbm_order_id, message, price, state ) VALUES ( ( SELECT id FROM dbm_order WHERE id = ? ) ( SELECT ( t.price * t.quantity * d.discount_percent ) FROM dbm_order o JOIN order_item t ON o.id = t.dbm_order_id JOIN discount d ON d.dbm_item_id = t.id WHERE o.id = ? LIMIT ? ) )",
			statementMetadata: StatementMetadata{
				Tables:     []string{"order_status_change", "dbm_order", "order_item", "discount"},
				Comments:   []string{"-- random comment"},
				Commands:   []string{"INSERT", "SELECT", "JOIN"},
				Procedures: []string{},
				Size:       79,
			},
		},
		{
			input:    "DELETE FROM users WHERE id IN (?, ?)",
			expected: "DELETE FROM users WHERE id IN ( ? )",
			statementMetadata: StatementMetadata{
				Tables:     []string{"users"},
				Comments:   []string{},
				Commands:   []string{"DELETE"},
				Procedures: []string{},
				Size:       11,
			},
		},
		{
			input: `
					CREATE PROCEDURE test_procedure()
					BEGIN
						SELECT * FROM users WHERE id = ?;
						Update test_users set name = ? WHERE id = ?;
						Delete FROM user? WHERE id = ?;
					END;
					`,
			expected: "CREATE PROCEDURE test_procedure ( ) BEGIN SELECT * FROM users WHERE id = ?; Update test_users set name = ? WHERE id = ?; Delete FROM user? WHERE id = ?; END",
			statementMetadata: StatementMetadata{
				Tables:     []string{"users", "test_users", "user?"},
				Comments:   []string{},
				Commands:   []string{"CREATE", "BEGIN", "SELECT", "UPDATE", "DELETE"},
				Procedures: []string{},
				Size:       49,
			},
		},
		{
			input: `
					SELECT org_id, resource_type, meta_key, meta_value
					FROM public.schema_meta
					WHERE org_id IN ( ? ) AND resource_type IN ( ? ) AND meta_key IN ( ? )
					`,
			expected: "SELECT org_id, resource_type, meta_key, meta_value FROM public.schema_meta WHERE org_id IN ( ? ) AND resource_type IN ( ? ) AND meta_key IN ( ? )",
			statementMetadata: StatementMetadata{
				Tables:     []string{"public.schema_meta"},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       24,
			},
		},
		{
			input: `
					WITH cte AS (
						SELECT id, name, age
						FROM person
						WHERE age > ?
					  )
					UPDATE person
					SET age = ?
					WHERE id IN (SELECT id FROM cte);
					INSERT INTO person (name, age)
					SELECT name, ?
					FROM cte
					WHERE age <= ?;
					`,
			expected: "WITH cte AS ( SELECT id, name, age FROM person WHERE age > ? ) UPDATE person SET age = ? WHERE id IN ( SELECT id FROM cte ); INSERT INTO person ( name, age ) SELECT name, ? FROM cte WHERE age <= ?",
			statementMetadata: StatementMetadata{
				Tables:     []string{"person"},
				Comments:   []string{},
				Commands:   []string{"SELECT", "UPDATE", "INSERT"},
				Procedures: []string{},
				Size:       24,
			},
		},
		{
			input:    "WITH updates AS ( UPDATE metrics_metadata SET metric_type = ? updated = ? :: timestamp, interval = ? unit_id = ? per_unit_id = ? description = ? orientation = ? integration = ? short_name = ? WHERE metric_key = ? AND org_id = ? RETURNING ? ) INSERT INTO metrics_metadata ( org_id, metric_key, metric_type, interval, unit_id, per_unit_id, description, orientation, integration, short_name ) SELECT ? WHERE NOT EXISTS ( SELECT ? FROM updates )",
			expected: "WITH updates AS ( UPDATE metrics_metadata SET metric_type = ? updated = ? :: timestamp, interval = ? unit_id = ? per_unit_id = ? description = ? orientation = ? integration = ? short_name = ? WHERE metric_key = ? AND org_id = ? RETURNING ? ) INSERT INTO metrics_metadata ( org_id, metric_key, metric_type, interval, unit_id, per_unit_id, description, orientation, integration, short_name ) SELECT ? WHERE NOT EXISTS ( SELECT ? FROM updates )",
			statementMetadata: StatementMetadata{
				Tables:     []string{"metrics_metadata"},
				Comments:   []string{},
				Commands:   []string{"UPDATE", "INSERT", "SELECT"},
				Procedures: []string{},
				Size:       34,
			},
		},
		{
			input: `
					/* Multi-line comment */
					SELECT * FROM clients WHERE (clients.first_name = ?) LIMIT ? BEGIN INSERT INTO owners (created_at, first_name, locked, orders_count, updated_at) VALUES (?, ?, ?, ?, ?) COMMIT`,
			expected: "SELECT * FROM clients WHERE ( clients.first_name = ? ) LIMIT ? BEGIN INSERT INTO owners ( created_at, first_name, locked, orders_count, updated_at ) VALUES ( ? ) COMMIT",
			statementMetadata: StatementMetadata{
				Tables:     []string{"clients", "owners"},
				Comments:   []string{"/* Multi-line comment */"},
				Commands:   []string{"SELECT", "BEGIN", "INSERT", "COMMIT"},
				Procedures: []string{},
				Size:       60,
			},
		},
		{
			input: `-- Single line comment
					-- Another single line comment
					-- Another another single line comment
					GRANT USAGE, DELETE ON SCHEMA datadog TO datadog`,
			expected: "GRANT USAGE, DELETE ON SCHEMA datadog TO datadog",
			statementMetadata: StatementMetadata{
				Tables:     []string{},
				Comments:   []string{"-- Single line comment", "-- Another single line comment", "-- Another another single line comment"},
				Commands:   []string{"GRANT", "DELETE"},
				Procedures: []string{},
				Size:       101,
			},
		},
		{
			input: `-- Testing table value constructor SQL expression
					SELECT * FROM (VALUES (?, ?)) AS d (id, animal)`,
			expected: "SELECT * FROM ( VALUES ( ? ) ) ( id, animal )",
			statementMetadata: StatementMetadata{
				Tables:     []string{},
				Comments:   []string{"-- Testing table value constructor SQL expression"},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       55,
			},
		},
		{
			input:    `ALTER TABLE tabletest DROP COLUMN columna`,
			expected: "ALTER TABLE tabletest DROP COLUMN columna",
			statementMetadata: StatementMetadata{
				Tables:     []string{"tabletest"},
				Comments:   []string{},
				Commands:   []string{"ALTER", "DROP"},
				Procedures: []string{},
				Size:       18,
			},
		},
		{
			input:    `REVOKE ALL ON SCHEMA datadog FROM datadog`,
			expected: "REVOKE ALL ON SCHEMA datadog FROM datadog",
			statementMetadata: StatementMetadata{
				Tables:     []string{"datadog"},
				Comments:   []string{},
				Commands:   []string{"REVOKE"},
				Procedures: []string{},
				Size:       13,
			},
		},
		{
			input:    "/* Testing explicit table SQL expression */ WITH T1 AS (SELECT PNO , PNAME , COLOR , WEIGHT , CITY FROM P WHERE CITY = ?), T2 AS (SELECT PNO, PNAME, COLOR, WEIGHT, CITY, ? * WEIGHT AS NEW_WEIGHT, ? AS NEW_CITY FROM T1), T3 AS ( SELECT PNO , PNAME, COLOR, NEW_WEIGHT AS WEIGHT, NEW_CITY AS CITY FROM T2), T4 AS ( TABLE P EXCEPT CORRESPONDING TABLE T1) TABLE T4 UNION CORRESPONDING TABLE T3",
			expected: "WITH T1 AS ( SELECT PNO, PNAME, COLOR, WEIGHT, CITY FROM P WHERE CITY = ? ), T2 AS ( SELECT PNO, PNAME, COLOR, WEIGHT, CITY, ? * WEIGHT, ? FROM T1 ), T3 AS ( SELECT PNO, PNAME, COLOR, NEW_WEIGHT, NEW_CITY FROM T2 ), T4 AS ( TABLE P EXCEPT CORRESPONDING TABLE T1 ) TABLE T4 UNION CORRESPONDING TABLE T3",
			statementMetadata: StatementMetadata{
				Tables:     []string{"P", "T2", "T4", "T3"},
				Comments:   []string{"/* Testing explicit table SQL expression */"},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       56,
			},
		},
		{
			// truncated
			input:    "SELECT * FROM users WHERE id =",
			expected: "SELECT * FROM users WHERE id =",
			statementMetadata: StatementMetadata{
				Tables:     []string{"users"},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       11,
			},
		},
		{
			input:    "SELECT d.id, d.uuid, d.org_id, d.creator_id, d.updater_id, d.monitor_id, d.parent_id, d.original_parent_id, d.scope, d.start_dt, d.end_dt, d.canceled_dt, d.active, d.disabled, d.created, d.modified, d.message, d.monitor_tags, d.recurrence, d.mute_first_recovery_notification, d.scope_v2_query, d.scope_v2 FROM monitor_downtime d, org o WHERE o.id = d.org_id AND d.modified >= ? AND o.partition_num = ANY (?, ?, ?)",
			expected: "SELECT d.id, d.uuid, d.org_id, d.creator_id, d.updater_id, d.monitor_id, d.parent_id, d.original_parent_id, d.scope, d.start_dt, d.end_dt, d.canceled_dt, d.active, d.disabled, d.created, d.modified, d.message, d.monitor_tags, d.recurrence, d.mute_first_recovery_notification, d.scope_v2_query, d.scope_v2 FROM monitor_downtime d, org o WHERE o.id = d.org_id AND d.modified >= ? AND o.partition_num = ANY ( ? )",
			statementMetadata: StatementMetadata{
				Tables:     []string{"monitor_downtime", "org"},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       25,
			},
		},
		{
			input:    "SELECT set_host_tags_bigint (? ARRAY[?, ?, ?])",
			expected: "SELECT set_host_tags_bigint ( ? ARRAY [ ? ] )",
			statementMetadata: StatementMetadata{
				Tables:     []string{},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       6,
			},
		},
		{
			input:    "/* ok comment */ UPDATE /*foo comment*/ table_name SET column_name = ? WHERE column_name = ?",
			expected: "UPDATE table_name SET column_name = ? WHERE column_name = ?",
			statementMetadata: StatementMetadata{
				Tables:     []string{"table_name"},
				Comments:   []string{"/* ok comment */", "/*foo comment*/"},
				Commands:   []string{"UPDATE"},
				Procedures: []string{},
				Size:       47,
			},
		},
		{
			input:    "SELECT * FROM users WHERE id IN (?, ?)",
			expected: `SELECT * FROM users WHERE id IN ( ? )`,
			statementMetadata: StatementMetadata{
				Tables:     []string{"users"},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       11,
			},
		},
		{
			input:    "SELECT $func$INSERT INTO table VALUES (?,?,?)$func$ FROM users",
			expected: "SELECT $func$INSERT INTO table VALUES ( ? )$func$ FROM users",
			statementMetadata: StatementMetadata{
				Tables:     []string{"users"},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       11,
			},
		},
		{
			input:    `DROP TABLE IF EXISTS users`,
			expected: `DROP TABLE IF EXISTS users`,
			statementMetadata: StatementMetadata{
				Tables:     []string{"users"},
				Comments:   []string{},
				Commands:   []string{"DROP"},
				Procedures: []string{},
				Size:       9,
			},
		},
		{
			input:    "SELECT * FROM ONLY users WHERE id = ?",
			expected: "SELECT * FROM ONLY users WHERE id = ?",
			statementMetadata: StatementMetadata{
				Tables:     []string{"users"},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       11,
			},
		},
		// Multi-byte UTF-8 characters should be preserved, not split into bytes.
		// This is a regression test for scanUnknown() byte-splitting bug.
		{
			input:    "SELECT a， b FROM t", // Full-width comma U+FF0C
			expected: "SELECT a ， b FROM t",
			statementMetadata: StatementMetadata{
				Tables:     []string{"t"},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       7,
			},
		},
		{
			input:    "SELECT a, b， c FROM t", // Mixed ASCII and full-width comma
			expected: "SELECT a, b ， c FROM t",
			statementMetadata: StatementMetadata{
				Tables:     []string{"t"},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       7,
			},
		},
		{
			input:    "VACUUM ANALYZE my_table",
			expected: "VACUUM ANALYZE my_table",
			statementMetadata: StatementMetadata{
				Tables:     []string{},
				Comments:   []string{},
				Commands:   []string{"VACUUM"},
				Procedures: []string{},
				Size:       6,
			},
		},
	}

	normalizer := NewNormalizer(
		WithCollectComments(true),
		WithCollectCommands(true),
		WithCollectTables(true),
		WithKeepSQLAlias(false),
	)

	for _, test := range tests {
		t.Run("", func(t *testing.T) {
			got, statementMetadata, err := normalizer.Normalize(test.input)
			assert.NoError(t, err)
			assert.Equal(t, test.expected, got)
			assertStatementMetadataEqual(t, &test.statementMetadata, statementMetadata)
		})
	}
}

func TestNormalizerNotCollectMetadata(t *testing.T) {
	tests := []struct {
		input             string
		expected          string
		statementMetadata StatementMetadata
	}{
		{
			input:    "SELECT ?",
			expected: "SELECT ?",
			statementMetadata: StatementMetadata{
				Tables:     []string{},
				Comments:   []string{},
				Commands:   []string{},
				Procedures: []string{},
				Size:       0,
			},
		},
		{
			input:    "SELECT * FROM users WHERE id = ?",
			expected: "SELECT * FROM users WHERE id = ?",
			statementMetadata: StatementMetadata{
				Tables:     []string{},
				Comments:   []string{},
				Commands:   []string{},
				Procedures: []string{},
				Size:       0,
			},
		},
		{
			input:    "SELECT id as ID, name as Name FROM users WHERE id IN (?, ?)",
			expected: "SELECT id as ID, name as Name FROM users WHERE id IN ( ? )",
			statementMetadata: StatementMetadata{
				Tables:     []string{},
				Comments:   []string{},
				Commands:   []string{},
				Procedures: []string{},
				Size:       0,
			},
		},
		{
			input:    `TRUNCATE TABLE datadog`,
			expected: "TRUNCATE TABLE datadog",
			statementMetadata: StatementMetadata{
				Tables:     []string{},
				Comments:   []string{},
				Commands:   []string{},
				Procedures: []string{},
				Size:       0,
			},
		},
	}

	normalizer := NewNormalizer(
		WithCollectComments(false),
		WithCollectCommands(false),
		WithCollectTables(false),
		WithKeepSQLAlias(true),
	)

	for _, test := range tests {
		t.Run("", func(t *testing.T) {
			got, statementMetadata, err := normalizer.Normalize(test.input)
			assert.NoError(t, err)
			assert.Equal(t, test.expected, got)
			assertStatementMetadataEqual(t, &test.statementMetadata, statementMetadata)
		})
	}
}

func TestNormalizerFormatting(t *testing.T) {
	tests := []struct {
		queries           []string
		expected          string
		uppercaseKeywords bool
	}{
		{
			queries: []string{
				"SELECT id,name, address FROM users where id = ?",
				"SELECT id, name, address FROM users where id = ?",
				"SELECT id,name, address FROM users where id =?",
				"SELECT id as ID, name as Name, address FROM users where id = ?",
			},
			expected: "SELECT id, name, address FROM users where id = ?",
		},
		{
			queries: []string{
				"SELECT id,name, address FROM users where id IN (?, ?,?, ?)",
				"SELECT id, name, address FROM users where id IN ( ? )",
				"SELECT id, name, address FROM users where id IN ( ? )",
				"SELECT id, name, address FROM users where id IN (?,?,?)",
			},
			expected: "SELECT id, name, address FROM users where id IN ( ? )",
		},
		{
			queries: []string{
				"SELECT * FROM discount where description LIKE ?",
				"select * from discount where description LIKE ?",
				"select * from discount where description like ?",
			},
			expected:          "SELECT * FROM discount WHERE description LIKE ?",
			uppercaseKeywords: true,
		},
		{
			queries: []string{
				"vacuum analyze my_table",
				"VACUUM ANALYZE my_table",
				"Vacuum Analyze my_table",
			},
			expected:          "VACUUM ANALYZE my_table",
			uppercaseKeywords: true,
		},
	}

	for _, test := range tests {
		t.Run("", func(t *testing.T) {
			normalizer := NewNormalizer(
				WithCollectComments(false),
				WithUppercaseKeywords(test.uppercaseKeywords),
			)
			for _, query := range test.queries {
				got, _, err := normalizer.Normalize(query)
				assert.NoError(t, err)
				assert.Equal(t, test.expected, got)
			}
		})
	}
}

func TestNormalizerRepeatedExecution(t *testing.T) {
	// This test is to ensure that repeated executions of the normalizer
	// should always produce the same normalized SQL.
	// This is also a good test to normalize a previous normalized SQL.
	tests := []struct {
		input             string
		expected          string
		statementMetadata StatementMetadata
	}{
		{
			input:    "SELECT * FROM users WHERE id = ?",
			expected: "SELECT * FROM users WHERE id = ?",
			statementMetadata: StatementMetadata{
				Tables:     []string{"users"},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       11,
			},
		},
		{
			input:    "SELECT * FROM users WHERE id IN (?, ?)",
			expected: "SELECT * FROM users WHERE id IN ( ? )",
			statementMetadata: StatementMetadata{
				Tables:     []string{"users"},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       11,
			},
		},
		{
			input: `
			/* this is a comment */
			SELECT h.id, h.org_id, h.name, ha.name as alias, h.created`,
			expected: "SELECT h.id, h.org_id, h.name, ha.name, h.created",
			statementMetadata: StatementMetadata{
				Tables:     []string{},
				Comments:   []string{"/* this is a comment */"},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       29,
			},
		},
		{
			input:    "SELECT u.id as ID, u.name as Name FROM users as u WHERE u.id = ?",
			expected: "SELECT u.id, u.name FROM users WHERE u.id = ?",
			statementMetadata: StatementMetadata{
				Tables:     []string{"users"},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       11,
			},
		},
	}
	normalizer := NewNormalizer(
		WithCollectCommands(true),
		WithCollectTables(true),
		WithCollectComments(true),
	)
	for _, test := range tests {
		t.Run("", func(t *testing.T) {
			input := test.input
			for i := 0; i < 10; i++ {
				got, statementMetadata, err := normalizer.Normalize(input)
				assert.NoError(t, err)
				assert.Equal(t, test.expected, got)
				assert.Equal(t, test.statementMetadata.Commands, statementMetadata.Commands)
				assert.Equal(t, test.statementMetadata.Tables, statementMetadata.Tables)
				// comments are stripped after the first execution
				if i == 0 {
					assert.Equal(t, test.statementMetadata.Comments, statementMetadata.Comments)
				} else {
					assert.Equal(t, []string{}, statementMetadata.Comments)
				}
				input = got
			}
		})
	}
}

func TestNormalizeDeobfuscatedSQL(t *testing.T) {
	// This test is to ensure that normalizer works with deobfuscated SQL.
	// This is important to allow users to opt out of obfuscation.
	tests := []struct {
		input               string
		expected            string
		statementMetadata   StatementMetadata
		normalizationConfig *normalizerConfig
		lexerOptions        []lexerOption
	}{
		{
			input:    "SELECT id,name, address FROM users where id = 1",
			expected: "SELECT id, name, address FROM users where id = 1",
			statementMetadata: StatementMetadata{
				Tables:     []string{"users"},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       11,
			},
			normalizationConfig: &normalizerConfig{
				CollectComments: true,
				CollectCommands: true,
				CollectTables:   true,
				KeepSQLAlias:    false,
			},
		},
		{
			input:    "SELECT id,name, address FROM users where id IN (1, 2, 3, 4)",
			expected: "SELECT id, name, address FROM users where id IN ( 1, 2, 3, 4 )",
			statementMetadata: StatementMetadata{
				Tables:     []string{"users"},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       11,
			},
			normalizationConfig: &normalizerConfig{
				CollectComments: true,
				CollectCommands: true,
				CollectTables:   true,
				KeepSQLAlias:    false,
			},
		},
		{
			input: `
			/* test comment */
			SELECT id,name, address FROM users where id IN (1, 2, 3, 4)`,
			expected: "SELECT id, name, address FROM users where id IN ( 1, 2, 3, 4 )",
			statementMetadata: StatementMetadata{
				Tables:     []string{"users"},
				Comments:   []string{"/* test comment */"},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       29,
			},
			normalizationConfig: &normalizerConfig{
				CollectComments: true,
				CollectCommands: true,
				CollectTables:   true,
				KeepSQLAlias:    false,
			},
		},
		{
			// comments should be stripped even when CollectComments is false
			input: `
			/* test comment */
			SELECT id,name, address FROM users where id IN (1, 2, 3, 4)`,
			expected: "SELECT id, name, address FROM users where id IN ( 1, 2, 3, 4 )",
			statementMetadata: StatementMetadata{
				Tables:     []string{"users"},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       11,
			},
			normalizationConfig: &normalizerConfig{
				CollectComments: false,
				CollectCommands: true,
				CollectTables:   true,
				KeepSQLAlias:    false,
			},
		},
		{
			input: `
			/* this is a comment */
			SELECT h.id, h.org_id, h.name, ha.name as alias, h.created`,
			expected: "SELECT h.id, h.org_id, h.name, ha.name, h.created",
			statementMetadata: StatementMetadata{
				Tables:     []string{},
				Comments:   []string{"/* this is a comment */"},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       29,
			},
			normalizationConfig: &normalizerConfig{
				CollectComments: true,
				CollectCommands: true,
				CollectTables:   true,
				KeepSQLAlias:    false,
			},
		},
		{
			input:    "SELECT u.id as ID, u.name as Name FROM users as u WHERE u.id = '123'",
			expected: "SELECT u.id, u.name FROM users WHERE u.id = '123'",
			statementMetadata: StatementMetadata{
				Tables:     []string{"users"},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       11,
			},
			normalizationConfig: &normalizerConfig{
				CollectComments: true,
				CollectCommands: true,
				CollectTables:   true,
				KeepSQLAlias:    false,
			},
		},
		{
			input:    "SELECT u.id as ID, u.name as Name FROM users as u WHERE u.id = '123'",
			expected: "SELECT u.id as ID, u.name as Name FROM users as u WHERE u.id = '123'",
			statementMetadata: StatementMetadata{
				Tables:     []string{"users"},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       11,
			},
			normalizationConfig: &normalizerConfig{
				CollectComments: true,
				CollectCommands: true,
				CollectTables:   true,
				KeepSQLAlias:    true,
			},
		},
		{
			input:    `SELECT * FROM "users" WHERE id = ?`,
			expected: `SELECT * FROM users WHERE id = ?`,
			statementMetadata: StatementMetadata{
				Tables:     []string{`users`},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       11,
			},
			normalizationConfig: &normalizerConfig{
				CollectComments: true,
				CollectCommands: true,
				CollectTables:   true,
				KeepSQLAlias:    true,
			},
		},
		{
			input:    `SELECT * FROM "users" WHERE id = ?`,
			expected: `SELECT * FROM "users" WHERE id = ?`,
			statementMetadata: StatementMetadata{
				Tables:     []string{`users`},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       11,
			},
			normalizationConfig: &normalizerConfig{
				CollectComments:         true,
				CollectCommands:         true,
				CollectTables:           true,
				KeepSQLAlias:            true,
				KeepIdentifierQuotation: true,
			},
		},
		{
			input:    `SELECT * FROM public."users" WHERE id = ?`,
			expected: `SELECT * FROM public."users" WHERE id = ?`,
			statementMetadata: StatementMetadata{
				Tables:     []string{`public."users"`},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       20,
			},
			normalizationConfig: &normalizerConfig{
				CollectComments:         true,
				CollectCommands:         true,
				CollectTables:           true,
				KeepSQLAlias:            true,
				KeepIdentifierQuotation: true,
			},
		},
		{
			input:    `SELECT * FROM "users" WHERE id = ?`,
			expected: `SELECT * FROM users WHERE id = ?`,
			statementMetadata: StatementMetadata{
				Tables:     []string{},
				Comments:   []string{},
				Commands:   []string{},
				Procedures: []string{},
				Size:       0,
			},
			normalizationConfig: &normalizerConfig{
				CollectComments:         false,
				CollectCommands:         false,
				CollectTables:           false,
				KeepSQLAlias:            false,
				KeepIdentifierQuotation: false,
			},
		},
		// Multi-byte UTF-8 quoted identifiers should have quotes stripped correctly.
		// This is a regression test for scanDoubleQuotedIdentifier() byte-splitting bug.
		{
			input:    `SELECT * FROM "über" WHERE id = ?`,
			expected: `SELECT * FROM über WHERE id = ?`,
			statementMetadata: StatementMetadata{
				Tables:     []string{`über`},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       11, // über(5 bytes) + SELECT(6 bytes)
			},
			normalizationConfig: &normalizerConfig{
				CollectComments:         true,
				CollectCommands:         true,
				CollectTables:           true,
				KeepSQLAlias:            false,
				KeepIdentifierQuotation: false,
			},
		},
		{
			input:    `SELECT * FROM "世界" WHERE id = ?`,
			expected: `SELECT * FROM 世界 WHERE id = ?`,
			statementMetadata: StatementMetadata{
				Tables:     []string{`世界`},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       12, // 世界(6 bytes) + SELECT(6 bytes)
			},
			normalizationConfig: &normalizerConfig{
				CollectComments:         true,
				CollectCommands:         true,
				CollectTables:           true,
				KeepSQLAlias:            false,
				KeepIdentifierQuotation: false,
			},
		},
		{
			input:    `SELECT a AS "café" FROM t`,
			expected: `SELECT a AS café FROM t`,
			statementMetadata: StatementMetadata{
				Tables:     []string{`t`},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       7, // t(1 byte) + SELECT(6 bytes)
			},
			normalizationConfig: &normalizerConfig{
				CollectComments:         true,
				CollectCommands:         true,
				CollectTables:           true,
				KeepSQLAlias:            true,
				KeepIdentifierQuotation: false,
			},
		},
		{
			input:    `SELECT mytable.mycol AS "mytable.mycol" FROM mytable`,
			expected: `SELECT mytable.mycol AS "mytable.mycol" FROM mytable`,
			statementMetadata: StatementMetadata{
				Tables:     []string{`mytable`},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       13,
			},
			normalizationConfig: &normalizerConfig{
				CollectComments:         true,
				CollectCommands:         true,
				CollectTables:           true,
				KeepSQLAlias:            true,
				KeepIdentifierQuotation: false,
			},
		},
		{
			input:    `SELECT * FROM "public"."users" WHERE id = ?`,
			expected: `SELECT * FROM public.users WHERE id = ?`,
			statementMetadata: StatementMetadata{
				Tables:     []string{`public.users`},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       18,
			},
			normalizationConfig: &normalizerConfig{
				CollectComments: true,
				CollectCommands: true,
				CollectTables:   true,
				KeepSQLAlias:    true,
			},
		},
		{
			input:    `SELECT * FROM "public"."users" WHERE id = ?`,
			expected: `SELECT * FROM "public"."users" WHERE id = ?`,
			statementMetadata: StatementMetadata{
				Tables:     []string{`public.users`},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       18,
			},
			normalizationConfig: &normalizerConfig{
				CollectComments:         true,
				CollectCommands:         true,
				CollectTables:           true,
				KeepSQLAlias:            true,
				KeepIdentifierQuotation: true,
			},
		},
		{
			input:    "SELECT * FROM `public`.`users` WHERE id = ?",
			expected: `SELECT * FROM public.users WHERE id = ?`,
			statementMetadata: StatementMetadata{
				Tables:     []string{`public.users`},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       18,
			},
			normalizationConfig: &normalizerConfig{
				CollectComments: true,
				CollectCommands: true,
				CollectTables:   true,
				KeepSQLAlias:    true,
			},
			lexerOptions: []lexerOption{
				WithDBMS(DBMSMySQL),
			},
		},
		{
			input:    "SELECT * FROM `public`.`users` WHERE id = ?",
			expected: "SELECT * FROM `public`.`users` WHERE id = ?",
			statementMetadata: StatementMetadata{
				Tables:     []string{`public.users`},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       18,
			},
			normalizationConfig: &normalizerConfig{
				CollectComments:         true,
				CollectCommands:         true,
				CollectTables:           true,
				KeepSQLAlias:            true,
				KeepIdentifierQuotation: true,
			},
			lexerOptions: []lexerOption{
				WithDBMS(DBMSMySQL),
			},
		},
		{
			input:    `SELECT * FROM [public].[users] WHERE id = ?`,
			expected: `SELECT * FROM public.users WHERE id = ?`,
			statementMetadata: StatementMetadata{
				Tables:     []string{`public.users`},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       18,
			},
			normalizationConfig: &normalizerConfig{
				CollectComments: true,
				CollectCommands: true,
				CollectTables:   true,
				KeepSQLAlias:    true,
			},
			lexerOptions: []lexerOption{
				WithDBMS(DBMSSQLServer),
			},
		},
		{
			input:    `SELECT * FROM [public].[users] WHERE id = ?`,
			expected: `SELECT * FROM [public].[users] WHERE id = ?`,
			statementMetadata: StatementMetadata{
				Tables:     []string{`public.users`},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       18,
			},
			normalizationConfig: &normalizerConfig{
				CollectComments:         true,
				CollectCommands:         true,
				CollectTables:           true,
				KeepSQLAlias:            true,
				KeepIdentifierQuotation: true,
			},
			lexerOptions: []lexerOption{
				WithDBMS(DBMSSQLServer),
			},
		},
		{
			// simple bracket-quoted column after dot — no space, brackets stripped, metadata on
			input:    `SELECT t.[SimpleCol] FROM dbo.SomeTable AS t`,
			expected: `SELECT t.SimpleCol FROM dbo.SomeTable AS t`,
			statementMetadata: StatementMetadata{
				Tables:     []string{`dbo.SomeTable`},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       19,
			},
			normalizationConfig: &normalizerConfig{
				CollectComments: true,
				CollectCommands: true,
				CollectTables:   true,
				KeepSQLAlias:    true,
			},
			lexerOptions: []lexerOption{
				WithDBMS(DBMSSQLServer),
			},
		},
		{
			// same as above with all metadata collection disabled — output must be identical
			input:    `SELECT t.[SimpleCol] FROM dbo.SomeTable AS t`,
			expected: `SELECT t.SimpleCol FROM dbo.SomeTable AS t`,
			statementMetadata: StatementMetadata{
				Tables:     []string{},
				Comments:   []string{},
				Commands:   []string{},
				Procedures: []string{},
				Size:       0,
			},
			normalizationConfig: &normalizerConfig{
				KeepSQLAlias: true,
			},
			lexerOptions: []lexerOption{
				WithDBMS(DBMSSQLServer),
			},
		},
		{
			input:    `SELECT t.[Column With Spaces] FROM dbo.SomeTable AS t`,
			expected: `SELECT t.[Column With Spaces] FROM dbo.SomeTable AS t`,
			statementMetadata: StatementMetadata{
				Tables:     []string{`dbo.SomeTable`},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       19,
			},
			normalizationConfig: &normalizerConfig{
				CollectComments: true,
				CollectCommands: true,
				CollectTables:   true,
				KeepSQLAlias:    true,
			},
			lexerOptions: []lexerOption{
				WithDBMS(DBMSSQLServer),
			},
		},
		{
			input:    `SELECT [First Name], [Last Name] FROM [My Table]`,
			expected: `SELECT [First Name], [Last Name] FROM [My Table]`,
			statementMetadata: StatementMetadata{
				Tables:     []string{`My Table`},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       14,
			},
			normalizationConfig: &normalizerConfig{
				CollectComments: true,
				CollectCommands: true,
				CollectTables:   true,
				KeepSQLAlias:    true,
			},
			lexerOptions: []lexerOption{
				WithDBMS(DBMSSQLServer),
			},
		},
		{
			input:    `( @p1 bigint ) SELECT * from dbm_user as prepared_user WHERE id = @p1`,
			expected: `SELECT * from dbm_user as prepared_user WHERE id = @p1`,
			statementMetadata: StatementMetadata{
				Tables:     []string{`dbm_user`},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       14,
			},
			normalizationConfig: &normalizerConfig{
				CollectComments:         true,
				CollectCommands:         true,
				CollectTables:           true,
				KeepSQLAlias:            true,
				KeepIdentifierQuotation: true,
			},
			lexerOptions: []lexerOption{
				WithDBMS(DBMSSQLServer),
			},
		},
	}

	for _, test := range tests {
		t.Run("", func(t *testing.T) {
			normalizer := NewNormalizer(
				WithCollectComments(test.normalizationConfig.CollectComments),
				WithCollectCommands(test.normalizationConfig.CollectCommands),
				WithCollectTables(test.normalizationConfig.CollectTables),
				WithKeepSQLAlias(test.normalizationConfig.KeepSQLAlias),
				WithKeepIdentifierQuotation(test.normalizationConfig.KeepIdentifierQuotation),
			)
			got, statementMetadata, err := normalizer.Normalize(test.input, test.lexerOptions...)
			assert.NoError(t, err)
			assert.Equal(t, test.expected, got)
			assertStatementMetadataEqual(t, &test.statementMetadata, statementMetadata)
		})
	}
}

func TestNormalizeMySQLPerformanceSchemaQualifiedIdentifiers(t *testing.T) {
	input := "SELECT `performance_schema` . `events_statements_summary_by_digest` . `DIGEST_TEXT` " +
		"FROM `performance_schema` . `events_statements_summary_by_digest` " +
		"WHERE `SCHEMA_NAME` = ?"
	expected := "SELECT performance_schema.events_statements_summary_by_digest.DIGEST_TEXT " +
		"FROM performance_schema.events_statements_summary_by_digest WHERE SCHEMA_NAME = ?"

	normalizer := NewNormalizer(WithCollectTables(true))
	got, metadata, err := normalizer.Normalize(input, WithDBMS(DBMSMySQL))
	assert.NoError(t, err)
	assert.Equal(t, expected, got)
	assert.Equal(t, []string{"performance_schema.events_statements_summary_by_digest"}, metadata.Tables)
}

func TestNormalizeMySQLSpacedQualifiedNameBeforeParentheses(t *testing.T) {
	normalizer := NewNormalizer(WithRemoveSpaceBetweenParentheses(true))
	tests := []struct {
		spaced   string
		adjacent string
	}{
		{spaced: "SELECT mydb . func(1)", adjacent: "SELECT mydb.func(1)"},
		{spaced: "INSERT INTO mydb . table(id) VALUES (1)", adjacent: "INSERT INTO mydb.table(id) VALUES (1)"},
	}

	for _, tt := range tests {
		got, _, err := normalizer.Normalize(tt.spaced, WithDBMS(DBMSMySQL))
		assert.NoError(t, err)
		assert.Equal(t, tt.adjacent, got)
	}
}

func TestGroupObfuscatedValues(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{
			input:    "(?)",
			expected: "( ? )",
		},
		{
			input:    "( ? )",
			expected: "( ? )",
		},
		{
			input:    "(?, ?)",
			expected: "( ? )",
		},
		{
			input:    "( ?, ?, ? )",
			expected: "( ? )",
		},
		{
			input:    "( ?, ? )",
			expected: "( ? )",
		},
		{
			input:    "( ?,?)",
			expected: "( ? )",
		},
		{
			input:    "[ ? ]",
			expected: "[ ? ]",
		},
		{
			input:    "[?, ?]",
			expected: "[ ? ]",
		},
		{
			input:    "[ ?, ?, ? ]",
			expected: "[ ? ]",
		},
		{
			input:    "[ ? ]",
			expected: "[ ? ]",
		},
		{
			input:    "[ ?, ? ]",
			expected: "[ ? ]",
		},
		{
			input:    "[ ?,?]",
			expected: "[ ? ]",
		},
		{
			input:    "ANY(?)",
			expected: "ANY ( ? )",
		},
		{
			input:    "ANY(?, ?)",
			expected: "ANY ( ? )",
		},
		{
			input:    "(?)",
			expected: "( ? )",
		},
		{
			input:    "( ? )",
			expected: "( ? )",
		},
		{
			input:    "(?, ?)",
			expected: "( ? )",
		},
		{
			input:    "( ?, ?, ? )",
			expected: "( ? )",
		},
		{
			input:    "( ?, ? )",
			expected: "( ? )",
		},
		{
			input:    "( ?,?)",
			expected: "( ? )",
		},
		{
			input:    "[ ? ]",
			expected: "[ ? ]",
		},
		{
			input:    "[?, ?]",
			expected: "[ ? ]",
		},
		{
			input:    "[ ?, ?, ? ]",
			expected: "[ ? ]",
		},
		{
			input:    "[ ? ]",
			expected: "[ ? ]",
		},
	}

	for _, test := range tests {
		t.Run("", func(t *testing.T) {
			normalizer := NewNormalizer()
			got, _, _ := normalizer.Normalize(test.input)
			assert.Equal(t, test.expected, got)
		})
	}
}

func TestNormalizerStoredProcedure(t *testing.T) {
	tests := []struct {
		input             string
		expected          string
		statementMetadata StatementMetadata
	}{
		{
			input: `
			CREATE PROCEDURE TestProcedure(id INT)
			BEGIN
				SELECT * FROM users WHERE id = id;
			END;
			`,
			expected: "CREATE PROCEDURE TestProcedure ( id INT ) BEGIN SELECT * FROM users WHERE id = id; END",
			statementMetadata: StatementMetadata{
				Tables:     []string{"users"},
				Comments:   []string{},
				Commands:   []string{"CREATE", "BEGIN", "SELECT"},
				Procedures: []string{"TestProcedure"},
				Size:       35,
			},
		},
		{
			input: `
			CREATE PROC TestProcedure(id INT)
			BEGIN
				UPDATE users SET name = 'test' WHERE id = id;
			END;
			`,
			expected: "CREATE PROC TestProcedure ( id INT ) BEGIN UPDATE users SET name = 'test' WHERE id = id; END",
			statementMetadata: StatementMetadata{
				Tables:     []string{"users"},
				Comments:   []string{},
				Commands:   []string{"CREATE", "BEGIN", "UPDATE"},
				Procedures: []string{"TestProcedure"},
				Size:       35,
			},
		},
		{
			input: `
			CREATE OR REPLACE PROCEDURE TestProcedure(id INT)
			BEGIN
				DELETE FROM users WHERE id = id;
			END;
			`,
			expected: "CREATE OR REPLACE PROCEDURE TestProcedure ( id INT ) BEGIN DELETE FROM users WHERE id = id; END",
			statementMetadata: StatementMetadata{
				Tables:     []string{"users"},
				Comments:   []string{},
				Commands:   []string{"CREATE", "BEGIN", "DELETE"},
				Procedures: []string{"TestProcedure"},
				Size:       35,
			},
		},
		{
			input:    "?",
			expected: "?",
			statementMetadata: StatementMetadata{
				Tables:     []string{},
				Comments:   []string{},
				Commands:   []string{},
				Procedures: []string{},
				Size:       0,
			},
		},
	}

	normalizer := NewNormalizer(
		WithCollectComments(true),
		WithCollectCommands(true),
		WithCollectTables(true),
		WithCollectProcedures(true),
	)

	for _, test := range tests {
		t.Run("", func(t *testing.T) {
			got, statementMetadata, err := normalizer.Normalize(test.input)
			assert.NoError(t, err)
			assert.Equal(t, test.expected, got)
			assertStatementMetadataEqual(t, &test.statementMetadata, statementMetadata)
		})
	}
}

func TestNormalizerWithoutSpaceBetweenParentheses(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{
			input:    "SELECT count(*) FROM users",
			expected: "SELECT count(*) FROM users",
		},
		{
			input:    "SELECT * FROM users WHERE id IN (?, ?)",
			expected: "SELECT * FROM users WHERE id IN (?)",
		},
		{
			input:    "INSERT INTO my_table (numbers) VALUES (array[1,2,3])",
			expected: "INSERT INTO my_table (numbers) VALUES (array [1, 2, 3])",
		},
		{
			input:    "BEGIN dbms_output.enable (?); END",
			expected: "BEGIN dbms_output.enable (?); END",
		},
	}

	for _, test := range tests {
		t.Run("", func(t *testing.T) {
			normalizer := NewNormalizer(WithRemoveSpaceBetweenParentheses(true))
			got, _, _ := normalizer.Normalize(test.input)
			assert.Equal(t, test.expected, got)
		})
	}
}

func TestNormalizerKeepTrailingSemicolon(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{
			input:    "SELECT * FROM users;",
			expected: "SELECT * FROM users;",
		},
		{
			input:    "BEGIN NULL; END;",
			expected: "BEGIN NULL; END;",
		},
	}

	for _, test := range tests {
		t.Run("", func(t *testing.T) {
			normalizer := NewNormalizer(WithKeepTrailingSemicolon(true))
			got, _, _ := normalizer.Normalize(test.input)
			assert.Equal(t, test.expected, got)
		})
	}
}

func ExampleNormalizer() {
	normalizer := NewNormalizer(
		WithCollectComments(true),
		WithCollectCommands(true),
		WithCollectTables(true),
		WithCollectProcedures(true),
		WithKeepSQLAlias(false),
	)

	normalizedSQL, statementMetadata, _ := normalizer.Normalize(
		`
		/* this is a comment */
		SELECT * FROM users WHERE id in (?, ?)
		`,
	)

	fmt.Println(normalizedSQL)
	fmt.Println(statementMetadata)
	// Output: SELECT * FROM users WHERE id in ( ? )
	// &{34 [users] [/* this is a comment */] [SELECT] []}
}

func TestNormalizerCTEWithoutCollectTables(t *testing.T) {
	// This test is to ensure that the normalizer can normalize SQL with CTEs
	// even when CollectTables is disabled.
	tests := []struct {
		input    string
		expected string
	}{
		{
			input: `
				WITH cte AS (
					SELECT id, name, age
					FROM person
					WHERE age > ?
				)
				SELECT * FROM cte
			`,
			expected: "WITH cte AS ( SELECT id, name, age FROM person WHERE age > ? ) SELECT * FROM cte",
		},
		{
			input: `
				WITH updates AS (
					UPDATE metrics_metadata
					SET metric_type = ?
					WHERE metric_key = ?
					RETURNING ?
				)
				INSERT INTO metrics_metadata ( org_id, metric_key )
				SELECT ? WHERE NOT EXISTS ( SELECT ? FROM updates )
			`,
			expected: "WITH updates AS ( UPDATE metrics_metadata SET metric_type = ? WHERE metric_key = ? RETURNING ? ) INSERT INTO metrics_metadata ( org_id, metric_key ) SELECT ? WHERE NOT EXISTS ( SELECT ? FROM updates )",
		},
	}

	// Create normalizer WITHOUT CollectTables enabled
	normalizer := NewNormalizer(
		WithCollectComments(true),
		WithCollectCommands(true),
		WithCollectTables(false),
	)

	for _, test := range tests {
		t.Run("", func(t *testing.T) {
			got, _, err := normalizer.Normalize(test.input)
			assert.NoError(t, err)
			assert.Equal(t, test.expected, got)
		})
	}
}

func TestNormalizerCTEASWithAliasRemoval(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"WITH c AS MATERIALIZED (SELECT 1) SELECT * FROM c", "WITH c AS MATERIALIZED ( SELECT 1 ) SELECT * FROM c"},
		{"WITH c AS NOT MATERIALIZED (SELECT 1) SELECT * FROM c", "WITH c AS NOT MATERIALIZED ( SELECT 1 ) SELECT * FROM c"},
		{"WITH c AS MATERIALIZED(SELECT 1) SELECT * FROM c", "WITH c AS MATERIALIZED ( SELECT 1 ) SELECT * FROM c"},
		{"WITH c AS /* hint */ MATERIALIZED /* hint */ (SELECT 1) SELECT * FROM c", "WITH c AS MATERIALIZED ( SELECT 1 ) SELECT * FROM c"},
		{"WITH c AS (SELECT 1) SELECT * FROM c", "WITH c AS ( SELECT 1 ) SELECT * FROM c"},
		{"WITH c AS MATERIALIZED (SELECT 1 AS value) SELECT * FROM c AS alias", "WITH c AS MATERIALIZED ( SELECT 1 ) SELECT * FROM c"},
		{"WITH c AS (SELECT 1), d AS MATERIALIZED (SELECT * FROM c) SELECT * FROM d", "WITH c AS ( SELECT 1 ), d AS MATERIALIZED ( SELECT * FROM c ) SELECT * FROM d"},
		{"WITH c(v) AS (SELECT 1) SELECT * FROM c", "WITH c ( v ) AS ( SELECT 1 ) SELECT * FROM c"},
		{"WITH RECURSIVE c AS (SELECT 1) SELECT * FROM c", "WITH RECURSIVE c AS ( SELECT 1 ) SELECT * FROM c"},
		{"WITH RECURSIVE c AS MATERIALIZED (SELECT 1) SELECT * FROM c", "WITH RECURSIVE c AS MATERIALIZED ( SELECT 1 ) SELECT * FROM c"},
		{"WITH \"c\" AS MATERIALIZED (SELECT 1) SELECT * FROM c", "WITH c AS MATERIALIZED ( SELECT 1 ) SELECT * FROM c"},
		{"WITH window AS MATERIALIZED (SELECT 1) SELECT * FROM window", "WITH window AS MATERIALIZED ( SELECT 1 ) SELECT * FROM window"},
		{"WITH key AS MATERIALIZED (SELECT 1) SELECT * FROM key", "WITH key AS MATERIALIZED ( SELECT 1 ) SELECT * FROM key"},
		{"WITH c AS (WITH d AS (SELECT 1) SELECT * FROM d) SELECT * FROM c", "WITH c AS ( WITH d AS ( SELECT 1 ) SELECT * FROM d ) SELECT * FROM c"},
		{strings.Repeat("WITH c AS (", 5) + "SELECT 1" + strings.Repeat(") SELECT * FROM c", 5), strings.Repeat("WITH c AS ( ", 5) + "SELECT 1" + strings.Repeat(" ) SELECT * FROM c", 5)},
		{"SELECT * FROM (WITH c AS (SELECT 1) SELECT * FROM c) AS t", "SELECT * FROM ( WITH c AS ( SELECT 1 ) SELECT * FROM c )"},
		{"SELECT * FROM (WITH c AS (SELECT 1) SELECT * FROM c) AS t UNION ALL SELECT * FROM (WITH d AS (SELECT 2) SELECT * FROM d) AS u", "SELECT * FROM ( WITH c AS ( SELECT 1 ) SELECT * FROM c ) UNION ALL SELECT * FROM ( WITH d AS ( SELECT 2 ) SELECT * FROM d )"},
		{"wItH c aS (SELECT 1) SELECT * FROM c", "wItH c aS ( SELECT 1 ) SELECT * FROM c"},
		{"wItH c aS mAtErIaLiZeD (SELECT 1) SELECT * FROM c", "wItH c aS mAtErIaLiZeD ( SELECT 1 ) SELECT * FROM c"},
		{"SELECT 1 AS materialized FROM t AS alias", "SELECT 1 FROM t"},
		{"SELECT x AS \"materialized\" FROM t", "SELECT x FROM t"},
		{"SELECT * FROM t AS materialized", "SELECT * FROM t"},
		{"WITH c(v) AS MATERIALIZED (SELECT 1) SELECT * FROM c", "WITH c ( v ) AS MATERIALIZED ( SELECT 1 ) SELECT * FROM c"},
		{"WITH a AS (SELECT 1), c(v) AS MATERIALIZED (SELECT 1) SELECT * FROM c", "WITH a AS ( SELECT 1 ), c ( v ) AS MATERIALIZED ( SELECT 1 ) SELECT * FROM c"},
		{"WITH a AS (WITH b AS MATERIALIZED (SELECT 1) SELECT * FROM b), c AS MATERIALIZED (SELECT 2) SELECT * FROM a, c", "WITH a AS ( WITH b AS MATERIALIZED ( SELECT 1 ) SELECT * FROM b ), c AS MATERIALIZED ( SELECT 2 ) SELECT * FROM a, c"},
		{strings.Repeat("WITH c AS MATERIALIZED (", 8) + "SELECT 1" + strings.Repeat(") SELECT * FROM c", 8), strings.Repeat("WITH c AS MATERIALIZED ( ", 8) + "SELECT 1" + strings.Repeat(" ) SELECT * FROM c", 8)},
		{"(WITH c AS (SELECT 1) SELECT * FROM c)", "( WITH c AS ( SELECT 1 ) SELECT * FROM c )"},
		{"(WITH c AS MATERIALIZED (SELECT 1) SELECT * FROM c)", "( WITH c AS MATERIALIZED ( SELECT 1 ) SELECT * FROM c )"},
		{"WITH c AS MATERIALIZED (SELECT 1) SELECT * FROM c; WITH d AS MATERIALIZED (SELECT 2) SELECT * FROM d AS x", "WITH c AS MATERIALIZED ( SELECT 1 ) SELECT * FROM c; WITH d AS MATERIALIZED ( SELECT 2 ) SELECT * FROM d"},
		{"INSERT INTO t WITH c AS MATERIALIZED (SELECT 1) SELECT * FROM c", "INSERT INTO t WITH c AS MATERIALIZED ( SELECT 1 ) SELECT * FROM c"},
		{"SELECT * FROM unnest(arr) WITH ORDINALITY AS t", "SELECT * FROM unnest ( arr ) WITH ORDINALITY"},
		{"SELECT * FROM unnest(arr) WITH ORDINALITY AS materialized", "SELECT * FROM unnest ( arr ) WITH ORDINALITY"},
		{"WITH c AS (SELECT * FROM unnest(a) WITH ORDINALITY AS t) SELECT * FROM c AS z", "WITH c AS ( SELECT * FROM unnest ( a ) WITH ORDINALITY ) SELECT * FROM c"},
		{"WITH c AS (SELECT * FROM t WITH (NOLOCK)), d AS MATERIALIZED (SELECT 1) SELECT * FROM d", "WITH c AS ( SELECT * FROM t WITH ( NOLOCK ) ), d AS MATERIALIZED ( SELECT 1 ) SELECT * FROM d"},
		{"WITH RECURSIVE t(n) AS (SELECT 1) SEARCH DEPTH FIRST BY n SET ord, u AS MATERIALIZED (SELECT 1) SELECT * FROM u", "WITH RECURSIVE t ( n ) AS ( SELECT 1 ) SEARCH DEPTH FIRST BY n SET ord, u AS MATERIALIZED ( SELECT 1 ) SELECT * FROM u"},
		{"WITH RECURSIVE t(n) AS (SELECT 1) CYCLE n SET is_cycle USING path, u AS MATERIALIZED (SELECT 1) SELECT * FROM u", "WITH RECURSIVE t ( n ) AS ( SELECT 1 ) CYCLE n SET is_cycle USING path, u AS MATERIALIZED ( SELECT 1 ) SELECT * FROM u"},
	}
	normalizer := NewNormalizer(WithKeepSQLAlias(false))
	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			got, _, err := normalizer.Normalize(test.input)
			assert.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}

func TestNormalizerCTEASWithAliasRemovalOptions(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
		opts  []normalizerOption
	}{
		{
			name:  "remove space between parentheses",
			input: "WITH c AS MATERIALIZED (SELECT 1 AS v) SELECT * FROM c",
			want:  "WITH c AS MATERIALIZED (SELECT 1) SELECT * FROM c",
			opts:  []normalizerOption{WithRemoveSpaceBetweenParentheses(true)},
		},
		{
			name:  "uppercase keywords",
			input: "with c as materialized (select 1) select * from c",
			want:  "with c as materialized ( SELECT 1 ) SELECT * FROM c",
			opts:  []normalizerOption{WithUppercaseKeywords(true)},
		},
		{
			name:  "keep alias",
			input: "WITH c AS MATERIALIZED (SELECT 1 AS materialized) SELECT * FROM c AS x",
			want:  "WITH c AS MATERIALIZED ( SELECT 1 AS materialized ) SELECT * FROM c AS x",
			opts:  []normalizerOption{WithKeepSQLAlias(true)},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			normalizer := NewNormalizer(append([]normalizerOption{WithKeepSQLAlias(false)}, test.opts...)...)
			got, _, err := normalizer.Normalize(test.input)
			assert.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}

func TestObfuscateAndNormalizeCTEASMaterialized(t *testing.T) {
	obfuscator := NewObfuscator()
	normalizer := NewNormalizer(WithKeepSQLAlias(false))
	got, _, err := ObfuscateAndNormalize("WITH c AS MATERIALIZED (SELECT 1 AS v FROM t WHERE id = 42) SELECT * FROM c AS x", obfuscator, normalizer)
	assert.NoError(t, err)
	assert.Equal(t, "WITH c AS MATERIALIZED ( SELECT ? FROM t WHERE id = ? ) SELECT * FROM c", got)
}

func TestNormalizerCastASWithAliasRemoval(t *testing.T) {
	tests := []struct {
		dbms  DBMSType
		input string
		want  string
	}{
		{DBMSPostgres, "SELECT CAST(x AS integer) FROM t", "SELECT CAST ( x AS integer ) FROM t"},
		{DBMSPostgres, "SELECT CAST (x AS integer) FROM t", "SELECT CAST ( x AS integer ) FROM t"},
		{DBMSPostgres, "SELECT CAST /* c */ (x AS integer) FROM t", "SELECT CAST ( x AS integer ) FROM t"},
		{DBMSPostgres, "SELECT cAsT(x aS integer) FROM t", "SELECT cAsT ( x aS integer ) FROM t"},
		{DBMSPostgres, "SELECT CAST(x AS TIMESTAMP WITH TIME ZONE) FROM t", "SELECT CAST ( x AS TIMESTAMP WITH TIME ZONE ) FROM t"},
		{DBMSPostgres, "SELECT CAST(x AS double precision) FROM t", "SELECT CAST ( x AS double precision ) FROM t"},
		{DBMSPostgres, "SELECT CAST(x AS \"MyType\") FROM t", "SELECT CAST ( x AS MyType ) FROM t"},
		{DBMSPostgres, "SELECT CAST(x AS public.mytype) FROM t", "SELECT CAST ( x AS public.mytype ) FROM t"},
		{DBMSPostgres, "SELECT CAST(x AS int[]) FROM t", "SELECT CAST ( x AS int [ ] ) FROM t"},
		{DBMSPostgres, "SELECT CAST(x AS varchar(10)) FROM t", "SELECT CAST ( x AS varchar ( 10 ) ) FROM t"},
		{DBMSPostgres, "SELECT CAST(x AS integer) AS y FROM t AS a", "SELECT CAST ( x AS integer ) FROM t"},
		{DBMSPostgres, "SELECT CAST(CAST(x AS text) AS integer) AS y", "SELECT CAST ( CAST ( x AS text ) AS integer )"},
		{DBMSPostgres, "SELECT " + strings.Repeat("CAST(", 5) + "x" + strings.Repeat(" AS integer)", 5), "SELECT " + strings.Repeat("CAST ( ", 5) + "x" + strings.Repeat(" AS integer )", 5)},
		{DBMSPostgres, "SELECT CAST((SELECT x AS y FROM t AS a) AS integer)", "SELECT CAST ( ( SELECT x FROM t ) AS integer )"},
		{DBMSPostgres, "SELECT COALESCE(CAST(x AS int), y) AS z FROM t", "SELECT COALESCE ( CAST ( x AS int ), y ) FROM t"},
		{DBMSPostgres, "SELECT rank() OVER (ORDER BY CAST(x AS int)) AS r FROM t", "SELECT rank ( ) OVER ( ORDER BY CAST ( x AS int ) ) FROM t"},
		{DBMSPostgres, "SELECT XMLSERIALIZE(CONTENT x AS text) AS s FROM t", "SELECT XMLSERIALIZE ( CONTENT x AS text ) FROM t"},
		{DBMSPostgres, "(SELECT CAST(x AS integer) AS y FROM t)", "( SELECT CAST ( x AS integer ) FROM t )"},
		{DBMSPostgres, "WITH c AS MATERIALIZED (SELECT CAST(x AS int) AS v FROM t) SELECT * FROM c AS a", "WITH c AS MATERIALIZED ( SELECT CAST ( x AS int ) FROM t ) SELECT * FROM c"},
		{DBMSPostgres, "SELECT CAST(x AS int) FROM t; SELECT y AS z FROM u AS v", "SELECT CAST ( x AS int ) FROM t; SELECT y FROM u"},
		{DBMSPostgres, "SELECT CAST(x AS int)) AS y FROM t AS a", "SELECT CAST ( x AS int ) ) FROM t"},
		{DBMSPostgres, "SELECT x AS cast FROM t AS a", "SELECT x FROM t"},
		{DBMSPostgres, "SELECT x AS cast, (SELECT 1 AS y) FROM t", "SELECT x, ( SELECT 1 ) FROM t"},
		{DBMSMySQL, "SELECT CAST(x AS UNSIGNED INTEGER) FROM t", "SELECT CAST ( x AS UNSIGNED INTEGER ) FROM t"},
		{DBMSMySQL, "SELECT CAST(x AS CHAR(10) CHARACTER SET utf8mb4) FROM t", "SELECT CAST ( x AS CHAR ( 10 ) CHARACTER SET utf8mb4 ) FROM t"},
		{DBMSMySQL, "SELECT CAST(j->'$.a' AS UNSIGNED ARRAY) FROM t", "SELECT CAST ( j -> '$.a' AS UNSIGNED ARRAY ) FROM t"},
		{DBMSSQLServer, "SELECT TRY_CAST(x AS int) AS y FROM t", "SELECT TRY_CAST ( x AS int ) FROM t"},
		{DBMSSQLServer, "SELECT CAST(x AS [int]) FROM t", "SELECT CAST ( x AS int ) FROM t"},
		{DBMSSQLServer, "SELECT TRY_PARSE(x AS datetime2 USING 'en-US') FROM t", "SELECT TRY_PARSE ( x AS datetime2 USING 'en-US' ) FROM t"},
		{DBMSSQLServer, "SELECT PARSE(x AS int) FROM t", "SELECT PARSE ( x AS int ) FROM t"},
		{DBMSOracle, "SELECT CAST(x AS NUMBER) FROM dual", "SELECT CAST ( x AS NUMBER ) FROM dual"},
		{DBMSOracle, "SELECT CAST(MULTISET(SELECT a FROM t) AS my_tab) FROM dual", "SELECT CAST ( MULTISET ( SELECT a FROM t ) AS my_tab ) FROM dual"},
		{DBMSOracle, "SELECT TREAT(x AS my_type) FROM dual", "SELECT TREAT ( x AS my_type ) FROM dual"},
		{DBMSDB2, "SELECT XMLCAST(x AS INTEGER) FROM t", "SELECT XMLCAST ( x AS INTEGER ) FROM t"},
		{DBMSSnowflake, "SELECT TRY_CAST(x AS NUMBER) FROM t", "SELECT TRY_CAST ( x AS NUMBER ) FROM t"},
		{"", "SELECT SAFE_CAST(x AS INT64) FROM t", "SELECT SAFE_CAST ( x AS INT64 ) FROM t"},
		{"", "SELECT " + strings.Repeat("(", 70) + "CAST(x AS int)" + strings.Repeat(")", 70), "SELECT " + strings.Repeat("( ", 70) + "CAST ( x )" + strings.Repeat(" )", 70)},
	}
	normalizer := NewNormalizer(WithKeepSQLAlias(false))
	for _, test := range tests {
		t.Run(string(test.dbms)+" "+test.input, func(t *testing.T) {
			got, _, err := normalizer.Normalize(test.input, WithDBMS(test.dbms))
			assert.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}

func TestNormalizerCastASWithAliasRemovalOptions(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
		opts  []normalizerOption
	}{
		{
			name:  "remove space between parentheses",
			input: "SELECT CAST(x AS integer) AS y FROM t",
			want:  "SELECT CAST(x AS integer) FROM t",
			opts:  []normalizerOption{WithRemoveSpaceBetweenParentheses(true)},
		},
		{
			name:  "uppercase keywords",
			input: "select cast(x as integer) as y from t",
			want:  "SELECT cast ( x as integer ) FROM t",
			opts:  []normalizerOption{WithUppercaseKeywords(true)},
		},
		{
			name:  "keep alias",
			input: "SELECT CAST(x AS integer) AS y FROM t AS a",
			want:  "SELECT CAST ( x AS integer ) AS y FROM t AS a",
			opts:  []normalizerOption{WithKeepSQLAlias(true)},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			normalizer := NewNormalizer(append([]normalizerOption{WithKeepSQLAlias(false)}, test.opts...)...)
			got, _, err := normalizer.Normalize(test.input)
			assert.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}

func TestObfuscateAndNormalizeCastAS(t *testing.T) {
	obfuscator := NewObfuscator()
	normalizer := NewNormalizer(WithKeepSQLAlias(false))
	got, _, err := ObfuscateAndNormalize("SELECT CAST('42' AS integer) AS v FROM t AS a WHERE id IN (CAST(1 AS bigint), 2)", obfuscator, normalizer)
	assert.NoError(t, err)
	assert.Equal(t, "SELECT CAST ( ? AS integer ) FROM t WHERE id IN ( CAST ( ? AS bigint ), ? )", got)
}

func TestNormalizerOracleBindVariables(t *testing.T) {
	// This test is to ensure that Oracle bind variables with colons are normalized correctly
	// without adding unwanted spaces between the colon and the parameter name.
	// The key issue was that :"SYS_B_0" would be normalized to : "SYS_B_0" (with an extra space)
	tests := []struct {
		name              string
		input             string
		expected          string
		statementMetadata StatementMetadata
	}{
		{
			name:     "Oracle bind variable with quoted identifier",
			input:    `select foo from bar where foo = :"SYS_B_0";`,
			expected: `select foo from bar where foo = :SYS_B_0`,
			statementMetadata: StatementMetadata{
				Tables:     []string{"bar"},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       9,
			},
		},
		{
			name:     "Oracle bind variable with simple identifier (Oracle lexer)",
			input:    `select foo from bar where foo = :param1`,
			expected: `select foo from bar where foo = :param1`,
			statementMetadata: StatementMetadata{
				Tables:     []string{"bar"},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       9,
			},
		},
		{
			name:     "Multiple Oracle bind variables",
			input:    `select foo from bar where foo = :param1 and baz = :"SYS_B_1"`,
			expected: `select foo from bar where foo = :param1 and baz = :SYS_B_1`,
			statementMetadata: StatementMetadata{
				Tables:     []string{"bar"},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       9,
			},
		},
		{
			name:     "Oracle bind variable in INSERT",
			input:    `INSERT INTO users (name, age) VALUES (:"name_param", :age_param)`,
			expected: `INSERT INTO users ( name, age ) VALUES ( :name_param, :age_param )`,
			statementMetadata: StatementMetadata{
				Tables:     []string{"users"},
				Comments:   []string{},
				Commands:   []string{"INSERT"},
				Procedures: []string{},
				Size:       11,
			},
		},
		{
			name:     "Oracle bind variable in UPDATE",
			input:    `UPDATE users SET name = :"new_name", age = :new_age WHERE id = :user_id`,
			expected: `UPDATE users SET name = :new_name, age = :new_age WHERE id = :user_id`,
			statementMetadata: StatementMetadata{
				Tables:     []string{"users"},
				Comments:   []string{},
				Commands:   []string{"UPDATE"},
				Procedures: []string{},
				Size:       11,
			},
		},
		{
			name:     "Oracle bind variable with complex query",
			input:    `SELECT * FROM orders WHERE customer_id = :"CUST_ID" AND status IN (:status1, :status2)`,
			expected: `SELECT * FROM orders WHERE customer_id = :CUST_ID AND status IN ( :status1, :status2 )`,
			statementMetadata: StatementMetadata{
				Tables:     []string{"orders"},
				Comments:   []string{},
				Commands:   []string{"SELECT"},
				Procedures: []string{},
				Size:       12,
			},
		},
		{
			name:     "Oracle bind variable with JOIN",
			input:    `SELECT u.name, o.total FROM users u JOIN orders o ON u.id = o.user_id WHERE u.id = :"USER_ID"`,
			expected: `SELECT u.name, o.total FROM users u JOIN orders o ON u.id = o.user_id WHERE u.id = :USER_ID`,
			statementMetadata: StatementMetadata{
				Tables:     []string{"users", "orders"},
				Comments:   []string{},
				Commands:   []string{"SELECT", "JOIN"},
				Procedures: []string{},
				Size:       21,
			},
		},
	}

	normalizer := NewNormalizer(
		WithCollectComments(true),
		WithCollectCommands(true),
		WithCollectTables(true),
		WithKeepSQLAlias(false),
	)

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, statementMetadata, err := normalizer.Normalize(test.input)
			assert.NoError(t, err)
			assert.Equal(t, test.expected, got)
			assertStatementMetadataEqual(t, &test.statementMetadata, statementMetadata)
		})
	}
}

func TestNormalizerColonPrefixNegativeCases(t *testing.T) {
	// Negative test cases to ensure the colon fix doesn't break other colon usages
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "PostgreSQL type cast with colon-colon",
			input:    `SELECT timestamp '?' :: timestamp`,
			expected: `SELECT timestamp '?' :: timestamp`,
		},
		{
			name:     "PostgreSQL assignment with colon-equals",
			input:    `UPDATE metrics_metadata SET updated := ? WHERE id = ?`,
			expected: `UPDATE metrics_metadata SET updated := ? WHERE id = ?`,
		},
		{
			name:     "Colon in label",
			input:    `/* label:get_users */ SELECT * FROM users WHERE id = ?`,
			expected: `SELECT * FROM users WHERE id = ?`,
		},
		{
			name:     "Multiple bind variables mixed with other operators",
			input:    `SELECT * FROM t WHERE a = :p1 AND b IN (?, ?) OR c = :p2`,
			expected: `SELECT * FROM t WHERE a = :p1 AND b IN ( ? ) OR c = :p2`,
		},
		{
			name:     "Bind variable at different positions",
			input:    `INSERT INTO t VALUES (:a, :b, :c)`,
			expected: `INSERT INTO t VALUES ( :a, :b, :c )`,
		},
		{
			name:     "Named parameter followed by operator",
			input:    `SELECT * FROM users WHERE age > :min_age`,
			expected: `SELECT * FROM users WHERE age > :min_age`,
		},
	}

	normalizer := NewNormalizer(
		WithCollectComments(true),
		WithCollectCommands(true),
		WithCollectTables(true),
		WithKeepSQLAlias(false),
	)

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, _, err := normalizer.Normalize(test.input)
			assert.NoError(t, err)
			assert.Equal(t, test.expected, got, "Test case: %s", test.name)
		})
	}
}

func assertStatementMetadataEqual(t *testing.T, expected, actual *StatementMetadata) {
	assert.Equal(t, expected.Size, actual.Size)
	assert.Equal(t, expected.Tables, actual.Tables)
	assert.Equal(t, expected.Comments, actual.Comments)
	assert.Equal(t, expected.Commands, actual.Commands)
	assert.Equal(t, expected.Procedures, actual.Procedures)
}

// TestNormalizerDoesNotPinLargeBackingArrays verifies that the Normalize function
// returns strings that don't hold references to excessively large backing arrays.
func TestNormalizerDoesNotPinLargeBackingArrays(t *testing.T) {
	normalizer := NewNormalizer(
		WithCollectComments(true),
		WithCollectCommands(true),
		WithCollectTables(true),
		WithCollectProcedures(true),
	)

	RunBackingArrayTests(t, "Normalize", func(input string) (BackingArrayTestResult, error) {
		sql, metadata, err := normalizer.Normalize(input)
		return BackingArrayTestResult{SQL: sql, Metadata: metadata}, err
	})
}

func TestNormalizeMixedQuoteQualifiedIdentifier(t *testing.T) {
	t.Run("unquoted schema, quoted table", func(t *testing.T) {
		input := `SELECT * FROM example_schema."orders-dash"`
		normalizer := NewNormalizer(WithCollectTables(true))
		got, metadata, err := normalizer.Normalize(input, WithDBMS(DBMSPostgres))
		assert.NoError(t, err)
		assert.Equal(t, input, got)
		assert.Equal(t, []string{`example_schema."orders-dash"`}, metadata.Tables)
	})

	t.Run("quoted schema, unquoted table", func(t *testing.T) {
		input := `SELECT * FROM "example_schema".orders_underscore`
		normalizer := NewNormalizer(WithCollectTables(true))
		got, metadata, err := normalizer.Normalize(input, WithDBMS(DBMSPostgres))
		assert.NoError(t, err)
		assert.Equal(t, `SELECT * FROM example_schema.orders_underscore`, got)
		assert.Equal(t, []string{`example_schema.orders_underscore`}, metadata.Tables)
	})

	t.Run("quoted schema, quoted table", func(t *testing.T) {
		input := `SELECT * FROM "example_schema"."orders-hyphen"`
		normalizer := NewNormalizer(WithCollectTables(true))
		got, metadata, err := normalizer.Normalize(input, WithDBMS(DBMSPostgres))
		assert.NoError(t, err)
		assert.Equal(t, `SELECT * FROM example_schema.orders-hyphen`, got)
		assert.Equal(t, []string{`example_schema.orders-hyphen`}, metadata.Tables)
	})

	t.Run("truncated identifier", func(t *testing.T) {
		input := `SELECT * FROM schema."tbl`
		normalizer := NewNormalizer(WithCollectTables(true))
		got, metadata, err := normalizer.Normalize(input, WithDBMS(DBMSPostgres))
		assert.NoError(t, err)
		assert.Equal(t, input, got)
		assert.Equal(t, []string{`schema."tbl`}, metadata.Tables)
	})

	t.Run("truncated quoted component treats hyphen as an operator", func(t *testing.T) {
		input := `SELECT * FROM schema."t-x`
		normalizer := NewNormalizer(WithCollectTables(true))
		got, metadata, err := normalizer.Normalize(input, WithDBMS(DBMSPostgres))
		assert.NoError(t, err)
		assert.Equal(t, `SELECT * FROM schema."t - x`, got)
		assert.Equal(t, []string{`schema."t`}, metadata.Tables)
	})

	t.Run("multi part mixed quote identifier", func(t *testing.T) {
		input := `SELECT * FROM a."b".c."d-e"`
		normalizer := NewNormalizer(WithCollectTables(true))
		got, metadata, err := normalizer.Normalize(input, WithDBMS(DBMSPostgres))
		assert.NoError(t, err)
		assert.Equal(t, `SELECT * FROM a."b".c."d-e"`, got)
		assert.Equal(t, []string{`a."b".c."d-e"`}, metadata.Tables)
	})
}

func TestNormalizerPlaceholderGroupingAndDollarFuncDBMS(t *testing.T) {
	obf := NewObfuscator()
	norm := NewNormalizer(WithKeepSQLAlias(false))

	cases := []struct {
		name string
		sql  string
		want string
	}{
		{
			name: "leading paren with mixed IN list",
			sql:  `(SELECT * FROM t WHERE id IN (1, a)) UNION (SELECT * FROM t)`,
			want: `( SELECT * FROM t WHERE id IN ( ?, a ) ) UNION ( SELECT * FROM t )`,
		},
		{
			name: "leading non-command paren with mixed list",
			sql:  `(1, a) SELECT * FROM t`,
			want: `SELECT * FROM t`,
		},
		{
			name: "placeholder after non-placeholder argument",
			sql:  `SELECT COALESCE(1, a, 2, 3)`,
			want: `SELECT COALESCE ( ?, a, ?, ? )`,
		},
		{
			name: "placeholder followed by binary expression",
			sql:  `SELECT f(1, 2 + 3)`,
			want: `SELECT f ( ?, ? + ? )`,
		},
		{
			name: "aliased placeholders inside parens",
			sql:  `SELECT (1 AS a, 2 AS b)`,
			want: `SELECT ( ?, ? )`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _, err := ObfuscateAndNormalize(tc.sql, obf, norm)
			assert.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}

	t.Run("dollar quoted func propagates DBMS options", func(t *testing.T) {
		got, _, err := norm.Normalize("SELECT $func$SELECT * FROM `db` . `tbl` WHERE id = 1$func$", WithDBMS(DBMSMySQL))
		assert.NoError(t, err)
		assert.Equal(t, "SELECT $func$SELECT * FROM db.tbl WHERE id = 1$func$", got)

		gotPG, _, err := norm.Normalize(`SELECT $func$SELECT * FROM t WHERE x LIKE '%a%' ESCAPE '\' /*cmt*/ AND y = 'v'$func$`, WithDBMS(DBMSPostgres))
		assert.NoError(t, err)
		assert.Equal(t, `SELECT $func$SELECT * FROM t WHERE x LIKE '%a%' ESCAPE '\' AND y = 'v'$func$`, gotPG)
	})
}

func TestDatadogUSMSizeImpliesNonEmptyTables(t *testing.T) {
	usmNorm := NewNormalizer(WithCollectTables(true))
	samples := []string{
		`SELECT * FROM users WHERE id = 1`,
		`SELECT 1`,
		`WITH c AS (SELECT 1) SELECT * FROM c`,
		`INSERT INTO orders VALUES (1, 'a')`,
		`UPDATE accounts SET bal = 0 WHERE id = 1`,
		`DELETE FROM sessions WHERE expired = TRUE`,
		`SELECT * FROM "public"."users" JOIN orders ON users.id = orders.uid`,
		`/* comment */ SELECT * FROM ""`,
	}
	for _, q := range samples {
		for k := 1; k <= len(q); k++ {
			prefix := q[:k]
			_, meta, err := usmNorm.Normalize(prefix, WithDBMS(DBMSPostgres))
			if err != nil {
				continue
			}
			if meta.Size > 0 && len(meta.Tables) == 0 {
				t.Errorf("Size=%d > 0 but Tables is empty on %q", meta.Size, prefix)
			}
			if meta.Size == 0 && len(meta.Tables) > 0 {
				t.Errorf("Size=0 but Tables=%q on %q", meta.Tables, prefix)
			}
		}
	}
}
