package tasks

// View projects an AsyncTaskModel onto the /api/v1 task read shape. Failed
// tasks carry a Problem-shaped error whose detail is the failure category so
// the client can display the specific cause.
func View(t *AsyncTaskModel) map[string]any {
	view := map[string]any{
		"id":    t.ID,
		"kind":  t.Kind,
		"state": t.State,
		"progress": map[string]any{
			"completed": t.ProgressCompleted,
			"total":     t.ProgressTotal,
			"unit":      t.ProgressUnit,
		},
		"created_at": t.CreatedAt,
		"updated_at": t.UpdatedAt,
	}
	if t.State == "failed" {
		failure := "unknown"
		if t.FailureName != nil && *t.FailureName != "" {
			failure = *t.FailureName
		}
		code := 0
		if t.BusinessErrCode != nil {
			code = int(*t.BusinessErrCode)
		}
		view["error"] = map[string]any{
			"type":       "about:blank",
			"title":      failure,
			"status":     code,
			"detail":     failure,
			"request_id": "",
		}
	}
	return view
}
