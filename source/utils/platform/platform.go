// Package platform selects the platforms a SOCI index is built for.
package platform

import (
	"fmt"
	"strings"

	"github.com/containerd/platforms"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
)

// Format renders platforms as a comma-separated list for logs and errors.
func Format(ps []ocispec.Platform) string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = platforms.FormatAll(p)
	}
	return strings.Join(out, ",")
}

// Select picks the platforms to index. A requested platform (from the invoke
// payload, e.g. "linux/arm64") must be present in the image and is the only one
// returned. Without one, every platform the image config declares is used, which
// for a single-platform image is its own platform. The host platform is a last
// resort for an image that declares none.
func Select(requested string, available []ocispec.Platform) ([]ocispec.Platform, error) {
	if requested == "" {
		if len(available) > 0 {
			return available, nil
		}
		return []ocispec.Platform{platforms.DefaultSpec()}, nil //nolint:staticcheck // TODO: migrate to new API when available
	}
	want, err := platforms.Parse(requested)
	if err != nil {
		return nil, fmt.Errorf("invalid platform %q: %w", requested, err)
	}
	matcher := platforms.OnlyStrict(want)
	for _, p := range available {
		if matcher.Match(p) {
			return []ocispec.Platform{p}, nil
		}
	}
	return nil, fmt.Errorf("image has no manifest for platform %q (available: %s)", requested, Format(available))
}
