package fingerprint

import (
	"testing"

	"github.com/acorndb/portcullis/backend/internal/models/review/privacy"
)

func TestV2ZeroDriftGuardCorpus(t *testing.T) {
	t.Parallel()

	cases := []struct {
		id         string
		profile    string
		sql        string
		quality    string
		kind       string
		canonical  string
		dialect    string
		shape      string
		anonymized string
	}{
		{
			id:         "select_as_alias",
			profile:    "mysql/mysql",
			sql:        "SELECT o.id, o.status AS st FROM shop.orders AS o WHERE o.id = 42",
			quality:    QualityExact,
			kind:       "select",
			canonical:  "f4cc26f29eedd8bb5026faf209b646051c1252de5207d58a2d5030ab7a88bfa8",
			dialect:    "23809345dec70a6c5c0db6e8fe2cb387a7a0b0e6cfec21d3c02954598a86e2dc",
			shape:      "1b151dc1e43ba71cda525a73cc095e3a0b9d70f7f42ef26a43648863658a2837",
			anonymized: "select alias_1 . column_1 , alias_1 . column_2 as alias_2 from schema_1 . table_1 as alias_1 where alias_1 . column_1 = :int",
		},
		{
			id:         "select_implicit_alias_join",
			profile:    "mysql/mysql",
			sql:        "SELECT o.id, c.name FROM shop.orders o INNER JOIN shop.customers c ON c.id = o.customer_id WHERE c.active = 1",
			quality:    QualityExact,
			kind:       "select",
			canonical:  "5e62c19564a48fb0671487d20ea5a1a617285a27490f8374c5cb57abace38b44",
			dialect:    "ebdd5c836bbaf65fef4999e01bf666dba9d2b5bc6e92b9614f33933bd0688300",
			shape:      "06bafe3b49a95f7a91a93f87f14761a5fc363a323fd6b44e966f0426ddc7eda3",
			anonymized: "select alias_1 . column_1 , alias_2 . column_2 from schema_1 . table_1 alias_1 inner join schema_1 . table_2 alias_2 on alias_2 . column_1 = alias_1 . column_3 where alias_2 . column_4 = :int",
		},
		{
			id:         "select_derived_as_alias",
			profile:    "mysql/mysql",
			sql:        "SELECT sub.id FROM (SELECT id FROM shop.orders WHERE status = 'paid') AS sub WHERE sub.id > 10",
			quality:    QualityExact,
			kind:       "select",
			canonical:  "1cb36c71bc440230f567a16b048887b26525d4076f582b8c3909d604d3e169a3",
			dialect:    "429da827acd819c05ab7222268ad159556cd5d91731e9ecb5983d7f70d09d607",
			shape:      "4674ab83a258d01738b0c03c427792d8829cee7e06dafe2d1954c60393da8967",
			anonymized: "select table_1 . column_1 from ( select column_1 from schema_1 . table_2 where column_2 = :string ) as alias_1 where table_1 . column_1 > :int",
		},
		{
			id:         "select_derived_quoted_keyword_alias",
			profile:    "mysql/mysql",
			sql:        "SELECT `update`.id FROM (SELECT id FROM shop.orders) AS `update`",
			quality:    QualityExact,
			kind:       "select",
			canonical:  "b991013f5f053d2f3b2551ebc1bcbbfb820e837cd753f7c9e8f52acba98a68bb",
			dialect:    "be8b754db78c2d71d07335e84a99d1554122d2f66e9fedbce0ee403809437d01",
			shape:      "08858333074d57d879970b31ebbb08d087c6e74d83d5100d7fdfcbb240184ed4",
			anonymized: "select table_1 . column_1 from ( select column_1 from schema_1 . table_2 ) as alias_1",
		},
		{
			id:         "select_with_cte",
			profile:    "mysql/mysql",
			sql:        "WITH recent AS (SELECT id FROM shop.orders WHERE id > 10) SELECT r.id FROM recent AS r",
			quality:    QualityExact,
			kind:       "select",
			canonical:  "e56f09df4c1b198017eb643177e198bd6d76f7c7796159f60802e151c01aa8f0",
			dialect:    "067f104f24beefabb1fa55121c950a56b1a8385e2fc564b70f25d96189476dce",
			shape:      "858c507b908e70fa32a975f715c040088b8fed4d9dcd7b8d99505490b8fdd73d",
			anonymized: "with cte_1 as ( select column_1 from schema_1 . table_1 where column_1 > :int ) select alias_1 . column_1 from cte_1 as alias_1",
		},
		{
			id:         "update_as_alias",
			profile:    "mysql/mysql",
			sql:        "UPDATE shop.orders AS o SET o.status = 'done' WHERE o.id = 1",
			quality:    QualityExact,
			kind:       "update",
			canonical:  "a28cf7c8f559aa589e87d09a5f9bf5226e4b54c1100b4d2aa21330bf5c986c56",
			dialect:    "9c238a1f04e9ef680aa2378550a179f5ae8ec18a6ad2d70180963ea09e76dd53",
			shape:      "1553507dc5f1401756e78e812c57e773b6e868428bef2fc9815c8c594d8c7036",
			anonymized: "update schema_1 . table_1 as alias_1 set alias_1 . column_1 = :string where alias_1 . column_2 = :int",
		},
		{
			id:         "delete_as_alias",
			profile:    "mysql/mysql",
			sql:        "DELETE FROM shop.orders AS o WHERE o.id = 1",
			quality:    QualityExact,
			kind:       "delete",
			canonical:  "1d2e9e8051be558e3b57d902753d8b2b6093689b6516c53cfc816c784dd26164",
			dialect:    "6298a03392d6285828bedc12bc48e978059e95656269470b736cc9fe516a7cea",
			shape:      "434cc9c97f5197462b26c25cf6e068bc0c2ce81de5b2739fd3ecc3362104b6b3",
			anonymized: "delete from schema_1 . table_1 as alias_1 where alias_1 . column_1 = :int",
		},
		{
			id:         "insert_as_alias",
			profile:    "mysql/mysql",
			sql:        "INSERT INTO shop.orders AS o (id, status) VALUES (1, 'new')",
			quality:    QualityExact,
			kind:       "insert",
			canonical:  "763f813279d31aaefe7cd12ebff7da3a873409e231ec39d6b54cc8b6b80889d9",
			dialect:    "72a23e5be01a7a8ab76abb807c16e418c208b03e05afd8f83832f03820e4019b",
			shape:      "8e0db1d1a5f477944ba728e4fa56be17a51c5733c92bc61326b3df8318b901c1",
			anonymized: "insert into schema_1 . table_1 as alias_1 ( column_1 , column_2 ) values ( :int , :string ) [1]",
		},
		{
			id:         "merge_as_alias",
			profile:    "postgresql/postgresql",
			sql:        "MERGE INTO shop.orders AS t USING shop.staging AS s ON t.id = s.id WHEN MATCHED THEN UPDATE SET status = s.status",
			quality:    QualityExact,
			kind:       "merge",
			canonical:  "64c21777d1c067a0ba27e75e0065e06fb1f155e3d44b32ee164a5dfa049b604d",
			dialect:    "09d4f022840039118e22c9d0519baf0fbffd1b2c569cb09551e8682d08fc5187",
			shape:      "9ce922114d3ef9a1326e006f385450883bf03b6d40d478c6f01b2eb027fd34ec",
			anonymized: "merge into schema_1 . table_1 as alias_1 using schema_1 . table_2 as alias_2 on alias_1 . column_1 = alias_2 . column_1 when matched then update set column_2 = alias_2 . column_2",
		},
		{
			id:         "create_table_plain",
			profile:    "mysql/mysql",
			sql:        "CREATE TABLE shop.shipments (id BIGINT PRIMARY KEY, order_id BIGINT NOT NULL) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4",
			quality:    QualityExact,
			kind:       "create",
			canonical:  "9f2eeba2d9af3d831a3b637c9f5e99693e01623b6be60821f7f51bcb689447ce",
			dialect:    "faac5f6f1c3b47c23d417515ad5864d5cc7d8a2f19436229f611a2827e04ae5c",
			shape:      "497e145f49e81a74d4ffa3e98a215e08135cafa0e215eea5d1e9c8920eccefd7",
			anonymized: "create table schema_1 . table_1 ( column_1 bigint primary key , column_2 bigint not :null ) engine = innodb default charset = utf8mb4",
		},
		{
			id:         "create_table_like",
			profile:    "mysql/mysql",
			sql:        "CREATE TABLE shop.orders_copy LIKE shop.orders",
			quality:    QualityExact,
			kind:       "create",
			canonical:  "f587cf18385acb38a425f385558099397ab81f5b3101fa0feb44b70a32d42695",
			dialect:    "d4a8d7f818f67bd4c9854f81cfb0de0f8801a353136e84d0136148e1df6ed2e2",
			shape:      "faccffe6178b655f2cb6dd01ee60ded4de15214fa3f64285598226128e6757c9",
			anonymized: "create table schema_1 . table_1 like schema_1 . table_2",
		},
		{
			id:         "create_index",
			profile:    "mysql/mysql",
			sql:        "CREATE INDEX idx_orders_status ON shop.orders (status)",
			quality:    QualityExact,
			kind:       "create",
			canonical:  "9877768008f4a158c9a7836f0abeaf4e8b8451a169216b789582206f1ab7c2da",
			dialect:    "962a0f8fc3f8b73ecb7738acfe37d613b595baef48d1cf4a5984601acf0ec469",
			shape:      "6193ab222f3618314bd90635559d6509a393c020ae4be5a9daca0e296090ef88",
			anonymized: "create index index_1 on schema_1 . table_1 ( column_1 )",
		},
		{
			id:         "create_view_with_columns",
			profile:    "mysql/mysql",
			sql:        "CREATE OR REPLACE VIEW shop.v_active_orders (id, status, amount) AS SELECT * FROM shop.orders WHERE status = 'active'",
			quality:    QualityExact,
			kind:       "create",
			canonical:  "02ca97d850f88f27be79b14f7b82b5859039d1208ef9c3973b46ab2fa4376a44",
			dialect:    "8e96c048ece34d84d75d9fb83c70f819e25620e68530928879dba9710f0df607",
			shape:      "1aa78c00a46afe8b25d07af779a03314a8329a7e3fa47ef3823db4c432fcc67a",
			anonymized: "create or replace view schema_1 . table_1 ( column_1 , column_2 , column_3 ) as select * from schema_1 . table_2 where column_2 = :string",
		},
		{
			id:         "alter_table_rename_to",
			profile:    "mysql/mysql",
			sql:        "ALTER TABLE shop.orders RENAME TO shop.orders_v2",
			quality:    QualityExact,
			kind:       "alter",
			canonical:  "37262d6b1ae302cb1ba62b354bcc0e3b8a2942c8b26ba3584b2fd6c2a8997395",
			dialect:    "582c5ab96231a1ac8fb0c8830f703381e65ec79e5af35893c81eb5edca8eea03",
			shape:      "1218d1515d8eacab540ebfd3221c1e278ea7c63dccf0194e47b87acc9e9af32a",
			anonymized: "alter table schema_1 . table_1 rename ident_1 schema_1 . table_2",
		},
		{
			id:         "drop_table",
			profile:    "mysql/mysql",
			sql:        "DROP TABLE IF EXISTS shop.tmp_orders",
			quality:    QualityExact,
			kind:       "drop",
			canonical:  "c5eae35b970911423eed36cd1926d0dc641e9e49c8228c4e08b2d1f2bb7b99ee",
			dialect:    "97717ee9a9ceb41655fe3fa4a691075033822e3f63c89ce4f4d05e2913757a51",
			shape:      "a07a8ae8a962119937d0c306ac2e44c15f9e8874e6fe0eb3c9f12ff7c4c8e3ef",
			anonymized: "drop table ident_1 exists schema_1 . table_1",
		},
		{
			id:         "truncate_table",
			profile:    "mysql/mysql",
			sql:        "TRUNCATE TABLE shop.staging_events",
			quality:    QualityExact,
			kind:       "truncate",
			canonical:  "949524188ff34725345ea86cf1e1d3b213a4574b3da79ab5597799cd049abec5",
			dialect:    "48bdfdfce79f12ab25efdbc3d8d0f402da31f43b4f6c6761336e2c52b37e8190",
			shape:      "e60ac4622373516a0b3fa9741e52f137faac83135959aa988f99c69a140e6ae8",
			anonymized: "truncate table schema_1 . table_1",
		},
	}

	e := testEngine(t)
	for _, tc := range cases {
		tc := tc
		t.Run(tc.id, func(t *testing.T) {
			t.Parallel()
			profile, err := ParseProfile(tc.profile)
			if err != nil {
				t.Fatalf("ParseProfile(%q): %v", tc.profile, err)
			}
			res, err := e.Analyze(profile, []byte(tc.sql), privacy.NewRunMapper())
			if err != nil {
				t.Fatalf("Analyze(%q): %v", tc.id, err)
			}
			if res.Quality != tc.quality {
				t.Fatalf("quality = %q, want %q", res.Quality, tc.quality)
			}
			if res.StatementKind != tc.kind {
				t.Fatalf("kind = %q, want %q", res.StatementKind, tc.kind)
			}
			if res.CanonicalFingerprintHMAC != tc.canonical {
				t.Fatalf("canonical hash drifted:\n got  %s\n want %s", res.CanonicalFingerprintHMAC, tc.canonical)
			}
			if res.DialectFingerprintHMAC != tc.dialect {
				t.Fatalf("dialect hash drifted:\n got  %s\n want %s", res.DialectFingerprintHMAC, tc.dialect)
			}
			if res.ExecutionShapeHMAC != tc.shape {
				t.Fatalf("shape hash drifted:\n got  %s\n want %s", res.ExecutionShapeHMAC, tc.shape)
			}
			if res.AnonymizedSQL != tc.anonymized {
				t.Fatalf("anonymized SQL drifted:\n got  %q\n want %q", res.AnonymizedSQL, tc.anonymized)
			}
		})
	}
}

func TestV2FixedRenameViewAndCTAS(t *testing.T) {
	t.Parallel()

	e := testEngine(t)
	mysqlProfile := Profile{Engine: "mysql", Mode: "mysql"}

	t.Run("rename_cross_db", func(t *testing.T) {
		t.Parallel()
		res, err := e.Analyze(mysqlProfile, []byte("RENAME TABLE shop.orders_old TO archive.orders_old"), privacy.NewRunMapper())
		if err != nil {
			t.Fatalf("Analyze failed: %v", err)
		}
		if res.Quality != QualityExact {
			t.Fatalf("quality = %q, want %q", res.Quality, QualityExact)
		}
		if res.StatementKind != "rename" {
			t.Fatalf("kind = %q, want rename", res.StatementKind)
		}
		if !res.MetadataContextComplete {
			t.Fatal("expected MetadataContextComplete=true for RENAME TABLE")
		}
		if res.AnonymizedSQL != "rename table schema_1 . table_1 to schema_2 . table_1" {
			t.Fatalf("anonymized SQL = %q", res.AnonymizedSQL)
		}
		var hasTarget, hasDefine bool
		for _, obj := range res.Objects {
			if obj.Kind == "table" && obj.Relation == RelationTarget && obj.SchemaToken == "schema_1" {
				hasTarget = true
			}
			if obj.Kind == "table" && obj.Relation == RelationDefine && obj.SchemaToken == "schema_2" {
				hasDefine = true
			}
		}
		if !hasTarget || !hasDefine {
			t.Fatalf("expected target (schema_1) and define (schema_2) tables, got %+v", res.Objects)
		}
	})

	t.Run("rename_same_db_unqualified", func(t *testing.T) {
		t.Parallel()
		res, err := e.Analyze(mysqlProfile, []byte("RENAME TABLE orders_old TO orders_archive"), privacy.NewRunMapper())
		if err != nil {
			t.Fatalf("Analyze failed: %v", err)
		}
		if res.Quality != QualityExact || res.StatementKind != "rename" || !res.MetadataContextComplete {
			t.Fatalf("unexpected result: quality=%q kind=%q complete=%v", res.Quality, res.StatementKind, res.MetadataContextComplete)
		}
		if res.AnonymizedSQL != "rename table table_1 to table_2" {
			t.Fatalf("anonymized SQL = %q", res.AnonymizedSQL)
		}
		var hasTarget, hasDefine bool
		for _, obj := range res.Objects {
			if obj.Kind == "table" && obj.Relation == RelationTarget && obj.Token == "table_1" {
				hasTarget = true
			}
			if obj.Kind == "table" && obj.Relation == RelationDefine && obj.Token == "table_2" {
				hasDefine = true
			}
		}
		if !hasTarget || !hasDefine {
			t.Fatalf("expected table_1 target and table_2 define, got %+v", res.Objects)
		}
	})

	t.Run("rename_multi_pair", func(t *testing.T) {
		t.Parallel()
		res, err := e.Analyze(mysqlProfile, []byte("RENAME TABLE shop.a TO shop.b, shop.c TO archive.d"), privacy.NewRunMapper())
		if err != nil {
			t.Fatalf("Analyze failed: %v", err)
		}
		if res.Quality != QualityExact || res.StatementKind != "rename" || !res.MetadataContextComplete {
			t.Fatalf("unexpected result: quality=%q kind=%q complete=%v", res.Quality, res.StatementKind, res.MetadataContextComplete)
		}
		var targets, defines int
		for _, obj := range res.Objects {
			if obj.Kind == "table" && obj.Relation == RelationTarget {
				targets++
			}
			if obj.Kind == "table" && obj.Relation == RelationDefine {
				defines++
			}
		}
		if targets != 2 || defines != 2 {
			t.Fatalf("expected 2 target and 2 define tables, got targets=%d defines=%d (%+v)", targets, defines, res.Objects)
		}
	})

	t.Run("rename_user_fallback", func(t *testing.T) {
		t.Parallel()
		res, err := e.Analyze(mysqlProfile, []byte("RENAME USER 'old'@'localhost' TO 'new'@'localhost'"), privacy.NewRunMapper())
		if err != nil {
			t.Fatalf("Analyze failed: %v", err)
		}
		if res.Quality != QualityLexer || res.MetadataContextComplete || len(res.Objects) != 0 {
			t.Fatalf("expected compatible_lexer fallback for RENAME USER, got quality=%q complete=%v objects=%d",
				res.Quality, res.MetadataContextComplete, len(res.Objects))
		}
	})

	t.Run("rename_malformed_fallback", func(t *testing.T) {
		t.Parallel()
		res, err := e.Analyze(mysqlProfile, []byte("RENAME TABLE shop.a"), privacy.NewRunMapper())
		if err != nil {
			t.Fatalf("Analyze failed: %v", err)
		}
		if res.Quality != QualityLexer || res.MetadataContextComplete || len(res.Objects) != 0 {
			t.Fatalf("expected compatible_lexer fallback for malformed RENAME TABLE, got quality=%q complete=%v objects=%d",
				res.Quality, res.MetadataContextComplete, len(res.Objects))
		}
	})

	t.Run("bare_create_view", func(t *testing.T) {
		t.Parallel()
		res, err := e.Analyze(mysqlProfile, []byte("CREATE OR REPLACE VIEW shop.v_active_orders AS SELECT * FROM shop.orders WHERE status = 'active'"), privacy.NewRunMapper())
		if err != nil {
			t.Fatalf("Analyze failed: %v", err)
		}
		if res.Quality != QualityExact || res.StatementKind != "create" {
			t.Fatalf("unexpected quality/kind: %q/%q", res.Quality, res.StatementKind)
		}
		if res.MetadataContextComplete {
			t.Fatal("expected MetadataContextComplete=false for CREATE VIEW")
		}
		if res.Validity.Complete || res.Validity.Unsupported != "unsupported_view" {
			t.Fatalf("unexpected validity: %+v", res.Validity)
		}
	})

	t.Run("bare_create_view_with", func(t *testing.T) {
		t.Parallel()
		res, err := e.Analyze(mysqlProfile, []byte("CREATE VIEW shop.v_recent AS WITH recent AS (SELECT id FROM shop.orders) SELECT id FROM recent"), privacy.NewRunMapper())
		if err != nil {
			t.Fatalf("Analyze failed: %v", err)
		}
		if res.Quality != QualityExact || res.StatementKind != "create" || res.MetadataContextComplete {
			t.Fatalf("unexpected result: quality=%q kind=%q complete=%v", res.Quality, res.StatementKind, res.MetadataContextComplete)
		}
		if res.Validity.Unsupported != "unsupported_view" {
			t.Fatalf("unexpected validity: %+v", res.Validity)
		}
	})

	t.Run("ctas_select_star", func(t *testing.T) {
		t.Parallel()
		res, err := e.Analyze(mysqlProfile, []byte("CREATE TABLE shop.orders_bak AS SELECT * FROM shop.orders WHERE status = 'paid'"), privacy.NewRunMapper())
		if err != nil {
			t.Fatalf("Analyze failed: %v", err)
		}
		if res.Quality != QualityExact || res.StatementKind != "create" || !res.MetadataContextComplete {
			t.Fatalf("unexpected result: quality=%q kind=%q complete=%v", res.Quality, res.StatementKind, res.MetadataContextComplete)
		}
		if res.Validity.Complete || res.Validity.Unsupported != "create_table_as_select" {
			t.Fatalf("unexpected validity: %+v", res.Validity)
		}
		if res.AnonymizedSQL != "create table schema_1 . table_1 as select * from schema_1 . table_2 where column_1 = :string" {
			t.Fatalf("anonymized SQL = %q", res.AnonymizedSQL)
		}
		var hasDefine, hasRead bool
		for _, obj := range res.Objects {
			if obj.Kind == "table" && obj.Relation == RelationDefine {
				hasDefine = true
			}
			if obj.Kind == "table" && obj.Relation == RelationRead {
				hasRead = true
			}
		}
		if !hasDefine || !hasRead {
			t.Fatalf("expected defined target table and read source table, got %+v", res.Objects)
		}
	})

	t.Run("ctas_nested_select", func(t *testing.T) {
		t.Parallel()
		res, err := e.Analyze(mysqlProfile, []byte("CREATE TABLE shop.orders_bak AS SELECT sub.id FROM (SELECT id FROM shop.orders WHERE status = 'paid') AS sub"), privacy.NewRunMapper())
		if err != nil {
			t.Fatalf("Analyze nested CTAS failed: %v", err)
		}
		if res.Quality != QualityExact || res.StatementKind != "create" {
			t.Fatalf("unexpected quality/kind: %q/%q", res.Quality, res.StatementKind)
		}
		if res.Validity.Complete || res.Validity.Unsupported != "create_table_as_select" {
			t.Fatalf("unexpected validity: %+v", res.Validity)
		}
	})

	t.Run("ctas_with_options_and_select", func(t *testing.T) {
		t.Parallel()
		res, err := e.Analyze(mysqlProfile, []byte("CREATE TABLE shop.orders_bak (id BIGINT NOT NULL) ENGINE=InnoDB AS SELECT id FROM shop.orders"), privacy.NewRunMapper())
		if err != nil {
			t.Fatalf("Analyze CTAS with options failed: %v", err)
		}
		if res.Quality != QualityExact || res.StatementKind != "create" || res.Validity.Unsupported != "create_table_as_select" {
			t.Fatalf("unexpected result: quality=%q kind=%q validity=%+v", res.Quality, res.StatementKind, res.Validity)
		}
	})

	t.Run("ctas_with", func(t *testing.T) {
		t.Parallel()
		res, err := e.Analyze(mysqlProfile, []byte("CREATE TABLE shop.orders_bak AS WITH recent AS (SELECT id FROM shop.orders) SELECT id FROM recent"), privacy.NewRunMapper())
		if err != nil {
			t.Fatalf("Analyze CTAS WITH failed: %v", err)
		}
		if res.Quality != QualityExact || res.StatementKind != "create" {
			t.Fatalf("unexpected quality/kind: %q/%q", res.Quality, res.StatementKind)
		}
		if res.Validity.Complete || res.Validity.Unsupported != "create_table_as_select" {
			t.Fatalf("unexpected validity: %+v", res.Validity)
		}
	})
}
