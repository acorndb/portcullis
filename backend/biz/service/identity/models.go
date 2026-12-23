// models.go exposes the identity domain persistence models and platform dependencies
// defined in the model layer so the service package stays free of GORM imports.
package identity

import identitymodel "github.com/acorndb/portcullis/backend/internal/models/identity"

// UserModel maps to the users table.
type UserModel = identitymodel.UserModel

// IdentityProviderModel maps to the identity_providers table.
type IdentityProviderModel = identitymodel.IdentityProviderModel

// ExternalIdentityModel maps to the external_identities table.
type ExternalIdentityModel = identitymodel.ExternalIdentityModel

// AuthSessionModel maps to the auth_sessions table.
type AuthSessionModel = identitymodel.AuthSessionModel

// AdminLoginSecurityModel maps to the admin_login_security table.
type AdminLoginSecurityModel = identitymodel.AdminLoginSecurityModel

// CoreDeps is the narrow platform dependency slice consumed by domain builders.
type CoreDeps = identitymodel.CoreDeps
