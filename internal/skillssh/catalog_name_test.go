package skillssh

import (
	"strings"
	"testing"
)

func TestSourceCatalogNameMatchesSkillsFolderSanitization(t *testing.T) {
	for name, want := range map[string]string{
		"Design Review":                 "design-review",
		".--README__v2.0 ★ / Review--.": "readme__v2.0-review",
		"DİY Café Kit":                  "di-y-caf-kit",
		"漢字! ...":                       "unnamed-skill",
		strings.Repeat("a", 254) + " z": strings.Repeat("a", 254) + "-",
	} {
		if got := sourceCatalogName(name); got != want {
			t.Errorf("sourceCatalogName(%q) = %q, want %q", name, got, want)
		}
	}
}
