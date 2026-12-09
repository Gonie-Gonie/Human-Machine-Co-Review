package prompts

import "testing"

func TestJournalCatalogCoverage(t *testing.T) {
	groups := Groups()
	if len(groups) < 52 || groups[0].Name != "common" {
		t.Fatal("expected common criteria and more than 50 journal groups")
	}
	for _, group := range groups[1:] {
		if len(group.Items) < 2 || len(group.Instructions) != len(group.Items) {
			t.Fatalf("journal %q lacks review criteria", group.Name)
		}
	}
}
