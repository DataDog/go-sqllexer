package sqllexer

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestObfuscator(t *testing.T) {
	tests := []struct {
		input                      string
		expected                   string
		replaceDigits              bool
		replacePositionalParameter bool
		replaceBoolean             bool
		replaceNull                bool
		dollarQuotedFunc           bool
		keepJsonPath               bool
		replaceBindParameter       bool
		dbms                       DBMSType
	}{
		{
			input:         "SELECT * FROM users where id = 1",
			expected:      "SELECT * FROM users where id = ?",
			replaceDigits: true,
		},
		{
			input:         "SELECT * FROM users where id = 0x124af",
			expected:      "SELECT * FROM users where id = ?",
			replaceDigits: true,
		},
		{
			input:         "SELECT * FROM users where id = 0617",
			expected:      "SELECT * FROM users where id = ?",
			replaceDigits: true,
		},
		{
			input:    "SELECT * FROM users where flags = 0b10110 or flags = 0B1",
			expected: "SELECT * FROM users where flags = ? or flags = ?",
			dbms:     DBMSMySQL,
		},
		{
			input:    "SELECT * FROM files where flags = 0b1010 and mode = 0o755",
			expected: "SELECT * FROM files where flags = ? and mode = ?",
			dbms:     DBMSPostgres,
		},
		{
			input:    "SELECT * FROM t where a = -0b1010 or a = +0o17 or a = -0x1F",
			expected: "SELECT * FROM t where a = ? or a = ? or a = ?",
		},
		{
			input:    "SELECT * FROM t where a = 0b1010_1010 or a = 0o7_55 or a = 0xFF_FF or a = 1_000.50",
			expected: "SELECT * FROM t where a = ? or a = ? or a = ? or a = ?",
			dbms:     DBMSPostgres,
		},
		{
			input:    "SELECT * FROM t where a = 0b_1010 or a = 0o_755 or a = 0x_FF",
			expected: "SELECT * FROM t where a = ? or a = ? or a = ?",
			dbms:     DBMSPostgres,
		},
		{
			input:         "SELECT * FROM users where id = '12'",
			expected:      "SELECT * FROM users where id = ?",
			replaceDigits: true,
		},
		{
			input:         "SELECT * FROM users where id = 'j\\'s'",
			expected:      "SELECT * FROM users where id = ?",
			replaceDigits: false,
		},
		{
			// SQL Server does not treat backslash as a string escape, so
			// ESCAPE N'\' is a complete literal (a single backslash).
			input:    `DECLARE @p1 NVARCHAR(50)=N'%foo%', @p2 NVARCHAR(50)=N'%bar%'; SELECT col FROM tbl WHERE col LIKE @p1 ESCAPE N'\' AND col LIKE @p2 ESCAPE N'\';`,
			expected: `DECLARE @p1 NVARCHAR(?)=N?, @p2 NVARCHAR(?)=N?; SELECT col FROM tbl WHERE col LIKE @p1 ESCAPE N? AND col LIKE @p2 ESCAPE N?;`,
			dbms:     DBMSSQLServer,
		},
		{
			// Oracle does not treat backslash as a string escape either.
			input:    `SELECT col FROM tbl WHERE col LIKE '%foo\_%' ESCAPE '\' AND col LIKE '%bar\_%' ESCAPE '\' AND flag = 'x'`,
			expected: `SELECT col FROM tbl WHERE col LIKE ? ESCAPE ? AND col LIKE ? ESCAPE ? AND flag = ?`,
			dbms:     DBMSOracle,
		},
		{
			// PostgreSQL standard strings: \ is literal, '' is one escaped quote.
			// https://github.com/DataDog/go-sqllexer/issues/63
			input:    `INSERT INTO restaurants VALUES ('Bob\''s Burgers');`,
			expected: `INSERT INTO restaurants VALUES (?);`,
			dbms:     DBMSPostgres,
		},
		{
			input:    `INSERT INTO restaurants VALUES ('Bob''s Burgers');`,
			expected: `INSERT INTO restaurants VALUES (?);`,
			dbms:     DBMSPostgres,
		},
		{
			input:    `SELECT E'Bob\'s Burgers', e'Bob''s'`,
			expected: `SELECT E?, e?`,
			dbms:     DBMSPostgres,
		},
		{
			// MySQL genuinely uses backslash as a string escape
			input:    `SELECT col FROM tbl WHERE col LIKE '%foo%' ESCAPE '\' AND flag = 1`,
			expected: `SELECT col FROM tbl WHERE col LIKE ? ESCAPE ?`,
			dbms:     DBMSMySQL,
		},
		{
			// Snowflake also supports backslash escape sequences
			input:    `SELECT col FROM tbl WHERE col LIKE '%foo%' ESCAPE '\' AND flag = 1`,
			expected: `SELECT col FROM tbl WHERE col LIKE ? ESCAPE ?`,
			dbms:     DBMSSnowflake,
		},
		{
			input:         "SELECT * FROM \"users table\" where id = 1",
			expected:      "SELECT * FROM \"users table\" where id = ?",
			replaceDigits: true,
		},
		{
			input:         "SELECT * FROM users1 where id = ?",
			expected:      "SELECT * FROM users1 where id = ?",
			replaceDigits: false,
		},
		{
			input:         "SELECT * FROM users1 where id = ?",
			expected:      "SELECT * FROM users? where id = ?",
			replaceDigits: true,
		},
		{
			input:          "SELECT * FROM users where id is NULL and is_active = TRUE and is_admin = FALSE",
			expected:       "SELECT * FROM users where id is NULL and is_active = TRUE and is_admin = FALSE",
			replaceBoolean: false,
			replaceNull:    false,
		},
		{
			input:          "SELECT * FROM users where id is NULL and is_active = TRUE and is_admin = FALSE",
			expected:       "SELECT * FROM users where id is NULL and is_active = ? and is_admin = ?",
			replaceBoolean: true,
			replaceNull:    false,
		},
		{
			input:          "SELECT * FROM users where id is NULL and is_active = TRUE and is_admin = FALSE",
			expected:       "SELECT * FROM users where id is ? and is_active = TRUE and is_admin = FALSE",
			replaceBoolean: false,
			replaceNull:    true,
		},
		{
			input:          "SELECT * FROM users where id is NULL and is_active = TRUE and is_admin = FALSE",
			expected:       "SELECT * FROM users where id is ? and is_active = ? and is_admin = ?",
			replaceBoolean: true,
			replaceNull:    true,
		},
		{
			input:         "SELECT * FROM users where id = 1 -- this is a comment",
			expected:      "SELECT * FROM users where id = ? -- this is a comment",
			replaceDigits: true,
		},
		{
			input: `/* this is a comment
			with multiple lines
			*/
			SELECT * FROM users where id = 1`,
			expected: `/* this is a comment
			with multiple lines
			*/
			SELECT * FROM users where id = ?`,
			replaceDigits: true,
		},
		{
			input: `
			SELECT * FROM users where id = 1
			/* this is a comment
			with multiple lines */
			`,
			expected: `SELECT * FROM users where id = ?
			/* this is a comment
			with multiple lines */`,
		},
		{
			input:    "SELECT * FROM users where id = 'Joh",
			expected: "SELECT * FROM users where id = ?",
		},
		{
			input:            "SELECT $func$INSERT INTO table VALUES ('a', 1, 2)$func$ FROM users where id = 1",
			expected:         "SELECT ? FROM users where id = ?",
			dollarQuotedFunc: false,
		},
		{
			input:            "SELECT $func$INSERT INTO table VALUES ('a', 1, 2)$func$ FROM users where id = 1",
			expected:         "SELECT $func$INSERT INTO table VALUES (?, ?, ?)$func$ FROM users where id = ?",
			dollarQuotedFunc: true,
		},
		{
			input:    "SELECT * FROM users where id = $tag$test$tag$",
			expected: "SELECT * FROM users where id = ?",
		},
		{
			input:    "SELECT * FROM users where id = $é$test$é$ and a = 1",
			expected: "SELECT * FROM users where id = ? and a = ?",
		},
		{
			input:    "SELECT * FROM users where id = $$test",
			expected: "SELECT * FROM users where id = ?",
		},
		{
			input:    "SELECT * FROM users where id = $tag$test",
			expected: "SELECT * FROM users where id = ?",
		},
		{
			input:    "SELECT * FROM users where id = $$test$$",
			expected: "SELECT * FROM users where id = ?",
		},
		{
			input:    "SELECT * FROM users where id = $user_id and password = 'hunter2'",
			expected: "SELECT * FROM users where id = $user_id and password = ?",
			dbms:     DBMSSnowflake,
		},
		{
			input:    "SELECT $name FROM users where password = 'hunter2'",
			expected: "SELECT $name FROM users where password = ?",
			dbms:     DBMSMySQL,
		},
		{
			input:    "SELECT $a, 'hunter2', $b FROM users",
			expected: "SELECT $a, ?, $b FROM users",
		},
		{
			input:    "SELECT $ 'hunter2' FROM users",
			expected: "SELECT $ ? FROM users",
		},
		{
			input:    "SELECT 1.2, 1.2e3, 1.2e-3, 1.2E3, 1.2E-3 FROM users where id = 1",
			expected: "SELECT ?, ?, ?, ?, ? FROM users where id = ?",
		},
		{
			input:    `SELECT * FROM "世界" where name = '🌊'`,
			expected: `SELECT * FROM "世界" where name = ?`,
		},
		{
			input:    "SELECT * FROM users where id in (SELECT id FROM users where id in (1, 2, 3))",
			expected: "SELECT * FROM users where id in (SELECT id FROM users where id in (?, ?, ?))",
		},
		{
			input:    "CREATE TRIGGER dogwatcher SELECT ON w1 BEFORE (UPDATE d1 SET (c1, c2, c3) = (c1 + 1, c2 + 1, c3 + 1))",
			expected: "CREATE TRIGGER dogwatcher SELECT ON w1 BEFORE (UPDATE d1 SET (c1, c2, c3) = (c1 + ?, c2 + ?, c3 + ?))",
		},
		{
			input: `
			-- Testing explicit table SQL expression
			WITH T1 AS (SELECT PNO , PNAME , COLOR , WEIGHT , CITY FROM P WHERE  CITY = 'London'),
			T2 AS (SELECT PNO, PNAME, COLOR, WEIGHT, CITY, 2 * WEIGHT AS NEW_WEIGHT, 'Oslo' AS NEW_CITY FROM T1),
			T3 AS ( SELECT PNO , PNAME, COLOR, NEW_WEIGHT AS WEIGHT, NEW_CITY AS CITY FROM T2),
			T4 AS ( TABLE P EXCEPT CORRESPONDING TABLE T1)
			TABLE T4 UNION CORRESPONDING TABLE T3`,
			expected: `-- Testing explicit table SQL expression
			WITH T1 AS (SELECT PNO , PNAME , COLOR , WEIGHT , CITY FROM P WHERE  CITY = ?),
			T2 AS (SELECT PNO, PNAME, COLOR, WEIGHT, CITY, ? * WEIGHT AS NEW_WEIGHT, ? AS NEW_CITY FROM T1),
			T3 AS ( SELECT PNO , PNAME, COLOR, NEW_WEIGHT AS WEIGHT, NEW_CITY AS CITY FROM T2),
			T4 AS ( TABLE P EXCEPT CORRESPONDING TABLE T1)
			TABLE T4 UNION CORRESPONDING TABLE T3`,
			replaceDigits: false,
		},
		{
			input: `
			-- Testing explicit table SQL expression
			WITH T1 AS (SELECT PNO , PNAME , COLOR , WEIGHT , CITY FROM P WHERE  CITY = 'London'),
			T2 AS (SELECT PNO, PNAME, COLOR, WEIGHT, CITY, 2 * WEIGHT AS NEW_WEIGHT, 'Oslo' AS NEW_CITY FROM T1),
			T3 AS ( SELECT PNO , PNAME, COLOR, NEW_WEIGHT AS WEIGHT, NEW_CITY AS CITY FROM T2),
			T4 AS ( TABLE P EXCEPT CORRESPONDING TABLE T1)
			TABLE T4 UNION CORRESPONDING TABLE T3`,
			expected: `-- Testing explicit table SQL expression
			WITH T? AS (SELECT PNO , PNAME , COLOR , WEIGHT , CITY FROM P WHERE  CITY = ?),
			T? AS (SELECT PNO, PNAME, COLOR, WEIGHT, CITY, ? * WEIGHT AS NEW_WEIGHT, ? AS NEW_CITY FROM T?),
			T? AS ( SELECT PNO , PNAME, COLOR, NEW_WEIGHT AS WEIGHT, NEW_CITY AS CITY FROM T?),
			T? AS ( TABLE P EXCEPT CORRESPONDING TABLE T?)
			TABLE T? UNION CORRESPONDING TABLE T?`,
			replaceDigits: true,
		},
		{
			input:         "SELECT * FROM users123 where id = 1",
			expected:      "SELECT * FROM users? where id = ?",
			replaceDigits: true,
		},
		{
			input:         "SELECT * FROM users123ab where id12 = 1",
			expected:      "SELECT * FROM users?ab where id? = ?",
			replaceDigits: true,
		},
		{
			input:         "SELECT * FROM users where id in (1, '2', 3, 1.5, '12')",
			expected:      "SELECT * FROM users where id in (?, ?, ?, ?, ?)",
			replaceDigits: true,
		},
		{
			input:         "SELECT * FROM users where id is NULL and is_active = TRUE and is_admin = FALSE",
			expected:      "SELECT * FROM users where id is NULL and is_active = TRUE and is_admin = FALSE",
			replaceDigits: true,
		},
		{
			input:         `SELECT nspname FROM pg_class where nspname !~ '.*toIgnore.*'`,
			expected:      `SELECT nspname FROM pg_class where nspname !~ ?`,
			replaceDigits: true,
		},
		{
			input:         `SELECT nspname FROM pg_class where nspname !~* '.*toIgnoreInsensitive.*'`,
			expected:      `SELECT nspname FROM pg_class where nspname !~* ?`,
			replaceDigits: true,
		},
		{
			input:         `SELECT nspname FROM pg_class where nspname ~ '.*matching.*'`,
			expected:      `SELECT nspname FROM pg_class where nspname ~ ?`,
			replaceDigits: true,
		},
		{
			input:         `SELECT nspname FROM pg_class where nspname ~* '.*matchingInsensitive.*'`,
			expected:      `SELECT nspname FROM pg_class where nspname ~* ?`,
			replaceDigits: true,
		},
		{
			input:         `SELECT * FROM dbo.Items WHERE id = 1 or /*!obfuscation*/ 1 = 1`,
			expected:      `SELECT * FROM dbo.Items WHERE id = ? or /*!obfuscation*/ ? = ?`,
			replaceDigits: true,
		},
		{
			input:         `SELECT * FROM Items WHERE id = -1 OR id = +01 OR id = -108 OR id = -.018 OR id = -.08 OR id = -908129 OR id = 1e2 OR id = 1e-1`,
			expected:      `SELECT * FROM Items WHERE id = ? OR id = ? OR id = ? OR id = ? OR id = ? OR id = ? OR id = ? OR id = ?`,
			replaceDigits: true,
		},
		{
			input:         "USING $1 SELECT",
			expected:      `USING $1 SELECT`,
			replaceDigits: true,
		},
		{
			input:         "USING - SELECT",
			expected:      `USING - SELECT`,
			replaceDigits: true,
		},
		{
			input:                      "SELECT * FROM users where id = $1",
			expected:                   `SELECT * FROM users where id = $1`,
			replacePositionalParameter: false,
		},
		{
			input:                      "SELECT * FROM users where id = $1",
			expected:                   `SELECT * FROM users where id = ?`,
			replacePositionalParameter: true,
		},
		{
			input:    `SELECT * FROM "public"."users" where id = 2`,
			expected: `SELECT * FROM "public"."users" where id = ?`,
		},
		{
			input:    "SELECT * FROM \"世界\" where id = '🌊'",
			expected: "SELECT * FROM \"世界\" where id = ?",
		},
		{
			input:    "SELECT '🥒'",
			expected: "SELECT ?",
		},
		{
			// postgres json array
			input:    `SELECT * FROM users where id = '{"a": 1, "b": 2}'`,
			expected: `SELECT * FROM users where id = ?`,
		},
		{
			// postgres json
			input:    `SELECT * FROM users where id = '{"a": 1, "b": 2}'::jsonb`,
			expected: `SELECT * FROM users where id = ?::jsonb`,
		},
		{
			// postgres json <@ operator
			input:    `SELECT * FROM users where '{"a": 1, "b": 2}'::jsonb <@ '{"a": 1, "b": 2}'::jsonb`,
			expected: `SELECT * FROM users where ?::jsonb <@ ?::jsonb`,
		},
		{
			// postgres json @> operator
			input:    `SELECT * FROM users where '{"a": 1, "b": 2}'::jsonb @> '{"a": 1, "b": 2}'::jsonb`,
			expected: `SELECT * FROM users where ?::jsonb @> ?::jsonb`,
		},
		{
			// postgres -> operator
			input:    `SELECT * FROM users where '{"a": 1, "b": 2}'::jsonb -> 'a'`,
			expected: `SELECT * FROM users where ?::jsonb -> ?`,
		},
		{
			// postgres ->> operator
			input:    `SELECT * FROM users where '{"a": 1, "b": 2}'::jsonb ->> 'a'`,
			expected: `SELECT * FROM users where ?::jsonb ->> ?`,
		},
		{
			// postgres #> operator
			input:    `SELECT * FROM users where '{"a": 1, "b": 2}'::jsonb #> '{a}'`,
			expected: `SELECT * FROM users where ?::jsonb #> ?`,
		},
		{
			// postgres #>> operator
			input:    `SELECT * FROM users where '{"a": 1, "b": 2}'::jsonb #>> '{a}'`,
			expected: `SELECT * FROM users where ?::jsonb #>> ?`,
		},
		{
			// postgres ? operator
			input:    `SELECT * FROM users where '{"a": 1, "b": 2}'::jsonb ? 'a'`,
			expected: `SELECT * FROM users where ?::jsonb ? ?`,
		},
		{
			// postgres ?| operator
			input:    `SELECT * FROM users where '{"a": 1, "b": 2}'::jsonb ?| '{a}'`,
			expected: `SELECT * FROM users where ?::jsonb ?| ?`,
		},
		{
			// postgres ?& operator
			input:    `SELECT * FROM users where '{"a": 1, "b": 2}'::jsonb ?& '{a}'`,
			expected: `SELECT * FROM users where ?::jsonb ?& ?`,
		},
		{
			// postgres json delete operator
			input:    `SELECT * FROM users where '{"a": 1, "b": 2}'::jsonb - 'a'`,
			expected: `SELECT * FROM users where ?::jsonb - ?`,
		},
		{
			input: `
			-- Testing explicit table SQL expression
			DECLARE @TableName NVARCHAR(50) = 'MyTableName'
			DECLARE @Query NVARCHAR(1000)
			/* Build the SQL string */

			SET @Query = 'SELECT * FROM ' + @TableName
			EXEC sp_executesql @Query
			`,
			expected: `-- Testing explicit table SQL expression
			DECLARE @TableName NVARCHAR(?) = ?
			DECLARE @Query NVARCHAR(?)
			/* Build the SQL string */

			SET @Query = ? + @TableName
			EXEC sp_executesql @Query`,
		},
		{
			input: `
			MERGE INTO Employees AS target
			USING EmployeeUpdates AS source
			ON (target.EmployeeID = source.EmployeeID)
			WHEN MATCHED THEN
				UPDATE SET
					target.Name = source.Name,
					target.Age = source.Age,
					target.Salary = source.Salary
			WHEN NOT MATCHED BY TARGET THEN
				INSERT (EmployeeID, Name, Age, Salary)
				VALUES (source.EmployeeID, source.Name, source.Age, source.Salary)
			WHEN NOT MATCHED BY SOURCE THEN
				DELETE
			OUTPUT $action, inserted.*, deleted.*;
			`,
			expected: `MERGE INTO Employees AS target
			USING EmployeeUpdates AS source
			ON (target.EmployeeID = source.EmployeeID)
			WHEN MATCHED THEN
				UPDATE SET
					target.Name = source.Name,
					target.Age = source.Age,
					target.Salary = source.Salary
			WHEN NOT MATCHED BY TARGET THEN
				INSERT (EmployeeID, Name, Age, Salary)
				VALUES (source.EmployeeID, source.Name, source.Age, source.Salary)
			WHEN NOT MATCHED BY SOURCE THEN
				DELETE
			OUTPUT $action, inserted.*, deleted.*;`,
			dbms: DBMSSQLServer,
		},
		{
			input:    "SELECT TRUNC(SYSDATE@!) from dual",
			expected: "SELECT TRUNC(SYSDATE@!) from dual",
			dbms:     DBMSOracle,
		},
		{
			input: `
			select sql_fulltext from v$sql where force_matching_signature = 1033183797897134935
			GROUP BY c.name, force_matching_signature, plan_hash_value
			HAVING MAX(last_active_time) > sysdate - :seconds/24/60/60
			FETCH FIRST :limit ROWS ONLY`,
			expected: `select sql_fulltext from v$sql where force_matching_signature = ?
			GROUP BY c.name, force_matching_signature, plan_hash_value
			HAVING MAX(last_active_time) > sysdate - :seconds/?/?/?
			FETCH FIRST :limit ROWS ONLY`,
			dbms: DBMSOracle,
		},
		{
			input:    "SELECT TABLESPACE_NAME, USED_SPACE, TABLESPACE_SIZE, USED_PERCENT FROM SYS.DBA_TABLESPACE_USAGE_METRICS K WHERE USED_PERCENT > 85",
			expected: `SELECT TABLESPACE_NAME, USED_SPACE, TABLESPACE_SIZE, USED_PERCENT FROM SYS.DBA_TABLESPACE_USAGE_METRICS K WHERE USED_PERCENT > ?`,
			dbms:     DBMSOracle,
		},
		{
			input:    "SELECT dbms_lob.substr(sql_fulltext, 4000, 1) sql_fulltext FROM sys.dd_session",
			expected: `SELECT dbms_lob.substr(sql_fulltext, ?, ?) sql_fulltext FROM sys.dd_session`,
			dbms:     DBMSOracle,
		},
		{
			input:    "begin execute immediate 'alter session set sql_trace=true'; end;",
			expected: "begin execute immediate ?; end;",
			dbms:     DBMSOracle,
		},
		{
			input:    "SELECT * FROM users WHERE note = q'[it's a secret]' OR name = nq'{O'Brien}'",
			expected: "SELECT * FROM users WHERE note = ? OR name = ?",
			dbms:     DBMSOracle,
		},
		{
			input:    "SELECT * FROM #users where id = @id and name = @1",
			expected: "SELECT * FROM #users where id = @id and name = @1",
			dbms:     DBMSSQLServer,
		},
		{
			input: `SELECT @@OPTIONS AS OriginalOptionsValue;
			SET CONCAT_NULL_YIELDS_NULL OFF;
			SELECT 'abc' + NULL AS ResultWhen_OFF, @@OPTIONS AS OptionsValueWhen_OFF;
			SET CONCAT_NULL_YIELDS_NULL ON;
			SELECT 'abc' + NULL AS ResultWhen_ON, @@OPTIONS AS OptionsValueWhen_ON;`,
			expected: `SELECT @@OPTIONS AS OriginalOptionsValue;
			SET CONCAT_NULL_YIELDS_NULL OFF;
			SELECT ? + NULL AS ResultWhen_OFF, @@OPTIONS AS OptionsValueWhen_OFF;
			SET CONCAT_NULL_YIELDS_NULL ON;
			SELECT ? + NULL AS ResultWhen_ON, @@OPTIONS AS OptionsValueWhen_ON;`,
			dbms: DBMSSQLServer,
		},
		{
			input:    "SELECT * FROM users where id = :id and name = :1",
			expected: "SELECT * FROM users where id = :id and name = :1",
			dbms:     DBMSOracle,
		},
		{
			input: `
			WITH SILENCES AS (
				SELECT LOWER(BASE_TABLE_NAME), CREATED_DT, SILENCE_UNTIL_DT, REASON
					,ROW_NUMBER() OVER (PARTITION BY LOWER(BASE_TABLE_NAME) ORDER BY CREATED_DT DESC) AS ROW_NUMBER
				FROM REPORTING.GENERAL.SOME_TABLE
				WHERE CONTAINS('us1', LOWER(DATACENTER_LABEL))
			  )
			  SELECT * FROM SILENCES WHERE ROW_NUMBER = 1;`,
			expected: `WITH SILENCES AS (
				SELECT LOWER(BASE_TABLE_NAME), CREATED_DT, SILENCE_UNTIL_DT, REASON
					,ROW_NUMBER() OVER (PARTITION BY LOWER(BASE_TABLE_NAME) ORDER BY CREATED_DT DESC) AS ROW_NUMBER
				FROM REPORTING.GENERAL.SOME_TABLE
				WHERE CONTAINS(?, LOWER(DATACENTER_LABEL))
			  )
			  SELECT * FROM SILENCES WHERE ROW_NUMBER = ?;`,
			dbms: DBMSSnowflake,
		},
		{
			input:    `USE WAREHOUSE "SOME_WAREHOUSE";`,
			expected: `USE WAREHOUSE "SOME_WAREHOUSE";`, // double quoted identifier are not replaced
			dbms:     DBMSSnowflake,
		},
		{
			input: `SELECT 1 FROM REPORTING.GENERAL.SOME_RANDOM_TABLE
			WHERE BASE_TABLE_NAME='xxx_ttt_zzz_v1'
			AND DATACENTER_LABEL='us3'
			AND CENSUS_ELEMENT_ID='bef52c3f-788f-4fb3-b116-a05a1c4a9792';`,
			expected: `SELECT ? FROM REPORTING.GENERAL.SOME_RANDOM_TABLE
			WHERE BASE_TABLE_NAME=?
			AND DATACENTER_LABEL=?
			AND CENSUS_ELEMENT_ID=?;`,
			dbms: DBMSSnowflake,
		},
		{
			input: `COPY INTO  REPORTING.GENERAL.MY_TABLE
			(FEATURE,DESCRIPTION,COVERAGE,DATE_PARTITION)
			FROM (SELECT $1,$2,$3,TO_TIMESTAMP('2023-12-14 00:00:00') FROM @REPORTING.GENERAL.SOME_DESCRIPTIONS/external_data/2023/12/14/)
			file_format=(type=CSV SKIP_HEADER=1 FIELD_OPTIONALLY_ENCLOSED_BY='\"' ESCAPE_UNENCLOSED_FIELD='\\' FIELD_DELIMITER=',' )
			;`,
			expected: `COPY INTO  REPORTING.GENERAL.MY_TABLE
			(FEATURE,DESCRIPTION,COVERAGE,DATE_PARTITION)
			FROM (SELECT $1,$2,$3,TO_TIMESTAMP(?) FROM @REPORTING.GENERAL.SOME_DESCRIPTIONS/external_data/2023/12/14/)
			file_format=(type=CSV SKIP_HEADER=? FIELD_OPTIONALLY_ENCLOSED_BY=? ESCAPE_UNENCLOSED_FIELD=? FIELD_DELIMITER=? )
			;`,
			dbms: DBMSSnowflake,
		},
		{
			input: `SELECT EXISTS(
				SELECT * FROM REPORTING.INFORMATION_SCHEMA.TABLES
				WHERE table_schema='XXX_YYY'
				AND table_name='ABC'
				AND table_type='EXTERNAL TABLE'
			);`,
			expected: `SELECT EXISTS(
				SELECT * FROM REPORTING.INFORMATION_SCHEMA.TABLES
				WHERE table_schema=?
				AND table_name=?
				AND table_type=?
			);`,
			dbms: DBMSSnowflake,
		},
		{
			input:    `ALTER EXTERNAL TABLE REPORTING.TEST.MY_TABLE REFRESH '2024_01_15';`,
			expected: `ALTER EXTERNAL TABLE REPORTING.TEST.MY_TABLE REFRESH ?;`,
			dbms:     DBMSSnowflake,
		},
		{
			input:        `SELECT * FROM users where '{"a": 1, "b": 2}'::jsonb <@ '{"a": 1, "b": 2}'::jsonb`,
			expected:     `SELECT * FROM users where ?::jsonb <@ '{"a": 1, "b": 2}'::jsonb`,
			keepJsonPath: true,
		},
		{
			input:        `SELECT * FROM users where '{"a": 1, "b": 2}'::jsonb @> '{"a": 1, "b": 2}'::jsonb`,
			expected:     `SELECT * FROM users where ?::jsonb @> '{"a": 1, "b": 2}'::jsonb`,
			keepJsonPath: true,
		},
		{
			input:        `SELECT * FROM users where '{"a": 1, "b": 2}'::jsonb -> 'a'`,
			expected:     `SELECT * FROM users where ?::jsonb -> 'a'`,
			keepJsonPath: true,
		},
		{
			input:        `SELECT * FROM users where '{"a": 1, "b": 2}'::jsonb ->> 'a'`,
			expected:     `SELECT * FROM users where ?::jsonb ->> 'a'`,
			keepJsonPath: true,
		},
		{
			input:        `SELECT * FROM users where '{"a": 1, "b": 2}'::jsonb #> '{a}'`,
			expected:     `SELECT * FROM users where ?::jsonb #> '{a}'`,
			keepJsonPath: true,
		},
		{
			// postgres #>> operator
			input:        `SELECT * FROM users where '{"a": 1, "b": 2}'::jsonb #>> '{a}'`,
			expected:     `SELECT * FROM users where ?::jsonb #>> '{a}'`,
			keepJsonPath: true,
		},
		{
			input:        `SELECT * FROM users where '{"a": 1, "b": 2}'::jsonb ?| '{a}'`,
			expected:     `SELECT * FROM users where ?::jsonb ?| '{a}'`,
			keepJsonPath: true,
		},
		{
			input:        `SELECT * FROM users where '{"a": 1, "b": 2}'::jsonb ?& '{a}'`,
			expected:     `SELECT * FROM users where ?::jsonb ?& '{a}'`,
			keepJsonPath: true,
		},
		{
			input:        `SELECT * FROM users where data::jsonb ->> 1`,
			expected:     `SELECT * FROM users where data::jsonb ->> 1`,
			keepJsonPath: true,
		},
		{
			input:                `SELECT * FROM users where id = @_My_id`,
			expected:             `SELECT * FROM users where id = @_My_id`,
			replaceBindParameter: false,
		},
		{
			input:                `SELECT * FROM users where id = @_My_id`,
			expected:             `SELECT * FROM users where id = ?`,
			replaceBindParameter: true,
		},
		{
			// pg_stat_activity captures the raw SQL with `epoch` as an unquoted
			// identifier. Obfuscate it so the signature converges with the
			// pg_stat_statements form `EXTRACT($1 FROM ...)`.
			input:    `SELECT EXTRACT(epoch FROM created_at) FROM events`,
			expected: `SELECT EXTRACT(? FROM created_at) FROM events`,
		},
		{
			input:    `SELECT EXTRACT(YEAR FROM a), EXTRACT(MoNtH FROM b) FROM t`,
			expected: `SELECT EXTRACT(? FROM a), EXTRACT(? FROM b) FROM t`,
		},
		{
			input:                      `SELECT EXTRACT($1 FROM created_at) FROM events`,
			expected:                   `SELECT EXTRACT(? FROM created_at) FROM events`,
			replacePositionalParameter: true,
		},
		{
			// `epoch` outside an EXTRACT(...) call is just an identifier and
			// must not be replaced.
			input:    `SELECT epoch FROM events WHERE epoch > 0`,
			expected: `SELECT epoch FROM events WHERE epoch > ?`,
		},
		{
			// Unknown EXTRACT field (not in the recognized set) is left alone
			// so we don't accidentally rewrite user identifiers.
			input:    `SELECT EXTRACT(custom_field FROM created_at) FROM events`,
			expected: `SELECT EXTRACT(custom_field FROM created_at) FROM events`,
		},
	}

	for _, tt := range tests {
		t.Run("", func(t *testing.T) {
			obfuscator := NewObfuscator(
				WithReplaceDigits(tt.replaceDigits),
				WithReplacePositionalParameter(tt.replacePositionalParameter),
				WithReplaceBoolean(tt.replaceBoolean),
				WithReplaceNull(tt.replaceNull),
				WithDollarQuotedFunc(tt.dollarQuotedFunc),
				WithKeepJsonPath(tt.keepJsonPath),
				WithReplaceBindParameter(tt.replaceBindParameter),
			)
			got := obfuscator.Obfuscate(tt.input, WithDBMS(tt.dbms))
			assert.Equal(t, tt.expected, got)
		})
	}
}

func ExampleObfuscator() {
	obfuscator := NewObfuscator()
	obfuscated := obfuscator.Obfuscate("SELECT * FROM users WHERE id = 1")
	fmt.Println(obfuscated)
	// Output: SELECT * FROM users WHERE id = ?
}

// TestObfuscatorDoesNotPinLargeBackingArrays verifies that the Obfuscate function
// returns a string that doesn't hold a reference to an excessively large backing array.
func TestObfuscatorDoesNotPinLargeBackingArrays(t *testing.T) {
	obfuscator := NewObfuscator()

	RunBackingArrayTests(t, "Obfuscate", func(input string) (BackingArrayTestResult, error) {
		sql := obfuscator.Obfuscate(input)
		return BackingArrayTestResult{SQL: sql, Metadata: nil}, nil
	})
}

func TestObfuscateTruncatedMixedQuoteIdentifier(t *testing.T) {
	t.Run("truncated identifier", func(t *testing.T) {
		input := `SELECT * FROM schema."tbl`
		got := NewObfuscator().Obfuscate(input, WithDBMS(DBMSPostgres))
		assert.Equal(t, input, got)
	})

	t.Run("truncated identifier with hyphen", func(t *testing.T) {
		input := `SELECT * FROM schema."t-x`
		got := NewObfuscator().Obfuscate(input, WithDBMS(DBMSPostgres))
		assert.Equal(t, input, got)
	})

	t.Run("literals in truncated identifier remain obfuscated", func(t *testing.T) {
		input := `SELECT * FROM s."t WHERE password = 'hunter2' AND ssn = 123456789`
		got := NewObfuscator().Obfuscate(input, WithDBMS(DBMSPostgres))
		assert.Equal(t, `SELECT * FROM s."t WHERE password = ? AND ssn = ?`, got)
	})

	t.Run("literals in truncated identifier with hyphen remain obfuscated", func(t *testing.T) {
		input := `SELECT * FROM schema."t-x WHERE password = 'hunter2' AND ssn = 123456789`
		got := NewObfuscator().Obfuscate(input, WithDBMS(DBMSPostgres))
		assert.Equal(t, `SELECT * FROM schema."t-x WHERE password = ? AND ssn = ?`, got)
	})

	t.Run("obfuscating MySQL with double quotes does not change input", func(t *testing.T) {
		input := `s."t-x"`
		got := NewObfuscator().Obfuscate(input, WithDBMS(DBMSMySQL))
		assert.Equal(t, input, got)
	})

	t.Run("WithReplaceDigits inside a quoted identifier", func(t *testing.T) {
		obfuscator := NewObfuscator(WithReplaceDigits(true))
		got := obfuscator.Obfuscate(`s."t-1"`, WithDBMS(DBMSPostgres))
		assert.Equal(t, `s."t-?"`, got)
	})
}

func TestObfuscateCommentAndKeywordBoundaries(t *testing.T) {
	t.Run("operator before comment with apostrophe does not leak string", func(t *testing.T) {
		obf := NewObfuscator()
		assert.Equal(t, "SELECT * FROM t WHERE col=/*don't*/?", obf.Obfuscate("SELECT * FROM t WHERE col=/*don't*/'hunter2'"))
		assert.Equal(t, "SELECT * FROM t WHERE col=--don't\n?", obf.Obfuscate("SELECT * FROM t WHERE col=--don't\n'hunter2'"))
	})

	t.Run("nested multiline comment does not leak trailing string", func(t *testing.T) {
		obf := NewObfuscator()
		for _, dbms := range []DBMSType{DBMSPostgres, DBMSSQLServer, DBMSDB2} {
			got := obf.Obfuscate("SELECT /* outer /* inner */ ' */ 'hunter2'", WithDBMS(dbms))
			assert.Equal(t, "SELECT /* outer /* inner */ ' */ ?", got, string(dbms))
		}
	})

	t.Run("boolean and null before operator are obfuscated", func(t *testing.T) {
		obf := NewObfuscator(WithReplaceBoolean(true), WithReplaceNull(true))
		assert.Equal(t, "SELECT ?=x, ?=y, ?=z", obf.Obfuscate("SELECT TRUE=x, FALSE=y, NULL=z"))
		assert.Equal(t, "SELECT?", obf.Obfuscate("SELECT$$hunter2$$", WithDBMS(DBMSPostgres)))
	})
}

func TestObfuscateLiteralEdgeCases(t *testing.T) {
	obf := NewObfuscator()
	assert.Equal(t, `SELECT _utf8?, N?`, obf.Obfuscate(`SELECT _utf8"hunter2", N"hunter2"`, WithDBMS(DBMSMySQL)))
	assert.Equal(t, `SELECT col/? FROM t`, obf.Obfuscate(`SELECT col/100 FROM t`))
	assert.Equal(t, `SELECT ?, ?`, obf.Obfuscate(`SELECT 01e987654, 00.5`))
}
