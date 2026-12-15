package config

import (
	"path/filepath"
	"testing"
)

// TestShippedDevConfigs keeps conf/dev/*.yaml loadable as the config schema evolves.
func TestShippedDevConfigs(t *testing.T) {
	root := filepath.Join("..", "..", "..", "conf", "dev")
	cases := []struct {
		file string
		mode Mode
	}{
		{"serve.yaml", ModeServe},
	}
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			cfg, err := Load(nil, tc.mode, filepath.Join(root, tc.file))
			if err != nil {
				t.Fatalf("load %s: %v", tc.file, err)
			}
			if cfg.KeyProvider.Path == "" {
				t.Fatalf("%s: key_provider.path must not be empty", tc.file)
			}
		})
	}
}
