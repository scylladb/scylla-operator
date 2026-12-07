package tests

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/scylladb/scylla-operator/test/e2e/framework"
)

func TestReadPrivateRegistry(t *testing.T) {
	t.Parallel()

	tt := []struct {
		name                  string
		dockerConfig          string
		expected              *framework.PrivateRegistry
		expectedErrorContains string
	}{
		{
			name:         "credentials for a single registry",
			dockerConfig: `{"auths":{"localhost:5002":{"auth":"dXNlcjpwYXNzd29yZA=="}}}`,
			expected: &framework.PrivateRegistry{
				Host:             "localhost:5002",
				DockerConfigJSON: []byte(`{"auths":{"localhost:5002":{"auth":"dXNlcjpwYXNzd29yZA=="}}}`),
			},
		},
		{
			name:         "credentials for a single registry keyed by a URL",
			dockerConfig: `{"auths":{"https://registry.example.com/v1/":{"auth":"dXNlcjpwYXNzd29yZA=="}}}`,
			expected: &framework.PrivateRegistry{
				Host:             "registry.example.com",
				DockerConfigJSON: []byte(`{"auths":{"https://registry.example.com/v1/":{"auth":"dXNlcjpwYXNzd29yZA=="}}}`),
			},
		},
		{
			name:                  "no credentials",
			dockerConfig:          `{"auths":{}}`,
			expectedErrorContains: "has credentials for 0 registries, expected exactly 1",
		},
		{
			name:                  "credentials for more than one registry",
			dockerConfig:          `{"auths":{"localhost:5002":{"auth":"dXNlcjpwYXNzd29yZA=="},"quay.io":{"auth":"dXNlcjpwYXNzd29yZA=="}}}`,
			expectedErrorContains: "has credentials for 2 registries, expected exactly 1",
		},
		{
			name:                  "invalid JSON",
			dockerConfig:          `{"auths":`,
			expectedErrorContains: "can't parse file",
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "config.json")
			err := os.WriteFile(path, []byte(tc.dockerConfig), 0600)
			if err != nil {
				t.Fatal(err)
			}

			got, err := readPrivateRegistry(path)
			if len(tc.expectedErrorContains) != 0 {
				if err == nil || !strings.Contains(err.Error(), tc.expectedErrorContains) {
					t.Fatalf("expected error containing %q, got %v", tc.expectedErrorContains, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if !reflect.DeepEqual(got, tc.expected) {
				t.Errorf("expected %#v, got %#v", tc.expected, got)
			}
		})
	}
}
