package workorder

import "testing"

func TestRunPrecheckClassifiesAndFlagsStatements(t *testing.T) {
	tests := []struct {
		name        string
		sql         string
		wantKind    string
		wantRule    string
		wantBlocked bool
	}{
		{name: "update without where blocks", sql: "update orders set status = 1", wantKind: SQLKindDML, wantRule: "dml.without_where", wantBlocked: true},
		{name: "delete with where passes", sql: "delete from orders where id = 1", wantKind: SQLKindDML},
		{name: "drop blocks", sql: "DROP TABLE orders", wantKind: SQLKindDDL, wantRule: "ddl.destructive", wantBlocked: true},
		{name: "truncate blocks", sql: "truncate table orders", wantKind: SQLKindDDL, wantRule: "ddl.destructive", wantBlocked: true},
		{name: "select star warns", sql: "select * from orders", wantKind: SQLKindDML, wantRule: "query.select_star"},
		{name: "add not null without default warns", sql: "alter table orders add column flag int not null", wantKind: SQLKindDDL, wantRule: "ddl.add_not_null_without_default"},
		{name: "add not null with default passes", sql: "alter table orders add column flag int not null default 0", wantKind: SQLKindDDL},
		{name: "leading comment is skipped", sql: "-- note\nupdate orders set status = 1", wantKind: SQLKindDML, wantRule: "dml.without_where", wantBlocked: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results, summary, hash, err := RunPrecheck(tt.sql, "mysql")
			if err != nil {
				t.Fatalf("RunPrecheck() error = %v", err)
			}
			if hash == "" {
				t.Fatal("expected a sql hash")
			}
			if summary.StatementCount != 1 {
				t.Fatalf("statement_count = %d, want 1", summary.StatementCount)
			}
			if results[0].Kind != tt.wantKind {
				t.Errorf("kind = %q, want %q", results[0].Kind, tt.wantKind)
			}
			if results[0].Blocked != tt.wantBlocked {
				t.Errorf("blocked = %v, want %v", results[0].Blocked, tt.wantBlocked)
			}
			if tt.wantRule == "" {
				if summary.FindingCount != 0 {
					t.Errorf("finding_count = %d, want 0", summary.FindingCount)
				}
				return
			}
			if len(results[0].Findings) == 0 || results[0].Findings[0].RuleCode != tt.wantRule {
				t.Fatalf("findings = %+v, want rule %q", results[0].Findings, tt.wantRule)
			}
		})
	}
}

func TestRunPrecheckOrdinalsAndAggregate(t *testing.T) {
	results, summary, _, err := RunPrecheck("alter table orders add column a int;\nupdate orders set a = 1 where id = 2;", "postgresql")
	if err != nil {
		t.Fatalf("RunPrecheck() error = %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("statements = %d, want 2", len(results))
	}
	if results[0].Ordinal != 1 || results[1].Ordinal != 2 {
		t.Fatalf("ordinals = %d,%d, want 1,2", results[0].Ordinal, results[1].Ordinal)
	}
	if !ContainsDDL(results) {
		t.Fatal("expected ContainsDDL == true")
	}
	if got := StatementKindAggregate(results); got != SQLKindDDL {
		t.Fatalf("aggregate kind = %q, want %q", got, SQLKindDDL)
	}
	if summary.StatementCount != 2 {
		t.Fatalf("statement_count = %d, want 2", summary.StatementCount)
	}
}

func TestSummarizeCountsHintsOnce(t *testing.T) {
	results := []StatementResult{
		{Ordinal: 1, Kind: SQLKindDML},
		{Ordinal: 2, Kind: SQLKindDML, Findings: []Finding{
			{ID: "a", Severity: "low", Title: "SELECT * 列出全部列"},
			{ID: "b", Severity: "low", Title: "SELECT * 列出全部列"},
		}},
		{Ordinal: 3, Kind: SQLKindDML, Blocked: true, Findings: []Finding{
			{ID: "c", Severity: "critical", Title: "缺少 WHERE 条件"},
		}},
	}
	summary := Summarize(results)
	if summary.StatementCount != 3 || summary.FindingCount != 3 {
		t.Fatalf("summary = %+v", summary)
	}
	if summary.WarningCount != 2 || summary.BlockingCount != 1 {
		t.Fatalf("warning/blocking = %d/%d, want 2/1", summary.WarningCount, summary.BlockingCount)
	}
	if len(summary.Hints) != 1 {
		t.Fatalf("hints = %v, want one distinct hint", summary.Hints)
	}
}
