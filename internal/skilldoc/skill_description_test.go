package skilldoc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Hosts render a skill's description into an XML-tagged skill catalog and
// reject one that contains angle brackets.
func TestSkillDescriptionHasNoAngleBrackets(t *testing.T) {
	card, err := os.ReadFile(filepath.Join("..", "..", "skills", "flashduty", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(card), "\n") {
		if desc, ok := strings.CutPrefix(line, "description:"); ok {
			if strings.ContainsAny(desc, "<>") {
				t.Fatalf("SKILL.md description contains < or >: %s", desc)
			}
			return
		}
	}
	t.Fatal("SKILL.md has no description line")
}
