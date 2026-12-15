package databases

import (
	"encoding/json"
	"testing"

	querysvc "github.com/acorndb/portcullis/backend/biz/service/query"
)

func TestResultPageOfEncodesRowsJSON(t *testing.T) {
	cursor := "next-token"
	view := &querysvc.QueryResultPageView{
		ExecutionID: 1,
		Columns: []querysvc.ResultColumn{
			{Name: "id", Type: "123"},
			{Name: "name", Type: "ABC"},
		},
		Rows: [][]any{
			{json.Number("1"), "alice"},
			{nil, nil},
		},
		Page:      querysvc.PageInfo{NextCursor: &cursor, HasMore: true},
		ElapsedMS: 42,
	}

	got, err := resultPageOf(view)
	if err != nil {
		t.Fatalf("resultPageOf: %v", err)
	}
	if got.ExecutionID != 1 || got.ElapsedMs != 42 {
		t.Fatalf("identity projection = %+v", got)
	}
	// Rows keep NULL and numeric typing; a string list would flatten both.
	if got.RowsJSON != `[[1,"alice"],[null,null]]` {
		t.Fatalf("rows_json = %q", got.RowsJSON)
	}
	if got.Page == nil || got.Page.NextCursor == nil || *got.Page.NextCursor != cursor || !got.Page.HasMore {
		t.Fatalf("page projection = %+v", got.Page)
	}
	if len(got.Columns) != 2 || got.Columns[0].Name != "id" || got.Columns[1].Type != "ABC" {
		t.Fatalf("column projection = %+v", got.Columns)
	}
}
