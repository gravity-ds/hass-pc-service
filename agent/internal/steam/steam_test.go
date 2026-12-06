package steam

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGamesInRoots(t *testing.T) {
	root := t.TempDir()
	steamapps := filepath.Join(root, "steamapps")
	if err := os.MkdirAll(steamapps, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `"AppState"
{
	"appid"		"730"
	"name"		"Counter-Strike 2"
	"StateFlags"		"4"
}`
	if err := os.WriteFile(filepath.Join(steamapps, "appmanifest_730.acf"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}

	games, err := GamesInRoots([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	if len(games) != 1 {
		t.Fatalf("games = %d, want 1", len(games))
	}
	if games[0].AppID != 730 || games[0].Name != "Counter-Strike 2" {
		t.Fatalf("unexpected game: %+v", games[0])
	}
}
