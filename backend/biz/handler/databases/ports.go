package databases

import (
	"context"

	databaseapp "github.com/acorndb/portcullis/backend/biz/service/database"
	querysvc "github.com/acorndb/portcullis/backend/biz/service/query"
)

// databaseCatalog is the MySQL catalog read surface consumed by the handlers.
// The interface keeps the handlers testable without a metadata store.
type databaseCatalog interface {
	List(ctx context.Context, limit int, after, search string) ([]databaseapp.View, *string, error)
	ListScoped(ctx context.Context, ids []int64, search string, limit int, after string) ([]databaseapp.View, *string, error)
	Get(ctx context.Context, id int64) (*databaseapp.View, error)
	IDsCreatedBy(ctx context.Context, userID int64) ([]int64, error)
}

// querySurface is the database-scoped query facade consumed by the handlers.
type querySurface interface {
	Schemas(ctx context.Context, actor querysvc.Actor, databaseID int64) ([]querysvc.SchemaView, error)
	Tables(ctx context.Context, actor querysvc.Actor, databaseID int64, schema string) ([]querysvc.TableView, error)
	TableDetail(ctx context.Context, actor querysvc.Actor, databaseID int64, schema, table string) (*querysvc.TableDetailView, error)
	Execute(ctx context.Context, actor querysvc.Actor, databaseID int64, schema, sqlText string, timeoutMS, pageSize int) (*querysvc.QueryResultPageView, error)
	FetchPage(ctx context.Context, actor querysvc.Actor, databaseID, executionID int64, cursor, purpose string, pageSize int) (*querysvc.QueryResultPageView, error)
	Cancel(ctx context.Context, actor querysvc.Actor, databaseID, executionID int64) (string, error)
	History(ctx context.Context, actor querysvc.Actor, databaseID int64, limit int, after string) ([]querysvc.ExecutionSummaryView, *string, error)
}
