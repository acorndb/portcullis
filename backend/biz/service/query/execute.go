// execute.go implements the execute_query_select command and cursor page fetching (Q005-Q007):
// single-SELECT safety check -> masking analysis -> dedicated connection cursor -> first page -> encrypted cursor row;
// subsequent pages are read from the in-process live cursor via Owner affinity (no cross-Pod RPC and no query replay).
package query

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"time"

	bizerr "github.com/acorndb/portcullis/backend/internal/errors"

	"github.com/acorndb/portcullis/backend/internal/database"
	"github.com/acorndb/portcullis/backend/internal/models/query"

	databasesvc "github.com/acorndb/portcullis/backend/biz/service/database"
)

// QueryPoolFactory opens a query-purpose connection pool (used by tests to inject faults or proxies;
// returns (adapter, pool)).
type QueryPoolFactory func(ctx context.Context, ds *databasesvc.DatabaseModel, timeoutMS int) (database.Adapter, *database.PurposePool, error)

// absoluteCursorLifetime is the maximum absolute lifetime of a cursor (fixed at 6 hours by contract; 000003 CHECK).
const absoluteCursorLifetime = 6 * time.Hour

// liveCursor represents an in-process live cursor (Pod-affine; loss results in CURSOR_EXPIRED without replay;
// mu serializes concurrent page fetches for the same token since a single cursor/connection cannot be read concurrently).
type liveCursor struct {
	mu              sync.Mutex
	adapter         database.Adapter
	pool            *database.PurposePool
	cursor          *database.SelectCursor
	rowID           int64
	executionID     int64
	sessionID       int64
	dsID            int64
	tokenHash       string
	columnNames     []string
	colTypes        []string
	defaultPageSize int
	rowsRead        int
	maxDisplayRows  int
	expiresAt       time.Time
	absolute        time.Time
	lastAccessed    time.Time
}

// ExecuteSelectInput holds parameters for executing a SELECT query.
type ExecuteSelectInput struct {
	Actor      Actor
	SessionID  int64
	DatabaseID int64
	SchemaName string
	SQL        string
	TimeoutMS  int
	PageSize   int
}

// QueryResultPageView conforms to the OpenAPI QueryResultPage schema.
type QueryResultPageView struct {
	ExecutionID int64          `json:"execution_id"`
	Columns     []ResultColumn `json:"columns"`
	Rows        [][]any        `json:"rows"`
	Page        PageInfo       `json:"page"`
	ElapsedMS   int            `json:"elapsed_ms,omitempty"`
}

type ResultColumn struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type PageInfo struct {
	NextCursor *string `json:"next_cursor"`
	HasMore    bool    `json:"has_more"`
}

// failureRecorder records a terminal failure state and its query event.
type failureRecorder func(state string, code int, name, detail string)

// selectCursorHandle groups the dedicated pool/cursor resources opened for a first-page fetch.
type selectCursorHandle struct {
	adapter database.Adapter
	pool    *database.PurposePool
	cursor  *database.SelectCursor
}

// executeSelectLimits holds the resolved timeout and page-size limits of a SELECT execution.
type executeSelectLimits struct {
	timeoutMS         int
	maxResultRows     int
	effectivePageSize int
}

// ExecuteSelect executes a SELECT query and returns the first page (Query Safety Check is inlined
// with no separate check endpoint; results are never persisted, while cursor metadata is stored encrypted).
func (s *Services) ExecuteSelect(ctx context.Context, in ExecuteSelectInput) (*QueryResultPageView, error) {
	session, err := s.authorizeExecuteSelect(ctx, in)
	if err != nil {
		return nil, err
	}
	limits, err := s.resolveExecuteSelectLimits(ctx, in)
	if err != nil {
		return nil, err
	}
	// 4. Query Safety Check (semicolon-separated SELECT batch, F-Q-001: allows sequential execution
	// of multiple statements with strict per-statement classification, returning the result set of the final statement;
	// dialect follows the datasource compatibility mode).
	dsRow, err := s.loadDatabaseRow(ctx, in.DatabaseID)
	if err != nil {
		return nil, err
	}
	postgres := dsRow.CompatibilityMode == "postgresql"
	stmts, verr := query.CheckSelectBatch(in.SQL, postgres)
	if verr != nil {
		return nil, verr
	}
	// 6. Persist execution row first (in running state; SQL payload sealed with AEAD + dual HMACs).
	started := s.now()
	execID, insErr := s.insertExecution(ctx, session, in, dsRow.ID, postgres)
	if insErr != nil {
		return nil, insErr
	}
	finish := func(state string, code int, name, detail string) {
		s.finishWithEvent(ctx, execID, in.Actor, state, code, name, detail)
	}
	// 7. Open dedicated pool + cursor and fetch the first page.
	h, err := s.openSelectCursor(ctx, dsRow, stmts, in, limits, finish)
	if err != nil {
		return nil, err
	}
	adapter, pool, cur := h.adapter, h.pool, h.cursor
	page, err := s.fetchFirstPage(ctx, h, finish)
	if err != nil {
		return nil, err
	}
	columnNames := pageColumnNames(page.Columns)
	// 9. Post-fetch guard: if a revocation, close, or expiration raced with execution, discard the result without returning it to the client.
	if guard := s.postFetchGuard(ctx, session); guard != nil {
		s.dropLive(adapter, pool, cur)
		finish("cancelled", int(guard.Code), guard.Name, "")
		return nil, guard
	}
	elapsed := int(time.Since(started).Milliseconds())
	if len(page.Rows) >= limits.maxResultRows && !(in.PageSize == 1 && limits.maxResultRows == 1) {
		page.Rows = page.Rows[:limits.maxResultRows]
		page.HasMore = false
		page.NextCursor = ""
	}
	rows := pageRows(page.Rows)
	// Column types: inferred from the first row of the first page (defaults to "string" for empty results or nil values).
	colTypes := inferColumnTypes(columnNames, page.Rows)
	var nextToken string
	if page.HasMore {
		token, tokErr := newCursorToken()
		if tokErr != nil {
			s.dropLive(adapter, pool, cur)
			s.finishWithEvent(ctx, execID, in.Actor, "failed", 1012, "SYSTEM_CAPACITY_EXHAUSTED")
			return nil, bizerr.SystemCapacityExhausted()
		}
		nextToken = token
	}
	// 10. Persist terminal execution state + cursor row + event + audit in a
	// single MySQL transaction (N1: rollback on failure leaves no orphan cursor
	// row, discards the fetched first page, and returns the error to the client).
	rowID, txErr := s.commitSelectFirstPage(ctx, execID, session, in, cur, nextToken, page.HasMore, rows)
	if txErr != nil {
		s.dropLive(adapter, pool, cur)
		// Reconciliation fallback: record failure if the terminal state transaction fails (without returning side effects).
		s.finishWithEvent(ctx, execID, in.Actor, "failed", 1012, "SYSTEM_CAPACITY_EXHAUSTED")
		return nil, bizerr.SystemCapacityExhausted()
	}
	if page.HasMore {
		s.registryAdd(&liveCursor{
			adapter: adapter, pool: pool, cursor: cur, rowID: rowID,
			executionID: execID, sessionID: session.ID, dsID: in.DatabaseID,
			tokenHash: hashToken(nextToken), columnNames: columnNames,
			colTypes:        colTypes,
			defaultPageSize: limits.effectivePageSize,
			rowsRead:        len(rows),
			maxDisplayRows:  limits.maxResultRows,
			expiresAt:       s.now().Add(s.cursorIdle), absolute: s.now().Add(absoluteCursorLifetime),
		})
	} else {
		s.dropLive(adapter, pool, cur)
	}
	view := &QueryResultPageView{
		ExecutionID: execID, Rows: rows,
		Page: PageInfo{HasMore: page.HasMore}, ElapsedMS: elapsed,
		Columns: resultColumns(columnNames, colTypes),
	}
	if nextToken != "" {
		view.Page.NextCursor = &nextToken
	}
	return view, nil
}

// authorizeExecuteSelect validates the Session ownership and capability state for a SELECT execution.
func (s *Services) authorizeExecuteSelect(ctx context.Context, in ExecuteSelectInput) (*query.QuerySessionModel, error) {
	// 1. Session usability check (including lazy terminal state advancement).
	session, err := s.ensureSessionUsable(ctx, in.SessionID)
	if err != nil {
		return nil, err
	}
	if session.UserIDSnapshot != in.Actor.UserID {
		return nil, bizerr.NotFound()
	}
	// 2. Capability row: frozen scope + lazy state resolution.
	cap, err := s.refreshCapability(ctx, in.SessionID, in.DatabaseID)
	if err != nil {
		return nil, err
	}
	if !cap.CanQuery {
		return nil, bizerr.QueryDatabaseNotGranted()
	}
	switch query.CapabilityState(cap.State) {
	case query.CapIdentity:
		return nil, bizerr.QueryDatabaseNotGranted()
	case query.CapUnavailable:
		return nil, datasourceUnavailable()
	}
	return session, nil
}

// resolveExecuteSelectLimits resolves the timeout, result row cap, and effective page size for a SELECT execution.
func (s *Services) resolveExecuteSelectLimits(ctx context.Context, in ExecuteSelectInput) (executeSelectLimits, error) {
	// 3. Timeout (1..300000 ms; default 30s; Q005 imposes no total row, byte, or query count limits).
	settings := s.loadQuerySettings(ctx)
	timeoutMS := in.TimeoutMS
	if timeoutMS == 0 {
		timeoutMS = settings.DefaultTimeoutMS
	}
	if timeoutMS < 1 || timeoutMS > 300000 {
		return executeSelectLimits{}, bizerr.QueryTimeoutOutOfRange()
	}
	maxResultRows := settings.MaxResultRows
	if maxResultRows <= 0 {
		maxResultRows = 1000
	}
	pageSize := in.PageSize
	if pageSize == 0 {
		pageSize = 500
	}
	if pageSize < 1 || pageSize > 5000 {
		return executeSelectLimits{}, bizerr.Validation()
	}
	effectivePageSize := pageSize
	if effectivePageSize > maxResultRows {
		effectivePageSize = maxResultRows
	}
	if in.SchemaName == "" || len(in.SchemaName) > 128 {
		return executeSelectLimits{}, bizerr.Validation()
	}
	return executeSelectLimits{
		timeoutMS:         timeoutMS,
		maxResultRows:     maxResultRows,
		effectivePageSize: effectivePageSize,
	}, nil
}

// openSelectCursor opens the dedicated query pool and select cursor, recording terminal failures through finish.
func (s *Services) openSelectCursor(
	ctx context.Context,
	dsRow *databasesvc.DatabaseModel,
	stmts []string,
	in ExecuteSelectInput,
	limits executeSelectLimits,
	finish failureRecorder,
) (*selectCursorHandle, error) {
	adapter, pool, err := s.openQueryPool(ctx, dsRow, limits.timeoutMS)
	if err != nil {
		if errors.Is(err, errQueryPoolBusy) {
			// SEC-0027: global pool budget backpressure -- return structured "system busy" (1012 family)
			// rather than masquerading as datasource unavailable.
			finish("failed", int(bizerr.CodeSystemCapacityExhausted), "SYSTEM_CAPACITY_EXHAUSTED", "")
			return nil, bizerr.SystemCapacityExhausted()
		}
		finish("failed", 3010, "DATABASE_UNAVAILABLE", "")
		return nil, datasourceUnavailable()
	}
	cur, err := adapter.OpenSelectCursor(ctx, pool, database.OpenCursorOptions{
		StatementSQL: stmts[len(stmts)-1], PriorStatements: stmts[:len(stmts)-1],
		SchemaName: in.SchemaName, PageSize: limits.effectivePageSize,
	})
	if err != nil {
		_ = pool.Close()
		if isAdapterRejection(err) {
			finish("failed", 4007, "QUERY_ONLY_SINGLE_SELECT", "")
			return nil, bizerr.QueryOnlySingleSelect()
		}
		if isTimeout(ctx, err) {
			finish("timed_out", 4009, "QUERY_TIMEOUT", "")
			return nil, bizerr.QueryTimeout()
		}
		detail := adapterDetail(err)
		finish("failed", 4011, "QUERY_STATEMENT_REJECTED", detail)
		return nil, statementRejectedWith(detail)
	}
	return &selectCursorHandle{adapter: adapter, pool: pool, cursor: cur}, nil
}

// fetchFirstPage fetches the first page from the cursor, dropping live resources on failure.
func (s *Services) fetchFirstPage(ctx context.Context, h *selectCursorHandle, finish failureRecorder) (*database.QueryPage, error) {
	page, err := h.adapter.FetchCursorPage(ctx, h.pool, h.cursor, 0)
	if err != nil {
		s.dropLive(h.adapter, h.pool, h.cursor)
		if errors.Is(err, database.ErrPageBudgetExceeded) {
			// SEC-0027: single row exceeds page byte budget -- cursor is already terminated; conclude with a
			// structured capacity error (1012 family) without returning the oversized row to the frontend.
			finish("failed", int(bizerr.CodeSystemCapacityExhausted), "SYSTEM_CAPACITY_EXHAUSTED", "single_row_page_budget_exceeded")
			return nil, bizerr.SystemCapacityExhausted()
		}
		if isTimeout(ctx, err) {
			finish("timed_out", 4009, "QUERY_TIMEOUT", "")
			return nil, bizerr.QueryTimeout()
		}
		detail := adapterDetail(err)
		finish("failed", 4011, "QUERY_STATEMENT_REJECTED", detail)
		return nil, statementRejectedWith(detail)
	}
	return page, nil
}

// commitSelectFirstPage persists the terminal execution state, cursor row (when more pages remain), event, and audit
// in a single MySQL transaction; it returns the inserted cursor row ID (0 when there is no continuation).
func (s *Services) commitSelectFirstPage(
	ctx context.Context,
	execID int64,
	session *query.QuerySessionModel,
	in ExecuteSelectInput,
	cur *database.SelectCursor,
	nextToken string,
	hasMore bool,
	rows [][]any,
) (int64, error) {
	var rowID int64
	txErr := s.DB.Transaction(ctx, func(tx *query.Tx) error {
		if hasMore {
			state := sealedCursorState{
				Handle: cur.Handle(), ExecutionID: execID,
				SessionID: session.ID, DatabaseID: in.DatabaseID,
			}
			var insErr error
			rowID, insErr = s.insertCursorRowTx(ctx, tx, nextToken, &state, s.now())
			if insErr != nil {
				return insErr
			}
		}
		if ferr := s.finishExecutionTx(ctx, tx, execID, "succeeded", 0, ""); ferr != nil {
			return ferr
		}
		if eerr := s.emitQueryEvent(ctx, tx, EventExecCompleted, "query-executions/"+strconv.FormatInt(execID, 10), in.Actor,
			map[string]any{"execution_id": execID, "rows_first_page": len(rows)}); eerr != nil {
			return eerr
		}
		return s.Recorder.Audit(ctx, tx.DB(), auditInput(in.Actor, "query.execution_completed",
			"query_executions", execID, "execute", "succeeded"))
	})
	return rowID, txErr
}

// FetchPage reads the next page from a cursor (Owner Pod affinity; validates Session, Grant, capability,
// and purpose on every page; export requires can_export and records an audit event).
func (s *Services) FetchPage(ctx context.Context, in FetchPageInput) (*QueryResultPageView, error) {
	if err := validateFetchPageInput(in); err != nil {
		return nil, err
	}
	tokenHash := hashToken(in.CursorToken)
	row, now, err := s.loadFetchCursorRow(ctx, tokenHash)
	if err != nil {
		return nil, err
	}
	live, session, err := s.resolveFetchState(ctx, in, row, tokenHash)
	if err != nil {
		return nil, err
	}
	if err := s.authorizeFetchPage(ctx, in, live); err != nil {
		return nil, err
	}
	if err := s.renewCursorIdle(ctx, row, tokenHash, now); err != nil {
		return nil, err
	}
	page, exhausted, err := s.fetchLivePage(ctx, in, live, row, tokenHash)
	if err != nil {
		return nil, err
	}
	if exhausted != nil {
		return exhausted, nil
	}
	// M5: post-fetch guard (symmetric with ExecuteSelect): if revocation, relinquish, close, or expiration
	// occurred during the fetch window, discard the page without returning it to the frontend.
	if guard := s.postFetchGuard(ctx, session); guard != nil {
		s.detachEntry(live)
		s.expireCursorRow(ctx, row.ID)
		return nil, guard
	}
	rows := pageRows(page.Rows)
	streamed := int64(len(rows))
	if page.HasMore {
		if err := s.DB.IncrementCursorPage(ctx, row.ID); err != nil {
			return nil, err
		}
	} else {
		s.terminateEntry(live)
		s.expireCursorRow(ctx, row.ID)
	}
	if err := s.DB.AddExecutionStreamedRows(ctx, in.ExecutionID, streamed); err != nil {
		return nil, err
	}
	if page.HasMore {
		s.registryTouch(tokenHash, s.now())
	}
	view := &QueryResultPageView{
		ExecutionID: in.ExecutionID,
		Rows:        rows,
		Page:        PageInfo{HasMore: page.HasMore},
		Columns:     resultColumns(live.columnNames, live.colTypes),
	}
	if page.NextCursor != "" {
		// Keep using the live cursor handle as the continuation token (do not issue a new token).
		t := in.CursorToken
		view.Page.NextCursor = &t
	}
	return view, nil
}

// validateFetchPageInput validates the cursor fetch purpose and page size override.
func validateFetchPageInput(in FetchPageInput) error {
	if in.Purpose != "display" && in.Purpose != "export" {
		return bizerr.Validation()
	}
	if in.PageSize < 0 || in.PageSize > 5000 {
		return bizerr.Validation()
	}
	return nil
}

// loadFetchCursorRow loads the cursor metadata row and rejects consumed, expired, or non-Owner rows.
func (s *Services) loadFetchCursorRow(ctx context.Context, tokenHash string) (*query.QueryCursorModel, time.Time, error) {
	row, err := s.DB.FindCursorByTokenHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, query.ErrNotFound) {
			return nil, time.Time{}, bizerr.QueryCursorInvalid()
		}
		return nil, time.Time{}, err
	}
	now := s.now()
	if row.ConsumedAt != nil || !row.ExpiresAt.After(now) || !row.AbsoluteExpiresAt.After(now) {
		s.expireCursorRow(ctx, row.ID)
		s.registryDrop(tokenHash)
		return nil, time.Time{}, bizerr.CursorExpired()
	}
	if row.OwnerInstanceID != s.instance {
		// Non-Owner Pod: never replay the query (contract owner_loss); the affinity cookie is repaired
		// at the L7 routing layer since this Pod holds no live cursor to continue.
		return nil, time.Time{}, bizerr.CursorExpired()
	}
	return row, now, nil
}

// resolveFetchState resolves the live cursor entry, validates execution/session ownership, and refreshes LRU activity.
func (s *Services) resolveFetchState(
	ctx context.Context,
	in FetchPageInput,
	row *query.QueryCursorModel,
	tokenHash string,
) (*liveCursor, *query.QuerySessionModel, error) {
	live := s.registryGet(tokenHash)
	if live == nil {
		s.expireCursorRow(ctx, row.ID)
		return nil, nil, bizerr.CursorExpired()
	}
	if live.executionID != in.ExecutionID || live.executionID != row.ExecutionID {
		return nil, nil, bizerr.QueryCursorInvalid()
	}
	exec, err := s.DB.FindExecution(ctx, in.ExecutionID)
	if err != nil {
		if errors.Is(err, query.ErrNotFound) {
			return nil, nil, bizerr.NotFound()
		}
		return nil, nil, err
	}
	if exec.SessionID != live.sessionID {
		return nil, nil, bizerr.QueryCursorInvalid()
	}
	if in.DatabaseID != 0 && exec.DatabaseID != in.DatabaseID {
		return nil, nil, bizerr.NotFound()
	}
	session, err := s.ensureSessionUsable(ctx, live.sessionID)
	if err != nil {
		s.terminateEntry(live)
		return nil, nil, err
	}
	if session.UserIDSnapshot != in.Actor.UserID {
		return nil, nil, bizerr.NotFound()
	}
	// Refresh LRU activity immediately after ownership/auth checks pass so concurrent idle eviction
	// cannot target this active continuation while capability/audit/DB renewal work runs.
	if !s.registryTouchIf(tokenHash, live, s.now()) {
		s.expireCursorRow(ctx, row.ID)
		return nil, nil, bizerr.CursorExpired()
	}
	return live, session, nil
}

// authorizeFetchPage refreshes the capability state and authorizes/audits export page reads.
func (s *Services) authorizeFetchPage(ctx context.Context, in FetchPageInput, live *liveCursor) error {
	cap, err := s.refreshCapability(ctx, live.sessionID, live.dsID)
	if err != nil {
		return err
	}
	if in.Purpose != "export" {
		return nil
	}
	if !cap.CanExport {
		return bizerr.QueryExportNotGranted()
	}
	return s.Recorder.Audit(ctx, nil, auditInput(in.Actor, "query.export_page_read",
		"query_executions", in.ExecutionID, "export_read", "succeeded"))
}

// renewCursorIdle extends the cursor's idle expiry (capped by the absolute cursor lifetime).
func (s *Services) renewCursorIdle(ctx context.Context, row *query.QueryCursorModel, tokenHash string, now time.Time) error {
	// Renew idle expiration (capped by the absolute cursor lifetime).
	newIdle := now.Add(s.cursorIdle)
	if newIdle.After(row.AbsoluteExpiresAt) {
		newIdle = row.AbsoluteExpiresAt
	}
	if err := s.DB.RenewCursorExpiry(ctx, row.ID, newIdle); err != nil {
		return err
	}
	s.registrySetExpires(tokenHash, newIdle)
	return nil
}

// fetchLivePage fetches a page from the live cursor under its per-entry mutex. It returns an exhausted view when the
// display row cap has already been reached; on fetch failure it terminates the entry and expires the cursor row.
func (s *Services) fetchLivePage(
	ctx context.Context,
	in FetchPageInput,
	live *liveCursor,
	row *query.QueryCursorModel,
	tokenHash string,
) (*database.QueryPage, *QueryResultPageView, error) {
	// M6: serialize concurrent page fetches for the same token via per-entry mutex (a cursor/connection cannot be read concurrently).
	live.mu.Lock()
	if !s.registryTouchIf(tokenHash, live, s.now()) {
		live.mu.Unlock()
		s.expireCursorRow(ctx, row.ID)
		return nil, nil, bizerr.CursorExpired()
	}
	fetchSize, exhausted := displayFetchSize(in, live)
	if exhausted {
		live.mu.Unlock()
		s.terminateEntry(live)
		s.expireCursorRow(ctx, row.ID)
		return nil, &QueryResultPageView{
			ExecutionID: in.ExecutionID,
			Rows:        [][]any{},
			Page:        PageInfo{HasMore: false},
			Columns:     resultColumns(live.columnNames, live.colTypes),
		}, nil
	}
	page, err := live.adapter.FetchCursorPage(ctx, live.pool, live.cursor, fetchSize)
	if err == nil {
		updateLiveCursorAfterFetch(in, live, page)
	}
	live.mu.Unlock()
	if err != nil {
		s.terminateEntry(live)
		s.expireCursorRow(ctx, row.ID)
		return nil, nil, mapCursorFetchError(ctx, err)
	}
	return page, nil, nil
}

// displayFetchSize computes the page size for the next fetch and reports whether the display row cap is exhausted.
func displayFetchSize(in FetchPageInput, live *liveCursor) (int, bool) {
	fetchSize := in.PageSize
	if in.Purpose != "display" || live.maxDisplayRows <= 0 {
		return fetchSize, false
	}
	remaining := live.maxDisplayRows - live.rowsRead
	if remaining <= 0 {
		return 0, true
	}
	effective := fetchSize
	if effective == 0 {
		effective = live.defaultPageSize
	}
	if effective > remaining {
		fetchSize = remaining
	}
	return fetchSize, false
}

// updateLiveCursorAfterFetch persists a successful fetch's page size override and display row accounting.
func updateLiveCursorAfterFetch(in FetchPageInput, live *liveCursor, page *database.QueryPage) {
	if in.PageSize > 0 {
		live.defaultPageSize = in.PageSize
	}
	if in.Purpose != "display" {
		return
	}
	live.rowsRead += len(page.Rows)
	if live.maxDisplayRows > 0 && live.rowsRead >= live.maxDisplayRows {
		page.HasMore = false
		page.NextCursor = ""
	}
}

// pageColumnNames extracts the column names from a query page.
func pageColumnNames(cols []database.QueryColumn) []string {
	names := make([]string, 0, len(cols))
	for _, c := range cols {
		names = append(names, c.Name)
	}
	return names
}

// resultColumns builds the view columns, defaulting missing inferred types to "string".
func resultColumns(names, colTypes []string) []ResultColumn {
	cols := make([]ResultColumn, 0, len(names))
	for i, n := range names {
		t := "string"
		if i < len(colTypes) {
			t = colTypes[i]
		}
		cols = append(cols, ResultColumn{Name: n, Type: t})
	}
	return cols
}
