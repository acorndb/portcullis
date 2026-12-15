// query.go implements the database-first SQL query surface: metadata reads,
// execution, result paging, cancellation and execution history. The routes
// live under /api/v1/databases/{database_id}; the query session stays internal.
package databases

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/acorndb/portcullis/backend/biz/common/httpapi"
	"github.com/acorndb/portcullis/backend/biz/common/response"
	model "github.com/acorndb/portcullis/backend/biz/model/databases"
	querysvc "github.com/acorndb/portcullis/backend/biz/service/query"
	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
	session "github.com/acorndb/portcullis/backend/internal/session"
	"github.com/acorndb/portcullis/backend/pkg/httpbind"
	"github.com/acorndb/portcullis/backend/pkg/httpctx"
)

func queryActorOf(c *app.RequestContext) querysvc.Actor {
	id := session.FromContext(httpctx.From(c))
	if id == nil {
		return querysvc.Actor{}
	}
	return querysvc.Actor{UserID: id.UserID, Username: id.Username, IsBuiltinAdmin: id.HasAdminAccess()}
}

// queryReady fails closed when the query service is not wired.
func (h *Handler) queryReady(c *app.RequestContext) bool {
	if h.query == nil {
		response.WriteProblem(c, http.StatusServiceUnavailable, "query service not configured")
		c.Abort()
		return false
	}
	return true
}

// ListQuerySchemas returns the schemas of one database.
func (h *Handler) ListQuerySchemas(ctx context.Context, c *app.RequestContext) {
	if !h.queryReady(c) {
		return
	}
	databaseID, ok := httpapi.IDParam(c, "database_id")
	if !ok {
		return
	}
	items, err := h.query.Schemas(httpctx.From(c), queryActorOf(c), databaseID)
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	resp := &model.ListQuerySchemasResponse{Items: make([]*model.QuerySchema, 0, len(items))}
	for i := range items {
		resp.Items = append(resp.Items, &model.QuerySchema{Name: items[i].Name})
	}
	response.WriteSuccess(c, resp)
}

// ListQueryTables returns the tables and views of one schema.
func (h *Handler) ListQueryTables(ctx context.Context, c *app.RequestContext) {
	if !h.queryReady(c) {
		return
	}
	databaseID, ok := httpapi.IDParam(c, "database_id")
	if !ok {
		return
	}
	schema := strings.TrimSpace(string(c.Query("schema_name")))
	if schema == "" || len(schema) > 128 {
		response.WriteCodedMessage(c, bizerr.CodeValidationFailed, "Invalid schema name", nil)
		return
	}
	items, err := h.query.Tables(httpctx.From(c), queryActorOf(c), databaseID, schema)
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	resp := &model.ListQueryTablesResponse{Items: make([]*model.QueryTable, 0, len(items))}
	for i := range items {
		resp.Items = append(resp.Items, &model.QueryTable{
			SchemaName:   items[i].SchemaName,
			TableName:    items[i].TableName,
			RelationKind: items[i].RelationKind,
		})
	}
	response.WriteSuccess(c, resp)
}

// GetQueryTable returns one table's columns and indexes.
func (h *Handler) GetQueryTable(ctx context.Context, c *app.RequestContext) {
	if !h.queryReady(c) {
		return
	}
	databaseID, ok := httpapi.IDParam(c, "database_id")
	if !ok {
		return
	}
	schema := strings.TrimSpace(string(c.Query("schema_name")))
	table := strings.TrimSpace(c.Param("table_name"))
	if schema == "" || len(schema) > 128 || table == "" || len(table) > 128 {
		response.WriteCodedMessage(c, bizerr.CodeValidationFailed, "Invalid table reference", nil)
		return
	}
	detail, err := h.query.TableDetail(httpctx.From(c), queryActorOf(c), databaseID, schema, table)
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	resp := &model.QueryTableDetail{
		SchemaName: detail.SchemaName,
		TableName:  detail.TableName,
		Columns:    make([]*model.QueryColumn, 0, len(detail.Columns)),
		Indexes:    make([]*model.QueryIndex, 0, len(detail.Indexes)),
	}
	for i := range detail.Columns {
		column := &detail.Columns[i]
		resp.Columns = append(resp.Columns, &model.QueryColumn{
			SchemaName:    column.SchemaName,
			TableName:     column.TableName,
			ColumnName:    column.ColumnName,
			Ordinal:       int32(column.Ordinal),
			DataType:      column.DataType,
			Nullable:      column.Nullable,
			Masked:        column.Masked,
			ColumnKey:     column.ColumnKey,
			ColumnDefault: column.ColumnDeflt,
			Extra:         column.ColumnExtra,
			Comment:       column.ColumnRemark,
		})
	}
	for i := range detail.Indexes {
		index := &detail.Indexes[i]
		prefixes := make([]int32, 0, len(index.PrefixLengths))
		for _, length := range index.PrefixLengths {
			prefixes = append(prefixes, int32(length))
		}
		resp.Indexes = append(resp.Indexes, &model.QueryIndex{
			Name:            index.Name,
			Unique:          index.Unique,
			Primary:         index.Primary,
			Columns:         index.Columns,
			IncludedColumns: index.IncludedColumns,
			ExpressionCount: int32(index.ExpressionCount),
			PrefixLengths:   prefixes,
		})
	}
	response.WriteSuccess(c, resp)
}

// ExecuteQuery runs a SELECT batch and returns the first result page.
func (h *Handler) ExecuteQuery(ctx context.Context, c *app.RequestContext) {
	if !h.queryReady(c) {
		return
	}
	databaseID, ok := httpapi.IDParam(c, "database_id")
	if !ok {
		return
	}
	var req model.ExecuteQueryRequest
	if err := httpbind.JSON(c, &req); err != nil {
		response.WriteCodedMessage(c, bizerr.CodeValidationFailed, "Invalid request body", nil)
		return
	}
	schema := strings.TrimSpace(req.SchemaName)
	sqlText := strings.TrimSpace(req.SQL)
	if schema == "" || len(schema) > 128 || sqlText == "" {
		response.WriteCodedMessage(c, bizerr.CodeValidationFailed, "Invalid query request", nil)
		return
	}
	timeoutMS, pageSize := 0, 0
	if req.TimeoutMs != nil {
		timeoutMS = int(*req.TimeoutMs)
	}
	if req.PageSize != nil {
		pageSize = int(*req.PageSize)
	}
	page, err := h.query.Execute(httpctx.From(c), queryActorOf(c), databaseID, schema, sqlText, timeoutMS, pageSize)
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	writeResultPage(c, page)
}

// FetchQueryPage continues a result cursor.
func (h *Handler) FetchQueryPage(ctx context.Context, c *app.RequestContext) {
	if !h.queryReady(c) {
		return
	}
	databaseID, ok := httpapi.IDParam(c, "database_id")
	if !ok {
		return
	}
	executionID, ok := httpapi.IDParam(c, "execution_id")
	if !ok {
		return
	}
	cursor := strings.TrimSpace(string(c.Query("cursor")))
	if cursor == "" {
		response.WriteCodedMessage(c, bizerr.CodeValidationFailed, "Missing result cursor", nil)
		return
	}
	purpose := strings.TrimSpace(string(c.Query("purpose")))
	if purpose == "" {
		purpose = "display"
	}
	if purpose != "display" && purpose != "export" {
		response.WriteCodedMessage(c, bizerr.CodeValidationFailed, "Invalid page purpose", nil)
		return
	}
	pageSize := httpapi.IntQuery(c, "page_size", 0)
	page, err := h.query.FetchPage(httpctx.From(c), queryActorOf(c), databaseID, executionID, cursor, purpose, pageSize)
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	writeResultPage(c, page)
}

// CancelQueryExecution cancels a running execution owned by the caller.
func (h *Handler) CancelQueryExecution(ctx context.Context, c *app.RequestContext) {
	if !h.queryReady(c) {
		return
	}
	databaseID, ok := httpapi.IDParam(c, "database_id")
	if !ok {
		return
	}
	executionID, ok := httpapi.IDParam(c, "execution_id")
	if !ok {
		return
	}
	state, err := h.query.Cancel(httpctx.From(c), queryActorOf(c), databaseID, executionID)
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	response.WriteSuccess(c, &model.CancelQueryExecutionResponse{ExecutionID: executionID, State: state})
}

// ListQueryExecutions returns one page of the caller's database-scoped history.
func (h *Handler) ListQueryExecutions(ctx context.Context, c *app.RequestContext) {
	if !h.queryReady(c) {
		return
	}
	databaseID, ok := httpapi.IDParam(c, "database_id")
	if !ok {
		return
	}
	after, ok := httpapi.RequireIDCursor(c)
	if !ok {
		return
	}
	items, next, err := h.query.History(httpctx.From(c), queryActorOf(c), databaseID,
		httpapi.IntQuery(c, "limit", 50), after)
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	resp := &model.ListQueryExecutionsResponse{
		Items: make([]*model.QueryExecutionSummary, 0, len(items)),
		Page:  &model.PageInfo{HasMore: next != nil},
	}
	if next != nil {
		resp.Page.NextCursor = next
	}
	for i := range items {
		resp.Items = append(resp.Items, &model.QueryExecutionSummary{
			ID:         items[i].ID,
			DatabaseID: items[i].DatabaseID,
			SQL:        items[i].SQL,
			State:      items[i].State,
			ElapsedMs:  items[i].ElapsedMS,
			CreatedAt:  items[i].CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		})
	}
	response.WriteSuccess(c, resp)
}

func writeResultPage(c *app.RequestContext, page *querysvc.QueryResultPageView) {
	out, err := resultPageOf(page)
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	response.WriteSuccess(c, out)
}

// resultPageOf projects a result page onto the generated wire type. Rows are
// JSON-encoded so NULL and numeric typing survive the thrift cell contract.
func resultPageOf(page *querysvc.QueryResultPageView) (*model.QueryResultPage, error) {
	rows, err := json.Marshal(page.Rows)
	if err != nil {
		return nil, err
	}
	cols := make([]*model.QueryResultColumn, 0, len(page.Columns))
	for i := range page.Columns {
		cols = append(cols, &model.QueryResultColumn{Name: page.Columns[i].Name, Type: page.Columns[i].Type})
	}
	return &model.QueryResultPage{
		ExecutionID: page.ExecutionID,
		Columns:     cols,
		RowsJSON:    string(rows),
		Page:        &model.PageInfo{NextCursor: page.Page.NextCursor, HasMore: page.Page.HasMore},
		ElapsedMs:   int64(page.ElapsedMS),
	}, nil
}
