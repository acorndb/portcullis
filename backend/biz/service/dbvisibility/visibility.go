// Package dbvisibility resolves the database visibility scope for the
// database-first read surfaces. It never decides admin capability: callers
// keep the admin bypass and use this package only for regular users.
//
// The inputs are narrow ports instead of the concrete services so callers only
// depend on the reads they need.
package dbvisibility

import "context"

// MemberLister lists the databases the user holds a query grant on.
type MemberLister interface {
	MemberDatabaseIDs(ctx context.Context, userID int64) ([]int64, error)
}

// CreatedByLister lists the databases the user created (the intrinsic query
// right for databases registered before the member table existed).
type CreatedByLister interface {
	IDsCreatedBy(ctx context.Context, userID int64) ([]int64, error)
}

// VisibleIDs returns the union of the user's query grants and created
// databases. Nil ports are skipped.
func VisibleIDs(ctx context.Context, members MemberLister, created CreatedByLister, userID int64) ([]int64, error) {
	seen := make(map[int64]bool)
	ids := make([]int64, 0)
	if members != nil {
		memberIDs, err := members.MemberDatabaseIDs(ctx, userID)
		if err != nil {
			return nil, err
		}
		for _, id := range memberIDs {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	if created != nil {
		createdIDs, err := created.IDsCreatedBy(ctx, userID)
		if err != nil {
			return nil, err
		}
		for _, id := range createdIDs {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	return ids, nil
}

// CanQuery reports whether the user may read the database.
func CanQuery(ctx context.Context, members MemberLister, created CreatedByLister, userID, databaseID int64) (bool, error) {
	ids, err := VisibleIDs(ctx, members, created, userID)
	if err != nil {
		return false, err
	}
	for _, id := range ids {
		if id == databaseID {
			return true, nil
		}
	}
	return false, nil
}
