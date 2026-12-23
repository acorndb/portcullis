// restorer.go implements dialect lexical/syntactic boundary validation, authorized object checks,
// parameter binding completeness verification, and token-stream structured restoration for
// model-generated anonymized SQL (strictly prohibiting global string replacement).
package privacy

import (
	"sort"
	"strings"

	bizerr "github.com/acorndb/portcullis/backend/internal/errors"

	domain "github.com/acorndb/portcullis/backend/internal/models/assistant"
	"github.com/acorndb/portcullis/backend/internal/models/review/fingerprint"
	revprivacy "github.com/acorndb/portcullis/backend/internal/models/review/privacy"
)

// ValidateAndRestoreSQL parses the model-returned anonymized SQL according to the target dialect,
// verifies single-statement boundaries, allowed v1 statement kinds, authorized object token mappings,
// and parameter placeholder bindings, and restores it into executable SQL via the token stream.
func ValidateAndRestoreSQL(
	session *TurnPrivacySession,
	anonymizedSQL string,
	profile fingerprint.Profile,
	outputLocale ...string,
) (*RestorationResult, error) {
	if session == nil || session.IsReleased() {
		return nil, bizerr.AssistantSQLRestorationInvalid("privacy_session_unavailable")
	}
	toks, stmtKind, riskCat, err := parseSingleAllowedStatement(anonymizedSQL, profile)
	if err != nil {
		return nil, err
	}
	anonScope := collectAnonDeclaredScope(toks, stmtKind)

	// 3. Scan and structurally restore the token stream (recognizing :val_<type>_<n> combinations and object tokens).
	outTokens, referencedTables, hasWhereClause, hasSelectStar, err := restoreAnonTokenStream(session, toks, stmtKind, anonScope, profile)
	if err != nil {
		return nil, err
	}

	restoredSQL := formatTokenStreamSQL(outTokens)

	// 4. Secondary lexical and statement boundary re-verification: ensure the restored SQL remains a single statement of the same kind without syntax escape.
	if err := reverifyRestoredAnonSQL(restoredSQL, profile, stmtKind); err != nil {
		return nil, err
	}

	// 5. At least one authorized table must be referenced.
	if len(referencedTables) == 0 {
		return nil, bizerr.AssistantSQLRestorationInvalid("no_authorized_table_referenced")
	}

	warnings := collectSemanticWarnings(stmtKind, hasWhereClause, hasSelectStar, firstLocaleArg(outputLocale))

	return &RestorationResult{
		RestoredSQL:      restoredSQL,
		StatementKind:    stmtKind,
		RiskCategory:     riskCat,
		ReferencedTables: sortedTableNames(referencedTables),
		SemanticWarnings: warnings,
	}, nil
}

func restoreAnonTokenStream(
	session *TurnPrivacySession,
	toks []fingerprint.Token,
	stmtKind domain.StatementKind,
	anonScope *anonScopeAnalysis,
	profile fingerprint.Profile,
) (outTokens []string, referencedTables map[string]struct{}, hasWhereClause, hasSelectStar bool, err error) {
	referencedTables = make(map[string]struct{})
	for i := 0; i < len(toks); i++ {
		t := toks[i]

		// Check for forbidden out-of-scope clauses such as INTO OUTFILE / INTO DUMPFILE.
		if t.IsWord("where") {
			hasWhereClause = true
		}
		if t.IsPunct("*") && i > 0 && toks[i-1].IsWord("select") {
			hasSelectStar = true
		}
		if t.IsWord("into") && i+1 < len(toks) && (toks[i+1].IsWord("outfile") || toks[i+1].IsWord("dumpfile")) {
			return nil, nil, false, false, bizerr.AssistantSQLRestorationInvalid("into_outfile_forbidden")
		}

		// Handle :val_<kind>_<n> placeholders (the lexer may split into ":" + "val_str_1" or TokParam ":val_str_1").
		if t.IsPunct(":") {
			lit, err := restoreAnonColonPlaceholder(session, toks, i, profile)
			if err != nil {
				return nil, nil, false, false, err
			}
			outTokens = append(outTokens, lit)
			i++ // Skip the placeholder name token.
			continue
		}

		tok, err := restoreAnonToken(session, toks, i, anonScope, referencedTables, profile)
		if err != nil {
			return nil, nil, false, false, err
		}
		outTokens = append(outTokens, tok)
	}
	return outTokens, referencedTables, hasWhereClause, hasSelectStar, nil
}

func restoreAnonToken(
	session *TurnPrivacySession,
	toks []fingerprint.Token,
	idx int,
	anonScope *anonScopeAnalysis,
	referencedTables map[string]struct{},
	profile fingerprint.Profile,
) (string, error) {
	t := toks[idx]
	switch t.Kind {
	case fingerprint.TokParam:
		return restoreAnonParamToken(session, profile, t.Text)
	case fingerprint.TokString, fingerprint.TokDollarString:
		// The model must not emit unbound string literals unless the literal itself is a :val_<type>_<n> placeholder.
		return restoreAnonStringToken(session, profile, t.Text)
	case fingerprint.TokNumber:
		// Allow small structural integers (e.g., LIMIT 1, COUNT(1), VARCHAR(64), DECIMAL(10,2), 0, 1).
		if isAllowedStructuralNumber(t.Text, toks, idx) {
			return t.Text, nil
		}
		return "", bizerr.AssistantSQLRestorationInvalid("unparameterized_number_literal_forbidden")
	case fingerprint.TokQuotedIdent:
		return restoreAnonQuotedIdent(session, toks, idx, t, anonScope, referencedTables, profile)
	case fingerprint.TokWord:
		return restoreAnonWordToken(session, toks, idx, t, anonScope, referencedTables, profile)
	case fingerprint.TokPunct:
		if t.Text == "?" {
			return "", bizerr.AssistantSQLRestorationInvalid("unbound_question_mark_parameter")
		}
		return t.Text, nil
	default:
		return "", bizerr.AssistantSQLRestorationInvalid("unsupported_token_kind")
	}
}

func restoreAnonColonPlaceholder(session *TurnPrivacySession, toks []fingerprint.Token, idx int, profile fingerprint.Profile) (string, error) {
	if idx+1 >= len(toks) || toks[idx+1].Kind != fingerprint.TokWord {
		return "", bizerr.AssistantSQLRestorationInvalid("malformed_parameter_placeholder")
	}
	phName := strings.ToLower(toks[idx+1].Text)
	if !valPlaceholderRe.MatchString(phName) {
		return "", bizerr.AssistantSQLRestorationInvalid("unknown_parameter_placeholder:" + phName)
	}
	fullPh := ":" + phName
	return restoreBoundPlaceholder(session, profile, fullPh, fullPh)
}

func restoreBoundPlaceholder(session *TurnPrivacySession, profile fingerprint.Profile, lookupKey, displayName string) (string, error) {
	bound, ok := session.LookupValue(lookupKey)
	if !ok {
		return "", bizerr.AssistantSQLRestorationInvalid("unbound_parameter_placeholder:" + displayName)
	}
	return formatSafeLiteral(bound, profile)
}

func restoreAnonParamToken(session *TurnPrivacySession, profile fingerprint.Profile, text string) (string, error) {
	ph := strings.ToLower(text)
	if !strings.HasPrefix(ph, ":val_") {
		return "", bizerr.AssistantSQLRestorationInvalid("unbound_positional_parameter:" + ph)
	}
	return restoreBoundPlaceholder(session, profile, ph, ph)
}

func restoreAnonStringToken(session *TurnPrivacySession, profile fingerprint.Profile, text string) (string, error) {
	trimmedLit := strings.TrimSpace(text)
	if !strings.HasPrefix(strings.ToLower(trimmedLit), ":val_") {
		return "", bizerr.AssistantSQLRestorationInvalid("unparameterized_string_literal_forbidden")
	}
	return restoreBoundPlaceholder(session, profile, strings.ToLower(trimmedLit), trimmedLit)
}

func restoreAnonQuotedIdent(
	session *TurnPrivacySession,
	toks []fingerprint.Token,
	idx int,
	t fingerprint.Token,
	anonScope *anonScopeAnalysis,
	referencedTables map[string]struct{},
	profile fingerprint.Profile,
) (string, error) {
	ident, _ := rawIdentName(t)
	low := strings.ToLower(strings.TrimSpace(ident))
	if revprivacy.AnonTokenPattern.MatchString(low) {
		return restoreAnonObjectIdentifier(session, toks, idx, low, ident, anonScope, referencedTables, profile)
	}
	if anonScope.isAllowedLocalIdentifier(toks, idx, low) {
		return quoteIdentifierForProfile(ident, profile), nil
	}
	return "", bizerr.AssistantSQLRestorationInvalid("unmapped_quoted_identifier_forbidden")
}

func restoreAnonWordToken(
	session *TurnPrivacySession,
	toks []fingerprint.Token,
	idx int,
	t fingerprint.Token,
	anonScope *anonScopeAnalysis,
	referencedTables map[string]struct{},
	profile fingerprint.Profile,
) (string, error) {
	low := strings.ToLower(t.Text)
	if revprivacy.AnonTokenPattern.MatchString(low) {
		return restoreAnonObjectIdentifier(session, toks, idx, low, t.Text, anonScope, referencedTables, profile)
	}
	if valPlaceholderRe.MatchString(low) {
		fullPh := ":" + low
		return restoreBoundPlaceholder(session, profile, fullPh, fullPh)
	}
	if isSQLKeywordForAnon(low, toks, idx) {
		return strings.ToUpper(low), nil
	}
	if anonScope.isAllowedLocalIdentifier(toks, idx, low) {
		return quoteIdentifierForProfile(t.Text, profile), nil
	}
	return "", bizerr.AssistantSQLRestorationInvalid("unmapped_identifier_forbidden:" + low)
}

func restoreAnonObjectIdentifier(
	session *TurnPrivacySession,
	toks []fingerprint.Token,
	idx int,
	low, localText string,
	anonScope *anonScopeAnalysis,
	referencedTables map[string]struct{},
	profile fingerprint.Profile,
) (string, error) {
	kind, orig, ok := session.LookupIdentifier(low)
	if !ok {
		if !isReservedAnonObjectToken(low) && anonScope.isAllowedLocalIdentifier(toks, idx, low) {
			return quoteIdentifierForProfile(localText, profile), nil
		}
		return "", bizerr.AssistantSQLRestorationInvalid("unknown_or_unauthorized_object_token:" + low)
	}
	if kind == revprivacy.KindTable {
		referencedTables[orig] = struct{}{}
	}
	return quoteIdentifierForProfile(orig, profile), nil
}

func reverifyRestoredAnonSQL(restoredSQL string, profile fingerprint.Profile, stmtKind domain.StatementKind) error {
	reLex, err := fingerprint.Tokenize([]byte(restoredSQL), profile.Flags())
	if err != nil || len(reLex.Tokens) == 0 {
		return bizerr.AssistantSQLRestorationInvalid("restored_sql_reparse_failed")
	}
	for i, rt := range reLex.Tokens {
		if rt.IsPunct(";") && i != len(reLex.Tokens)-1 {
			return bizerr.AssistantSQLRestorationInvalid("restored_sql_multi_statement_escape")
		}
	}
	reKind, _, err := classifyAllowedStatement(reLex.Tokens)
	if err != nil || reKind != stmtKind {
		return bizerr.AssistantSQLRestorationInvalid("restored_sql_statement_kind_drift")
	}
	return nil
}

func sortedTableNames(set map[string]struct{}) []string {
	tables := make([]string, 0, len(set))
	for tbl := range set {
		tables = append(tables, tbl)
	}
	sort.Strings(tables)
	return tables
}

func newRawScopeResolver(scope RawSQLScope) (*rawScopeResolver, error) {
	authSchema := strings.ToLower(strings.TrimSpace(scope.AuthorizedSchema))
	if authSchema == "" {
		return nil, bizerr.AssistantSQLRestorationInvalid("unauthorized_scope_unavailable")
	}
	preloaded := preloadRawScopeColumns(scope.AllowedColumnsByTable, authSchema)
	return &rawScopeResolver{
		authSchema: authSchema,
		preloaded:  preloaded,
		cache:      make(map[string]map[string]struct{}, len(preloaded)),
		missing:    make(map[string]bool),
		lookup:     scope.LookupTableColumns,
	}, nil
}

func preloadRawScopeColumns(allowed map[string]map[string]map[string]struct{}, authSchema string) map[string]map[string]struct{} {
	preloaded := make(map[string]map[string]struct{})
	if scopeCols, ok := allowed[authSchema]; ok {
		addPreloadedRawScopeTables(preloaded, scopeCols)
		return preloaded
	}
	// Accept case-insensitive keys in AllowedColumnsByTable if caller passed mixed-case schema names.
	for sch, tblMap := range allowed {
		if strings.ToLower(strings.TrimSpace(sch)) != authSchema {
			continue
		}
		addPreloadedRawScopeTables(preloaded, tblMap)
	}
	return preloaded
}

func addPreloadedRawScopeTables(preloaded, tblMap map[string]map[string]struct{}) {
	for tbl, cols := range tblMap {
		tblKey := strings.ToLower(strings.TrimSpace(tbl))
		if tblKey == "" {
			continue
		}
		cset := make(map[string]struct{}, len(cols))
		for c := range cols {
			if cLow := strings.ToLower(strings.TrimSpace(c)); cLow != "" {
				cset[cLow] = struct{}{}
			}
		}
		preloaded[tblKey] = cset
	}
}

// ValidateRawAssistantSQL enforces dialect parse, single-statement boundary, allowed statement kind,
// comment/escape, semantic warning, and fail-closed authorized schema/table/column scope validation
// for SAN ("san") model drafts that already contain raw identifiers and literals.
func ValidateRawAssistantSQL(rawSQL string, profile fingerprint.Profile, scope RawSQLScope, outputLocale ...string) (*RestorationResult, error) {
	resolver, err := newRawScopeResolver(scope)
	if err != nil {
		return nil, err
	}
	toks, stmtKind, riskCat, err := parseSingleAllowedStatement(rawSQL, profile)
	if err != nil {
		return nil, err
	}
	hasWhereClause, hasSelectStar, err := scanRawTokenConstraints(toks)
	if err != nil {
		return nil, err
	}
	referencedTables := make(map[string]struct{})
	if err := validateRawAuthorizedScope(toks, stmtKind, resolver, referencedTables); err != nil {
		return nil, err
	}
	if len(referencedTables) == 0 {
		return nil, bizerr.AssistantSQLRestorationInvalid("no_authorized_table_referenced")
	}
	trimmed, err := reverifyRawSingleStatement(rawSQL, profile, stmtKind)
	if err != nil {
		return nil, err
	}
	tables := make([]string, 0, len(referencedTables))
	for tbl := range referencedTables {
		tables = append(tables, tbl)
	}
	sort.Strings(tables)
	return &RestorationResult{
		RestoredSQL:      trimmed,
		StatementKind:    stmtKind,
		RiskCategory:     riskCat,
		ReferencedTables: tables,
		SemanticWarnings: collectSemanticWarnings(stmtKind, hasWhereClause, hasSelectStar, firstLocaleArg(outputLocale)),
	}, nil
}

func scanRawTokenConstraints(toks []fingerprint.Token) (hasWhereClause, hasSelectStar bool, err error) {
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if t.IsWord("where") {
			hasWhereClause = true
		}
		if t.IsPunct("*") && i > 0 && toks[i-1].IsWord("select") {
			hasSelectStar = true
		}
		if err := checkRawTokenHazard(toks, i); err != nil {
			return false, false, err
		}
	}
	return hasWhereClause, hasSelectStar, nil
}

func checkRawTokenHazard(toks []fingerprint.Token, idx int) error {
	t := toks[idx]
	if t.IsWord("into") && idx+1 < len(toks) && (toks[idx+1].IsWord("outfile") || toks[idx+1].IsWord("dumpfile")) {
		return bizerr.AssistantSQLRestorationInvalid("into_outfile_forbidden")
	}
	if t.IsPunct(":") && idx+1 < len(toks) && toks[idx+1].Kind == fingerprint.TokWord {
		if valPlaceholderRe.MatchString(strings.ToLower(toks[idx+1].Text)) {
			return bizerr.AssistantSQLRestorationInvalid("unbound_parameter_placeholder:" + strings.ToLower(toks[idx+1].Text))
		}
	}
	switch t.Kind {
	case fingerprint.TokParam:
		return bizerr.AssistantSQLRestorationInvalid("unbound_positional_parameter:" + strings.ToLower(t.Text))
	case fingerprint.TokPunct:
		if t.Text == "?" {
			return bizerr.AssistantSQLRestorationInvalid("unbound_question_mark_parameter")
		}
	case fingerprint.TokWord:
		low := strings.ToLower(t.Text)
		if revprivacy.AnonTokenPattern.MatchString(low) {
			return bizerr.AssistantSQLRestorationInvalid("unreplaced_anonymized_token:" + low)
		}
	case fingerprint.TokQuotedIdent, fingerprint.TokString, fingerprint.TokDollarString, fingerprint.TokNumber:
	default:
		return bizerr.AssistantSQLRestorationInvalid("unsupported_token_kind")
	}
	return nil
}

func reverifyRawSingleStatement(rawSQL string, profile fingerprint.Profile, stmtKind domain.StatementKind) (string, error) {
	trimmed := strings.TrimSpace(rawSQL)
	reLex, rerr := fingerprint.Tokenize([]byte(trimmed), profile.Flags())
	if rerr != nil || len(reLex.Tokens) == 0 {
		return "", bizerr.AssistantSQLRestorationInvalid("restored_sql_reparse_failed")
	}
	reToks := reLex.Tokens
	for i, rt := range reToks {
		if rt.IsPunct(";") && i != len(reToks)-1 {
			return "", bizerr.AssistantSQLRestorationInvalid("restored_sql_multi_statement_escape")
		}
	}
	if reToks[len(reToks)-1].IsPunct(";") {
		reToks = reToks[:len(reToks)-1]
	}
	reKind, _, cerr := classifyAllowedStatement(reToks)
	if cerr != nil || reKind != stmtKind {
		return "", bizerr.AssistantSQLRestorationInvalid("restored_sql_statement_kind_drift")
	}
	return trimmed, nil
}

func isValidRawCTEIdent(tok fingerprint.Token) (string, bool) {
	ident, ok := rawIdentName(tok)
	if !ok || (tok.Kind == fingerprint.TokWord && isRawSQLKeyword(strings.ToLower(ident))) {
		return "", false
	}
	return strings.ToLower(ident), true
}

func collectRawCTEDeclarations(toks []fingerprint.Token, st *rawScopeAnalysis) {
	collectCTEDeclarations(toks, st.consumed, st.cteNames, st.cteCols, isValidRawCTEIdent)
}

type rawScopeWalk struct {
	toks                []fingerprint.Token
	stmtKind            domain.StatementKind
	resolver            *rawScopeResolver
	referencedTables    map[string]struct{}
	st                  *rawScopeAnalysis
	createTargetPending bool
	depth               int
	fromClauseAtDepth   map[int]bool
	funcArgDepth        map[int]bool
}

func (w *rawScopeWalk) handleParen(i int) bool {
	t := w.toks[i]
	if t.IsPunct("(") {
		w.depth++
		if i > 0 && w.toks[i-1].Kind == fingerprint.TokWord && isFunctionParenFrom(strings.ToLower(w.toks[i-1].Text)) {
			w.funcArgDepth[w.depth] = true
		}
		return true
	}
	if t.IsPunct(")") {
		delete(w.fromClauseAtDepth, w.depth)
		delete(w.funcArgDepth, w.depth)
		if w.depth > 0 {
			w.depth--
		}
		return true
	}
	return false
}

func (w *rawScopeWalk) updateClauseState(i int, t fingerprint.Token) {
	if t.Kind != fingerprint.TokWord {
		return
	}
	switch strings.ToLower(t.Text) {
	case "from":
		if !w.funcArgDepth[w.depth] {
			w.fromClauseAtDepth[w.depth] = true
		}
	case "where", "group", "having", "order", "limit", "offset", "fetch", "union", "intersect", "except", "set", "values", "returning", "select", "window", "on", "using":
		w.fromClauseAtDepth[w.depth] = false
	case "conflict":
		if i > 0 && w.toks[i-1].IsWord("on") && w.stmtKind == domain.StmtInsert {
			w.st.hasOnConflictUpd = true
		}
	}
}

func (w *rawScopeWalk) tryConsumeLinearDeclaration(i int, t fingerprint.Token) bool {
	if prevIsIndexContext(w.toks, i) {
		if ident, ok := rawIdentName(t); ok && !(t.Kind == fingerprint.TokWord && isRawSQLKeyword(strings.ToLower(ident))) {
			w.st.indexNames[strings.ToLower(ident)] = true
			w.st.consumed[i] = true
			return true
		}
	}
	if i > 0 && w.toks[i-1].IsWord("constraint") {
		if ident, ok := rawIdentName(t); ok {
			w.st.constraintNames[strings.ToLower(ident)] = true
			w.st.consumed[i] = true
			return true
		}
	}
	return false
}

func (w *rawScopeWalk) tryConsumeAlterColumn(i int) {
	if w.stmtKind != domain.StmtAlterTable || w.depth != 0 {
		return
	}
	if colIdx, colName, ok := detectAlterNewColumnDecl(w.toks, i); ok {
		w.st.ddlNewCols[strings.ToLower(colName)] = true
		w.st.consumed[colIdx] = true
	}
}

func (w *rawScopeWalk) tryConsumeSelectAlias(i int, t fingerprint.Token) {
	if !prevIsAliasContext(w.toks, i) {
		return
	}
	ident, ok := rawIdentName(t)
	if !ok || (t.Kind == fingerprint.TokWord && isRawSQLKeyword(strings.ToLower(ident))) {
		return
	}
	if w.stmtKind == domain.StmtCreateTable && t.IsWord("select") {
		return
	}
	w.st.selectAliases[strings.ToLower(ident)] = true
	w.st.consumed[i] = true
}

func (w *rawScopeWalk) processToken(i int) (int, error) {
	t := w.toks[i]
	if w.tryConsumeLinearDeclaration(i, t) {
		return i + 1, nil
	}
	tableCtx := isRawTablePosition(w.toks, i, w.stmtKind, w.fromClauseAtDepth[w.depth], w.funcArgDepth[w.depth])
	if tableCtx {
		if t.Kind == fingerprint.TokWord && isRawSQLKeyword(strings.ToLower(t.Text)) {
			return i + 1, nil
		}
		nextIdx, handled, err := consumeAndAuthorizeTableRef(w.toks, i, w.stmtKind, &w.createTargetPending, w.resolver, w.referencedTables, w.st)
		if err != nil {
			return i + 1, err
		}
		if handled {
			return nextIdx, nil
		}
	}
	// Record ALTER TABLE new column declarations: ADD [COLUMN] [IF NOT EXISTS] <new_col> / RENAME [COLUMN] <old> TO <new>
	w.tryConsumeAlterColumn(i)
	// Record SELECT / expression aliases (<expr> AS <alias>). Table aliases are handled by consumeAndAuthorizeTableRef.
	w.tryConsumeSelectAlias(i, t)
	return i + 1, nil
}

func collectRawTablesAndDeclarations(
	toks []fingerprint.Token,
	stmtKind domain.StatementKind,
	resolver *rawScopeResolver,
	referencedTables map[string]struct{},
	st *rawScopeAnalysis,
) error {
	w := &rawScopeWalk{
		toks:                toks,
		stmtKind:            stmtKind,
		resolver:            resolver,
		referencedTables:    referencedTables,
		st:                  st,
		createTargetPending: stmtKind == domain.StmtCreateTable,
		fromClauseAtDepth:   make(map[int]bool),
		funcArgDepth:        make(map[int]bool),
	}

	for i := 0; i < len(toks); i++ {
		if w.handleParen(i) {
			continue
		}
		w.updateClauseState(i, toks[i])
		if st.consumed[i] {
			continue
		}
		nextIdx, err := w.processToken(i)
		if err != nil {
			return err
		}
		i = nextIdx - 1
	}

	if stmtKind == domain.StmtCreateTable {
		collectCreateTableNewColumns(toks, st)
	}
	if st.hasOnConflictUpd && st.insertTargetCols != nil {
		st.tableAliases["excluded"] = st.insertTargetCols
	}
	return nil
}

func collectCreateTableNewColumns(toks []fingerprint.Token, st *rawScopeAnalysis) {
	inCols := false
	expectCol := false
	depth := 0
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if !inCols {
			if t.IsWord("as") || t.IsWord("select") {
				return
			}
			if t.IsPunct("(") {
				inCols = true
				expectCol = true
				depth = 1
			}
			continue
		}
		if t.IsPunct("(") {
			depth++
			continue
		}
		if t.IsPunct(")") {
			depth--
			if depth <= 0 {
				return
			}
			continue
		}
		if depth == 1 && t.IsPunct(",") {
			expectCol = true
			continue
		}
		if depth == 1 && expectCol {
			expectCol = false
			recordCreateTableColumn(t, i, st)
		}
	}
}

func recordCreateTableColumn(t fingerprint.Token, idx int, st *rawScopeAnalysis) {
	ident, ok := rawIdentName(t)
	if !ok {
		return
	}
	low := strings.ToLower(ident)
	if t.Kind == fingerprint.TokWord && isRawSQLKeyword(low) {
		return
	}
	st.ddlNewCols[low] = true
	st.consumed[idx] = true
}

func verifyRawIdentifiers(toks []fingerprint.Token, authSchema string, st *rawScopeAnalysis) error {
	for i := 0; i < len(toks); i++ {
		if st.consumed[i] {
			continue
		}
		t := toks[i]
		if t.Kind != fingerprint.TokWord && t.Kind != fingerprint.TokQuotedIdent {
			continue
		}

		// Handle 3-part dotted chain (schema.table.column) and 2-part dotted chain (qualifier.column or qualifier.*).
		if i+2 < len(toks) && toks[i+1].IsPunct(".") {
			advance, err := verifyRawQualifiedIdentifier(toks, i, authSchema, st)
			if err != nil {
				return err
			}
			i += advance
			continue
		}
		if err := verifyRawPlainIdentifier(t, st); err != nil {
			return err
		}
	}
	return nil
}

func verifyRawQualifiedIdentifier(toks []fingerprint.Token, i int, authSchema string, st *rawScopeAnalysis) (int, error) {
	if i+4 < len(toks) && toks[i+3].IsPunct(".") && !st.consumed[i+2] && !st.consumed[i+4] {
		return verifyRawThreePartIdentifier(toks, i, authSchema, st)
	}
	return verifyRawTwoPartIdentifier(toks, i, st)
}

func verifyRawThreePartIdentifier(toks []fingerprint.Token, i int, authSchema string, st *rawScopeAnalysis) (int, error) {
	sch, ok1 := rawIdentName(toks[i])
	tbl, ok2 := rawIdentName(toks[i+2])
	if !ok1 || !ok2 {
		return 0, bizerr.AssistantSQLRestorationInvalid("malformed_qualified_identifier")
	}
	schLow := strings.ToLower(sch)
	if schLow != authSchema {
		return 0, bizerr.AssistantSQLRestorationInvalid("unauthorized_schema:" + schLow)
	}
	tblLow := strings.ToLower(tbl)
	cols, ok := st.tableAliases[tblLow]
	if !ok {
		return 0, bizerr.AssistantSQLRestorationInvalid("unauthorized_qualifier:" + schLow + "." + tblLow)
	}
	if !toks[i+4].IsPunct("*") {
		col, ok3 := rawIdentName(toks[i+4])
		if !ok3 {
			return 0, bizerr.AssistantSQLRestorationInvalid("malformed_column_identifier")
		}
		if _, hasCol := cols[strings.ToLower(col)]; !hasCol {
			return 0, bizerr.AssistantSQLRestorationInvalid("unauthorized_column:" + schLow + "." + tblLow + "." + strings.ToLower(col))
		}
	}
	return 4, nil
}

func verifyRawTwoPartIdentifier(toks []fingerprint.Token, i int, st *rawScopeAnalysis) (int, error) {
	qual, ok := rawIdentName(toks[i])
	if !ok {
		return 0, bizerr.AssistantSQLRestorationInvalid("malformed_qualified_identifier")
	}
	qualLow := strings.ToLower(qual)
	if st.cteNames[qualLow] || st.cteAliases[qualLow] {
		return 2, verifyRawCTEColumn(toks[i+2], qualLow, st)
	}
	if st.ddlNewTables[qualLow] {
		return 2, verifyRawDDLColumn(toks[i+2], qualLow, st)
	}
	cols, ok := st.tableAliases[qualLow]
	if !ok {
		return 0, bizerr.AssistantSQLRestorationInvalid("unauthorized_qualifier:" + qualLow)
	}
	return 2, verifyRawTableColumn(toks[i+2], qualLow, cols)
}

func verifyRawCTEColumn(columnTok fingerprint.Token, qualLow string, st *rawScopeAnalysis) error {
	if columnTok.IsPunct("*") {
		return nil
	}
	col, ok := rawIdentName(columnTok)
	if !ok {
		return bizerr.AssistantSQLRestorationInvalid("malformed_column_identifier")
	}
	colLow := strings.ToLower(col)
	_, inActive := st.activeCols[colLow]
	if !inActive && !st.selectAliases[colLow] && !st.cteCols[colLow] {
		return bizerr.AssistantSQLRestorationInvalid("unauthorized_column:" + qualLow + "." + colLow)
	}
	return nil
}

func verifyRawDDLColumn(columnTok fingerprint.Token, qualLow string, st *rawScopeAnalysis) error {
	if columnTok.IsPunct("*") {
		return nil
	}
	col, ok := rawIdentName(columnTok)
	if !ok || !st.ddlNewCols[strings.ToLower(col)] {
		return bizerr.AssistantSQLRestorationInvalid("unauthorized_column:" + qualLow + "." + strings.ToLower(col))
	}
	return nil
}

func verifyRawTableColumn(columnTok fingerprint.Token, qualLow string, cols map[string]struct{}) error {
	if columnTok.IsPunct("*") {
		return nil
	}
	col, ok := rawIdentName(columnTok)
	if !ok {
		return bizerr.AssistantSQLRestorationInvalid("malformed_column_identifier")
	}
	if _, hasCol := cols[strings.ToLower(col)]; !hasCol {
		return bizerr.AssistantSQLRestorationInvalid("unauthorized_column:" + qualLow + "." + strings.ToLower(col))
	}
	return nil
}

func verifyRawPlainIdentifier(tok fingerprint.Token, st *rawScopeAnalysis) error {
	ident, ok := rawIdentName(tok)
	if !ok {
		return bizerr.AssistantSQLRestorationInvalid("malformed_identifier")
	}
	low := strings.ToLower(ident)
	if _, hasCol := st.activeCols[low]; hasCol {
		return nil
	}
	if st.selectAliases[low] || st.cteCols[low] || st.ddlNewCols[low] || st.indexNames[low] || st.constraintNames[low] {
		return nil
	}
	if tok.Kind == fingerprint.TokWord && isRawSQLKeyword(low) {
		return nil
	}
	return bizerr.AssistantSQLRestorationInvalid("unauthorized_or_unknown_identifier:" + low)
}
