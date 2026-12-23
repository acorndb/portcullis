package identity

import (
	"gorm.io/gorm"

	"github.com/acorndb/portcullis/backend/internal/authorization/auditlog"
	"github.com/acorndb/portcullis/backend/internal/crypto"
)

// CoreDeps is the narrow platform dependency slice consumed by domain builders.
type CoreDeps struct {
	DB       *gorm.DB
	Crypter  *crypto.Crypter
	Recorder *auditlog.Recorder
}
