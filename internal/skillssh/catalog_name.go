package skillssh

import (
	"regexp"
	"strings"
)

var invalidCatalogNameRun = regexp.MustCompile(`[^a-z0-9._]+`)

func sourceCatalogName(name string) string {
	// JavaScript lowercases dotted I to two code points before sanitizing.
	lower := strings.ToLower(strings.ReplaceAll(name, "İ", "i\u0307"))
	clean := strings.Trim(invalidCatalogNameRun.ReplaceAllString(lower, "-"), ".-")
	if clean == "" {
		return "unnamed-skill"
	}
	return clean[:min(len(clean), 255)]
}
