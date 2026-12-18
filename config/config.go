// Package config holds deployment settings read from the environment.
package config

import (
	"os"
	"strings"
	"sync"
)

// BasePath is the URL path prefix the site is served under, read from the
// BASE_PATH environment variable: "/games" in production, where a reverse
// proxy mounts the app there, and "" when the app is served from the root
// (e.g. `go run .` locally). It is always either "" or "/segment[/segment...]",
// with no trailing slash, so links are written as BasePath() + "/connect4".
var BasePath = sync.OnceValue(func() string { return normalizeBasePath(os.Getenv("BASE_PATH")) })

func normalizeBasePath(p string) string {
	p = strings.Trim(strings.TrimSpace(p), "/")
	if p == "" {
		return ""
	}
	return "/" + p
}
