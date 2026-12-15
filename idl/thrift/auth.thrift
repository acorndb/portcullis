namespace go auth

// Authentication entry points. The v1 surface mirrors the v4 semantics
// (HttpOnly session cookie + double-submit CSRF) while the frontend moves to
// /api/v1; the handlers delegate to the existing identity service.

struct LoginRequest {
  1: string username (api.body="username")
  2: string password (api.body="password")
}

struct LoginResponse {
}

struct RegisterRequest {
  1: string username (api.body="username")
  2: string display_name (api.body="display_name")
  3: optional string email (api.body="email")
  4: string password (api.body="password")
}

// RegisterResponse is the created user projection written directly as the
// success data payload.
struct RegisterResponse {
  1: i64 id
  2: string username
  3: string display_name
  4: optional string email
  5: bool is_builtin_admin
  6: optional string role
  7: i64 version
  8: string created_at
  9: string updated_at
}

struct ListAuthenticationProvidersRequest {
}

struct OidcProvider {
  1: string key
  2: string label
  3: string start_url
}

// Branding is the public branding projection returned with the provider list.
struct Branding {
  1: string product_name
  2: string login_description
}

struct ListAuthenticationProvidersResponse {
  1: bool local
  2: bool ldap
  3: list<OidcProvider> oidc
  4: optional Branding branding
}

struct LogoutRequest {
}

struct LogoutResponse {
}

struct StartOidcLoginRequest {
  1: string provider_key (api.path="provider_key")
}

struct StartOidcLoginResponse {
}

struct FinishOidcLoginRequest {
  1: string provider_key (api.path="provider_key")
  2: optional string code (api.query="code")
  3: optional string state (api.query="state")
}

struct FinishOidcLoginResponse {
}

service AuthService {
  LoginResponse Login(1: LoginRequest req) (api.post="/api/v1/auth/login")
  RegisterResponse Register(1: RegisterRequest req) (api.post="/api/v1/auth/register")
  ListAuthenticationProvidersResponse ListAuthenticationProviders(1: ListAuthenticationProvidersRequest req) (api.get="/api/v1/auth/providers")
  LoginResponse LoginWithLdap(1: LoginRequest req) (api.post="/api/v1/auth/ldap/login")
  StartOidcLoginResponse StartOidcLogin(1: StartOidcLoginRequest req) (api.get="/api/v1/auth/oidc/:provider_key/start")
  FinishOidcLoginResponse FinishOidcLogin(1: FinishOidcLoginRequest req) (api.get="/api/v1/auth/oidc/:provider_key/callback")
  LogoutResponse Logout(1: LogoutRequest req) (api.post="/api/v1/auth/logout")
}
