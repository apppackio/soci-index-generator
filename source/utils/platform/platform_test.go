package platform

import (
	"testing"

	"github.com/containerd/platforms"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
)

func TestSelectPlatforms(t *testing.T) {
	amd := ocispec.Platform{OS: "linux", Architecture: "amd64"}
	arm := ocispec.Platform{OS: "linux", Architecture: "arm64", Variant: "v8"}
	armNoVariant := ocispec.Platform{OS: "linux", Architecture: "arm64"}

	tests := []struct {
		name      string
		requested string
		available []ocispec.Platform
		want      []string
		wantErr   bool
	}{
		{"amd64 requested", "linux/amd64", []ocispec.Platform{amd, arm}, []string{"linux/amd64"}, false},
		{"arm64 requested from multi-platform", "linux/arm64", []ocispec.Platform{amd, arm}, []string{"linux/arm64/v8"}, false},
		{"arm64 requested, config has no variant", "linux/arm64", []ocispec.Platform{armNoVariant}, []string{"linux/arm64"}, false},
		{"missing field uses image config", "", []ocispec.Platform{arm}, []string{"linux/arm64/v8"}, false},
		{"missing field keeps all platforms", "", []ocispec.Platform{amd, arm}, []string{"linux/amd64", "linux/arm64/v8"}, false},
		{"missing field, nothing declared falls back to host", "", nil, []string{platforms.FormatAll(platforms.DefaultSpec())}, false}, //nolint:staticcheck
		{"requested platform absent", "linux/arm64", []ocispec.Platform{amd}, nil, true},
		{"invalid platform", "not//valid", []ocispec.Platform{amd}, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Select(tt.requested, tt.available)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
			for i := range got {
				if f := platforms.FormatAll(got[i]); f != tt.want[i] {
					t.Errorf("got[%d] = %s, want %s", i, f, tt.want[i])
				}
			}
		})
	}
}
