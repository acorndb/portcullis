// models.go aliases the database domain persistence models from the model layer
// so package callers keep their local names while all GORM definitions live in
// internal/models/database.
package database

import databasemodel "github.com/acorndb/portcullis/backend/internal/models/database"

type DatabaseModel = databasemodel.DatabaseModel
type DatabaseCredentialModel = databasemodel.CredentialModel
type DatabaseTLSMaterialModel = databasemodel.TLSMaterialModel
