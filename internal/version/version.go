// Package version names this build. Bump the VERSION file for a release.
package version

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var number string

// revision is set for builds between releases, with
// -ldflags "-X yeongsa/internal/version.revision=abc1234".
var revision string

// String is for example "0.1.0" or "0.1.0+abc1234".
func String() string {
	v := strings.TrimSpace(number)
	if revision != "" {
		v += "+" + revision
	}
	return v
}
