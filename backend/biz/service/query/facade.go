// Package query implements the v1 database-first query surface: metadata reads,
// SQL execution and result paging against one database. The flow/session
// vocabulary stays internal; the database-scoped session is created and reused
// by the query application service.
package query

import (
	"context"

	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
)

// Service is the transport-facing facade over the query application services.
type Service struct {
	services *Services
}

// New builds the facade over the query application services.
func New(services *Services) *Service {
	return &Service{services: services}
}

// session resolves the database-scoped session and its single datasource id.
func (s *Service) session(ctx context.Context, actor Actor, databaseID int64) (*SessionView, int64, error) {
	sess, err := s.services.EnsureDatabaseSession(ctx, DatabaseSessionInput{
		Actor: actor, DatabaseID: databaseID,
	})
	if err != nil {
		return nil, 0, err
	}
	if len(sess.Capabilities) != 1 {
		return nil, 0, bizerr.QueryDatabaseNotGranted()
	}
	return sess, sess.Capabilities[0].DatabaseID, nil
}

// Schemas lists the schemas visible on the database.
func (s *Service) Schemas(ctx context.Context, actor Actor, databaseID int64) ([]SchemaView, error) {
	sess, dsID, err := s.session(ctx, actor, databaseID)
	if err != nil {
		return nil, err
	}
	return s.services.ListSchemas(ctx, actor, sess.ID, dsID)
}

// Tables lists the relations of one schema.
func (s *Service) Tables(ctx context.Context, actor Actor, databaseID int64, schema string) ([]TableView, error) {
	sess, dsID, err := s.session(ctx, actor, databaseID)
	if err != nil {
		return nil, err
	}
	return s.services.ListTables(ctx, actor, sess.ID, dsID, schema)
}

// TableDetail returns one table's columns and indexes.
func (s *Service) TableDetail(ctx context.Context, actor Actor, databaseID int64, schema, table string) (*TableDetailView, error) {
	sess, dsID, err := s.session(ctx, actor, databaseID)
	if err != nil {
		return nil, err
	}
	return s.services.GetTableDetail(ctx, actor, sess.ID, dsID, schema, table)
}

// Execute runs a SELECT batch and returns its first result page.
func (s *Service) Execute(ctx context.Context, actor Actor, databaseID int64, schema, sql string,
	timeoutMS, pageSize int) (*QueryResultPageView, error) {
	sess, dsID, err := s.session(ctx, actor, databaseID)
	if err != nil {
		return nil, err
	}
	return s.services.ExecuteSelect(ctx, ExecuteSelectInput{
		Actor:      actor,
		SessionID:  sess.ID,
		DatabaseID: dsID,
		SchemaName: schema,
		SQL:        sql,
		TimeoutMS:  timeoutMS,
		PageSize:   pageSize,
	})
}

// FetchPage continues a result cursor.
func (s *Service) FetchPage(ctx context.Context, actor Actor, databaseID, executionID int64, cursor, purpose string,
	pageSize int) (*QueryResultPageView, error) {
	return s.services.FetchPage(ctx, FetchPageInput{
		Actor:       actor,
		DatabaseID:  databaseID,
		ExecutionID: executionID,
		CursorToken: cursor,
		Purpose:     purpose,
		PageSize:    pageSize,
	})
}

// Cancel cancels a running execution owned by the actor.
func (s *Service) Cancel(ctx context.Context, actor Actor, databaseID, executionID int64) (string, error) {
	return s.services.CancelExecution(ctx, actor, databaseID, executionID)
}

// History lists the actor's database-scoped executions, newest first.
func (s *Service) History(ctx context.Context, actor Actor, databaseID int64,
	limit int, after string) ([]ExecutionSummaryView, *string, error) {
	return s.services.ListDatabaseExecutions(ctx, actor, databaseID, limit, after)
}
