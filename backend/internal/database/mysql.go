// mysql.go MySQL dialect: fixed metadata SQL (fully parameterized), instance identity, and EXPLAIN parsing.
// Metadata queries are defined exclusively here; assembling target database metadata SQL outside this package is forbidden.
package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/go-sql-driver/mysql"
)

type mysqlAdapter struct {
	baseAdapter
}

const mysqlListSchemasSQL = `SELECT schema_name FROM information_schema.schemata
 WHERE schema_name = ? AND schema_name NOT IN ('mysql','sys','performance_schema','information_schema')
 ORDER BY schema_name`

const mysqlListAllSchemasSQL = `SELECT schema_name FROM information_schema.schemata
 WHERE schema_name NOT IN ('mysql','sys','performance_schema','information_schema')
 ORDER BY schema_name`

const mysqlListTablesSQL = `SELECT table_name FROM information_schema.tables
 WHERE table_schema = ? AND table_type = 'BASE TABLE'
 ORDER BY table_name`

const mysqlListColumnsSQL = `SELECT column_name, ordinal_position, data_type, is_nullable = 'YES',
 ifnull(column_key, ''), ifnull(column_default, ''), ifnull(extra, ''), ifnull(column_comment, '')
 FROM information_schema.columns
 WHERE table_schema = ? AND table_name = ?
 ORDER BY ordinal_position`

const mysqlListIndexesSQL = `SELECT index_name, non_unique, index_name = 'PRIMARY',
 ifnull(column_name, ''), seq_in_index, 'key', column_name IS NULL, sub_part
 FROM information_schema.statistics
 WHERE table_schema = ? AND table_name = ?
 ORDER BY index_name, seq_in_index`

const mysqlTableExistenceFactsSQL = `SELECT
 (SELECT COUNT(*) FROM information_schema.tables
  WHERE table_schema = ? AND table_name = ? AND table_type = 'BASE TABLE') AS table_count,
 (SELECT COUNT(*) FROM information_schema.tables
  WHERE table_schema = ? AND table_name = ? AND table_type <> 'BASE TABLE') AS unsupported_relation_count,
 CASE WHEN
  EXISTS (SELECT 1 FROM information_schema.user_privileges
   WHERE replace(grantee, '''', '') = current_user()
     AND privilege_type = 'SELECT')
  OR EXISTS (SELECT 1 FROM information_schema.schema_privileges
   WHERE replace(grantee, '''', '') = current_user()
     AND table_schema = ?
     AND privilege_type = 'SELECT')
  THEN 1 ELSE 0 END AS metadata_privilege`

const mysqlTableRowEstimateSQL = `SELECT table_rows FROM information_schema.tables
 WHERE table_schema = ? AND table_name = ? AND table_type = 'BASE TABLE'`

const mysqlIdentitySQL = `SELECT version(), ifnull(@@server_uuid, ''), @@lower_case_table_names`

const mysqlIdentityFallbackSQL = `SELECT version(), @@lower_case_table_names`

func listSchemasQuery(engine, databaseName string) (string, []any) {
	if engine != "mysql" {
		return pgListSchemasSQL, nil
	}
	// MySQL schemas are databases; a configured database scopes the catalog
	// query to that one database instead of exposing its sibling databases.
	if databaseName == "" {
		return mysqlListAllSchemasSQL, nil
	}
	return mysqlListSchemasSQL, []any{databaseName}
}

func listTablesSQL(engine string) string {
	if engine == "mysql" {
		return mysqlListTablesSQL
	}
	return pgListTablesSQL
}

func listColumnsSQL(engine string) string {
	if engine == "mysql" {
		return mysqlListColumnsSQL
	}
	return pgListColumnsSQL
}

func listIndexesSQL(engine string) string {
	if engine == "mysql" {
		return mysqlListIndexesSQL
	}
	return pgListIndexesSQL
}

// readMySQLIdentity reads the MySQL instance identity.
func readMySQLIdentity(ctx context.Context, a *baseAdapter, cred Credential, mat *TLSMaterial) (*ServerIdentity, error) {
	cfg, reg, err := BuildMySQLConfig(a.ep, cred, mat, ConnectTimeout)
	if err != nil {
		return nil, err
	}
	defer reg.close()
	// SEC-0009: connect directly from Config via Connector (FormatDSN + re-parse would drop the guarded DialFunc).
	conn, cerr := mysql.NewConnector(cfg)
	if cerr != nil {
		// §18.76 supplement: go-sql-driver Open errors do not echo the DSN, so surfacing parse reasons is safe.
		return nil, fmt.Errorf("database: mysql dial failed: %w", cerr)
	}
	db := sql.OpenDB(conn)
	defer func() { _ = db.Close() }()
	var version, serverUUID, lowerCase string
	if err := db.QueryRowContext(ctx, mysqlIdentitySQL).Scan(&version, &serverUUID, &lowerCase); err != nil {
		// OceanBase MySQL mode does not expose @@server_uuid (MySQL error 1193 ER_UNKNOWN_SYSTEM_VARIABLE).
		// Fall back to reading version() and @@lower_case_table_names so identity probing succeeds with uuid-unavailable.
		if !isMySQLUnknownSystemVariable(err) {
			// §18.76 supplement: driver errors (connection refused / auth failure / handshake incompatibility) do not contain passwords.
			return nil, fmt.Errorf("database: mysql probe failed: %w", err)
		}
		if ferr := db.QueryRowContext(ctx, mysqlIdentityFallbackSQL).Scan(&version, &lowerCase); ferr != nil {
			return nil, fmt.Errorf("database: mysql probe failed: %w", ferr)
		}
	}
	if serverUUID == "" {
		serverUUID = "uuid-unavailable"
	}
	dbName := a.ep.DatabaseName
	return &ServerIdentity{
		EngineFamily:         "mysql",
		ServerVersion:        normalizeVersionString(version),
		RawVersionBanner:     version,
		InstanceMarker:       "mysql:" + serverUUID,
		LowerCaseTableNames:  lowerCase,
		DatabaseName:         dbName,
		ConfiguredEndpointID: fmt.Sprintf("%s:%d", a.ep.Host, a.ep.Port),
	}, nil
}

func normalizeVersionString(v string) string {
	if i := strings.IndexAny(v, "-+ "); i >= 0 {
		return v[:i]
	}
	return v
}

// mysqlExplainPrefix MySQL: traditional tabular EXPLAIN (works for both SELECT and DML;
// carries no execution options like ANALYZE; JSON format has uneven support for DML targets, so v1 standardizes on tabular format).
func mysqlExplainPrefix() string { return "EXPLAIN " }

// isMySQLUnknownSystemVariable reports whether err is MySQL error 1193 (ER_UNKNOWN_SYSTEM_VARIABLE),
// which occurs on MySQL-compatible engines (such as OceanBase) when querying or setting unsupported
// MySQL session/system variables like @@server_uuid, max_execution_time, or innodb_lock_wait_timeout.
func isMySQLUnknownSystemVariable(err error) bool {
	if err == nil {
		return false
	}
	var merr *mysql.MySQLError
	if errors.As(err, &merr) && merr.Number == 1193 {
		return true
	}
	return strings.Contains(strings.ToLower(err.Error()), "unknown system variable")
}

// parseMySQLExplain parses EXPLAIN output across MySQL-compatible targets:
//   - Native MySQL / PolarDB MySQL tabular output (type/key/rows/Extra columns)
//   - OceanBase MySQL mode Query Plan text table (|ID|OPERATOR|NAME|EST.ROWS|EST.TIME(us)| or EST. ROWS|COST)
//   - TiDB MySQL mode tabular output (id/estRows/task/access object/operator info)
func parseMySQLExplain(columns []string, rows [][]string) (*ExplainFact, error) {
	if len(rows) == 0 {
		return nil, errors.New("database: explain output empty")
	}
	raw := []byte(canonicalExplainRows(rows))
	fact := &ExplainFact{
		RawEvidenceReference: fmt.Sprintf("sha256:%s:%d", hexSHA256(raw), len(raw)),
	}
	b := &explainBuilder{fact: fact, columns: columns, seenIndex: map[string]struct{}{}}
	if parseNativeMySQLExplain(b, rows) {
		return fact, nil
	}
	if parseTiDBExplain(b, rows) {
		return fact, nil
	}
	// 3. OceanBase MySQL mode EXPLAIN (single "Query Plan" column or multi-line ASCII operator table).
	parseOceanBaseExplain(rows, fact, b.appendIndex)
	return fact, nil
}

func canonicalExplainRows(rows [][]string) string {
	var canonical strings.Builder
	for _, row := range rows {
		canonical.WriteString(strings.Join(row, "\x1f"))
		canonical.WriteByte('\n')
	}
	return canonical.String()
}

// explainBuilder shares column lookup and index accumulation across EXPLAIN dialects.
type explainBuilder struct {
	fact      *ExplainFact
	columns   []string
	seenIndex map[string]struct{}
}

func (b *explainBuilder) indexOf(name string) int {
	for i, c := range b.columns {
		if strings.EqualFold(strings.TrimSpace(c), name) {
			return i
		}
	}
	return -1
}

func (b *explainBuilder) cellAt(row []string, idx int) string {
	if idx >= 0 && idx < len(row) {
		return strings.TrimSpace(row[idx])
	}
	return ""
}

func (b *explainBuilder) appendIndex(name string) {
	name = strings.TrimSpace(name)
	if name == "" || strings.EqualFold(name, "NULL") {
		return
	}
	if _, exists := b.seenIndex[name]; exists {
		return
	}
	b.seenIndex[name] = struct{}{}
	b.fact.IndexNames = append(b.fact.IndexNames, name)
}

// parseNativeMySQLExplain handles the traditional native MySQL / PolarDB tabular EXPLAIN layout.
func parseNativeMySQLExplain(b *explainBuilder, rows [][]string) bool {
	typeIdx := b.indexOf("type")
	keyIdx := b.indexOf("key")
	rowsIdx := b.indexOf("rows")
	if rowsIdx < 0 && typeIdx < 0 {
		return false
	}
	for _, row := range rows {
		if t := b.cellAt(row, typeIdx); t != "" && !strings.EqualFold(t, "NULL") && b.fact.AccessMethod == "" {
			b.fact.AccessMethod = t
		}
		if k := b.cellAt(row, keyIdx); k != "" && !strings.EqualFold(k, "NULL") {
			for _, part := range strings.Split(k, ",") {
				b.appendIndex(part)
			}
		}
		if n, ok := parseEstimatedRowCount(b.cellAt(row, rowsIdx)); ok && n > b.fact.EstimatedRows {
			b.fact.EstimatedRows = n
		}
	}
	return true
}

// parseTiDBExplain handles TiDB MySQL mode tabular EXPLAIN (id / estRows / access object).
func parseTiDBExplain(b *explainBuilder, rows [][]string) bool {
	estRowsIdx := b.indexOf("estRows")
	if estRowsIdx < 0 {
		return false
	}
	idIdx := b.indexOf("id")
	accessObjIdx := b.indexOf("access object")
	var firstOp, scanOp string
	for _, row := range rows {
		if n, ok := parseEstimatedRowCount(b.cellAt(row, estRowsIdx)); ok && n > b.fact.EstimatedRows {
			b.fact.EstimatedRows = n
		}
		if op := normalizeTiDBOperatorName(b.cellAt(row, idIdx)); op != "" {
			if firstOp == "" {
				firstOp = op
			}
			if scanOp == "" && isScanLikeOperator(strings.ToUpper(op)) {
				scanOp = op
			}
		}
		for _, idxName := range extractTiDBAccessObjectIndexes(b.cellAt(row, accessObjIdx)) {
			b.appendIndex(idxName)
		}
	}
	if scanOp != "" {
		b.fact.AccessMethod = scanOp
	} else {
		b.fact.AccessMethod = firstOp
	}
	return true
}

func isScanLikeOperator(upperOp string) bool {
	return strings.Contains(upperOp, "SCAN") || strings.Contains(upperOp, "GET") || strings.Contains(upperOp, "LOOKUP")
}

func parseEstimatedRowCount(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	if s == "" || strings.EqualFold(s, "NULL") {
		return 0, false
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		if n < 0 {
			return 0, false
		}
		return n, true
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) && f >= 0 {
		return int64(math.Round(f)), true
	}
	return 0, false
}

func stripPlanTreePrefix(s string) string {
	return strings.TrimSpace(strings.TrimLeftFunc(s, func(r rune) bool {
		switch r {
		case ' ', '\t', '|', '│', '├', '└', '─', '-':
			return true
		default:
			return false
		}
	}))
}

func normalizeTiDBOperatorName(raw string) string {
	cleaned := stripPlanTreePrefix(raw)
	if cleaned == "" {
		return ""
	}
	if paren := strings.IndexByte(cleaned, '('); paren > 0 {
		cleaned = strings.TrimSpace(cleaned[:paren])
	}
	if idx := strings.LastIndexByte(cleaned, '_'); idx > 0 {
		suffix := cleaned[idx+1:]
		allDigits := len(suffix) > 0
		for _, r := range suffix {
			if r < '0' || r > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			cleaned = cleaned[:idx]
		}
	}
	return cleaned
}

func extractTiDBAccessObjectIndexes(accessObj string) []string {
	if accessObj == "" {
		return nil
	}
	var out []string
	lower := strings.ToLower(accessObj)
	searchFrom := 0
	for searchFrom < len(lower) {
		pos := strings.Index(lower[searchFrom:], "index:")
		if pos < 0 {
			break
		}
		start := searchFrom + pos + len("index:")
		end := start
		for end < len(accessObj) {
			ch := accessObj[end]
			if ch == '(' || ch == ',' || ch == ';' || ch == ' ' || ch == '\t' {
				break
			}
			end++
		}
		if name := strings.TrimSpace(accessObj[start:end]); name != "" {
			out = append(out, name)
		}
		searchFrom = end + 1
	}
	return out
}

type oceanBaseColumns struct {
	op   int
	name int
	rows int
	cost int
}

type oceanBasePlanState struct {
	firstOp string
	scanOp  string
}

func parseOceanBaseExplain(rows [][]string, fact *ExplainFact, appendIndex func(string)) {
	lines := flattenExplainLines(rows)
	headerIdx, cols := findOceanBaseHeader(lines)
	if headerIdx < 0 {
		return
	}
	var state oceanBasePlanState
	seenDataRow := false
	for _, line := range lines[headerIdx+1:] {
		if line == "" {
			continue
		}
		if isOceanBaseSeparatorLine(line) {
			if seenDataRow && strings.HasPrefix(line, "=") {
				break
			}
			continue
		}
		if !strings.HasPrefix(line, "|") {
			break
		}
		seenDataRow = true
		applyOceanBaseRow(splitPipeTableLine(line), cols, fact, &state, appendIndex)
	}
	if state.scanOp != "" {
		fact.AccessMethod = state.scanOp
	} else {
		fact.AccessMethod = state.firstOp
	}
}

func flattenExplainLines(rows [][]string) []string {
	var lines []string
	for _, row := range rows {
		for _, cell := range row {
			for _, line := range strings.Split(cell, "\n") {
				lines = append(lines, strings.TrimSpace(line))
			}
		}
	}
	return lines
}

func findOceanBaseHeader(lines []string) (int, oceanBaseColumns) {
	cols := oceanBaseColumns{op: -1, name: -1, rows: -1, cost: -1}
	for i, line := range lines {
		if !strings.HasPrefix(line, "|") {
			continue
		}
		parts := splitPipeTableLine(line)
		foundOp := false
		for cIdx, p := range parts {
			switch strings.ToUpper(strings.TrimSpace(p)) {
			case "OPERATOR":
				cols.op = cIdx
				foundOp = true
			case "NAME":
				cols.name = cIdx
			case "EST.ROWS", "EST. ROWS", "ROWS":
				cols.rows = cIdx
			case "COST", "EST. COST":
				cols.cost = cIdx
			}
		}
		if foundOp {
			return i, cols
		}
	}
	return -1, cols
}

func applyOceanBaseRow(parts []string, cols oceanBaseColumns, fact *ExplainFact, state *oceanBasePlanState, appendIndex func(string)) {
	if cols.op >= 0 && cols.op < len(parts) {
		op := stripPlanTreePrefix(parts[cols.op])
		if op != "" {
			if state.firstOp == "" {
				state.firstOp = op
			}
			if state.scanOp == "" && isScanLikeOperator(strings.ToUpper(op)) {
				state.scanOp = op
			}
		}
	}
	if cols.rows >= 0 && cols.rows < len(parts) {
		if n, ok := parseEstimatedRowCount(parts[cols.rows]); ok && n > fact.EstimatedRows {
			fact.EstimatedRows = n
		}
	}
	if cols.cost >= 0 && cols.cost < len(parts) && fact.EstimatedCost == 0 {
		if c, err := strconv.ParseFloat(strings.TrimSpace(parts[cols.cost]), 64); err == nil && c > 0 {
			fact.EstimatedCost = c
		}
	}
	if cols.name >= 0 && cols.name < len(parts) {
		if idxName := extractOceanBaseIndexName(parts[cols.name]); idxName != "" {
			appendIndex(idxName)
		}
	}
}

func splitPipeTableLine(line string) []string {
	trimmed := strings.TrimSpace(line)
	trimmed = strings.TrimPrefix(trimmed, "|")
	trimmed = strings.TrimSuffix(trimmed, "|")
	return strings.Split(trimmed, "|")
}

func isOceanBaseSeparatorLine(line string) bool {
	for _, r := range line {
		if r != '=' && r != '-' && r != '+' && r != ' ' {
			return false
		}
	}
	return len(line) > 0
}

// extractOceanBaseIndexName extracts the index name from an OceanBase NAME column cell
// formatted as "table_name(index_name)" or "table_name(index_name,Reverse)".
// Bare table names without parentheses return "" so table identifiers are never added to IndexNames.
func extractOceanBaseIndexName(nameCell string) string {
	nameCell = strings.TrimSpace(nameCell)
	open := strings.IndexByte(nameCell, '(')
	close := strings.LastIndexByte(nameCell, ')')
	if open <= 0 || close <= open+1 {
		return ""
	}
	inside := strings.TrimSpace(nameCell[open+1 : close])
	if comma := strings.IndexByte(inside, ','); comma >= 0 {
		inside = strings.TrimSpace(inside[:comma])
	}
	if inside == "" || strings.ContainsAny(inside, " \t()") {
		return ""
	}
	return inside
}
