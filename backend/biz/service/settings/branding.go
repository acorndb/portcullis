package settings

import (
	"context"
	"encoding/json"
	"strings"
)

// DefaultProductName is the fallback product title when branding settings have not been customized.
const DefaultProductName = "Portcullis"

// PublicBranding carries the public branding fields exposed to unauthenticated and authenticated clients.
type PublicBranding struct {
	ProductName      string `json:"product_name"`
	LoginDescription string `json:"login_description"`
}

func parsePublicBranding(raw []byte) PublicBranding {
	out := PublicBranding{
		ProductName: DefaultProductName,
	}
	if len(raw) == 0 {
		return out
	}
	var payload struct {
		ProductName      string `json:"product_name"`
		LoginDescription string `json:"login_description"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return out
	}
	if name := strings.TrimSpace(payload.ProductName); name != "" {
		out.ProductName = name
	}
	out.LoginDescription = strings.TrimSpace(payload.LoginDescription)
	return out
}

// ReadPublicBranding loads product_name and login_description from system_settings, returning defaults when absent.
func (s *Service) ReadPublicBranding(ctx context.Context) PublicBranding {
	if s == nil || s.repo == nil {
		return PublicBranding{ProductName: DefaultProductName}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	raw, err := s.repo.LoadBrandingRaw(ctx, storageNamespace(NsBranding))
	if err != nil {
		return PublicBranding{ProductName: DefaultProductName}
	}
	return parsePublicBranding(raw)
}
