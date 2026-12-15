package settings

import (
	"context"

	"gorm.io/gorm"
)

// ReadNamespace loads the raw settings document for a storage key, returning
// nil when the row is absent.
func ReadNamespace(ctx context.Context, db *gorm.DB, storageKey string) ([]byte, error) {
	if db == nil {
		return nil, nil
	}
	rawExpr := `cast(settings as char)`
	var row struct {
		Raw *string `gorm:"column:raw"`
	}
	if err := db.WithContext(ctx).Table(Table(db, "system_settings")).
		Select(rawExpr+" as raw").Where("namespace = ?", storageKey).
		Limit(1).Find(&row).Error; err != nil {
		return nil, err
	}
	if row.Raw == nil || *row.Raw == "" {
		return nil, nil
	}
	return []byte(*row.Raw), nil
}
