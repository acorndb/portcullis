package workorder

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"github.com/acorndb/portcullis/backend/internal/models/review/changeset"
	"github.com/acorndb/portcullis/backend/internal/models/review/fingerprint"
)

// maxPrecheckStatements bounds one precheck run; the same ceiling applies to
// submission so the persisted result and the interactive preview agree.
const maxPrecheckStatements = 100000

var whereClause = regexp.MustCompile(`(?i)\bwhere\b`)

// RunPrecheck splits the script into statements and applies the deterministic
// baseline rules. It returns the per-statement results and the sha256 of the
// reviewed SQL.
//
// The rule set is intentionally small: it covers the destructive shapes that
// must never pass review unnoticed. Richer analysis stays in the review engine,
// which needs a datasource target and an AI provider.
func RunPrecheck(sqlText, engine string) ([]StatementResult, Summary, string, error) {
	profile := fingerprint.Profile{Engine: engine, Mode: engine}
	splitter := changeset.NewSplitter(strings.NewReader(sqlText), profile, 0)

	results := make([]StatementResult, 0, 16)
	for {
		stmt, done, err := splitter.Next()
		if err != nil {
			return nil, Summary{}, "", err
		}
		if done {
			break
		}
		if len(results) >= maxPrecheckStatements {
			return nil, Summary{}, "", ErrTooManyStatements
		}
		results = append(results, evaluateStatement(stmt.Index, string(stmt.SQL)))
	}
	return results, Summarize(results), hashSQL(sqlText), nil
}

// evaluateStatement classifies one statement and applies the baseline rules.
func evaluateStatement(ordinal int, raw string) StatementResult {
	out := StatementResult{Ordinal: ordinal, Kind: StatementKind(raw), Findings: []Finding{}}
	body := stripLeadingComments(raw)
	upper := strings.ToUpper(body)

	switch {
	case strings.HasPrefix(upper, "UPDATE"), strings.HasPrefix(upper, "DELETE"):
		if !whereClause.MatchString(body) {
			out.AddFinding(Finding{
				ID:       uuid.NewString(),
				Severity: "critical",
				Category: "dml",
				RuleCode: "dml.without_where",
				Title:    "缺少 WHERE 条件",
				Message:  "UPDATE/DELETE 未带 WHERE 条件会全表生效，提交前必须补全过滤条件。",
			})
		}
	case strings.HasPrefix(upper, "TRUNCATE"), strings.HasPrefix(upper, "DROP"):
		out.AddFinding(Finding{
			ID:       uuid.NewString(),
			Severity: "critical",
			Category: "ddl",
			RuleCode: "ddl.destructive",
			Title:    "破坏性 DDL",
			Message:  "DROP/TRUNCATE 会直接销毁数据，需要明确的数据备份与回滚方案。",
		})
	case strings.HasPrefix(upper, "ALTER"):
		if hasAddNotNullWithoutDefault(upper) {
			out.AddFinding(Finding{
				ID:       uuid.NewString(),
				Severity: "warning",
				Category: "ddl",
				RuleCode: "ddl.add_not_null_without_default",
				Title:    "新增非空列缺少默认值",
				Message:  "ADD COLUMN ... NOT NULL 未提供 DEFAULT，存量行写入会失败或触发全表重写。",
			})
		}
	case strings.HasPrefix(upper, "SELECT"), strings.HasPrefix(upper, "WITH"):
		if selectStar.MatchString(upper) {
			out.AddFinding(Finding{
				ID:       uuid.NewString(),
				Severity: "low",
				Category: "query",
				RuleCode: "query.select_star",
				Title:    "SELECT * 列出全部列",
				Message:  "显式列出所需字段，避免表结构变化影响查询与导出结果。",
			})
		}
	}
	return out
}

var selectStar = regexp.MustCompile(`(?i)\bselect\s+(distinct\s+)?\*`)

// hasAddNotNullWithoutDefault reports whether an ALTER statement adds a NOT
// NULL column without a DEFAULT. Matching is textual: the rule is advisory
// (warning), so a false negative only costs a hint.
func hasAddNotNullWithoutDefault(upper string) bool {
	if !strings.Contains(upper, "NOT NULL") {
		return false
	}
	if strings.Contains(upper, "DEFAULT") {
		return false
	}
	return strings.Contains(upper, "ADD")
}

// StatementKind classifies a statement as ddl or dml for display and filtering.
func StatementKind(raw string) string {
	upper := strings.ToUpper(stripLeadingComments(raw))
	switch {
	case strings.HasPrefix(upper, "CREATE"), strings.HasPrefix(upper, "ALTER"),
		strings.HasPrefix(upper, "DROP"), strings.HasPrefix(upper, "TRUNCATE"),
		strings.HasPrefix(upper, "RENAME"):
		return SQLKindDDL
	default:
		return SQLKindDML
	}
}

// ContainsDDL reports whether any statement in the script is DDL.
func ContainsDDL(results []StatementResult) bool {
	for i := range results {
		if results[i].Kind == SQLKindDDL {
			return true
		}
	}
	return false
}

// StatementKindAggregate returns the order-level sql_kind: ddl wins over dml so
// a mixed script is reviewed as a DDL change.
func StatementKindAggregate(results []StatementResult) string {
	if ContainsDDL(results) {
		return SQLKindDDL
	}
	return SQLKindDML
}

// stripLeadingComments removes leading line and block comments so keyword
// matching starts at the first real token.
func stripLeadingComments(raw string) string {
	s := strings.TrimSpace(raw)
	for s != "" {
		switch {
		case strings.HasPrefix(s, "--"):
			if idx := strings.IndexByte(s, '\n'); idx >= 0 {
				s = strings.TrimSpace(s[idx+1:])
				continue
			}
			return ""
		case strings.HasPrefix(s, "#"):
			if idx := strings.IndexByte(s, '\n'); idx >= 0 {
				s = strings.TrimSpace(s[idx+1:])
				continue
			}
			return ""
		case strings.HasPrefix(s, "/*"):
			if idx := strings.Index(s, "*/"); idx >= 0 {
				s = strings.TrimSpace(s[idx+2:])
				continue
			}
			return ""
		}
		return s
	}
	return s
}

func hashSQL(sqlText string) string {
	sum := sha256.Sum256([]byte(sqlText))
	return hex.EncodeToString(sum[:])
}
