// Package steam reads the local Steam library.
package steam

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

type Game struct {
	AppID int    `json:"app_id"`
	Name  string `json:"name"`
}

var (
	pathPattern  = regexp.MustCompile(`"path"\s+"([^"]+)"`)
	appIDPattern = regexp.MustCompile(`"appid"\s+"(\d+)"`)
	namePattern  = regexp.MustCompile(`"name"\s+"([^"]*)"`)
)

// Games returns installed Steam games from the local library.
func Games() ([]Game, error) {
	return GamesInRoots(defaultRoots())
}

// GamesInRoots scans Steam roots. It is exported for tests.
func GamesInRoots(roots []string) ([]Game, error) {
	seen := map[int]bool{}
	var games []Game
	for _, root := range roots {
		for _, library := range libraries(root) {
			steamapps := filepath.Join(library, "steamapps")
			manifests, err := filepath.Glob(filepath.Join(steamapps, "appmanifest_*.acf"))
			if err != nil {
				continue
			}
			for _, manifest := range manifests {
				game, ok := parseManifest(manifest)
				if !ok || seen[game.AppID] {
					continue
				}
				seen[game.AppID] = true
				games = append(games, game)
			}
		}
	}
	sort.Slice(games, func(i, j int) bool {
		return strings.ToLower(games[i].Name) < strings.ToLower(games[j].Name)
	})
	return games, nil
}

func defaultRoots() []string {
	switch runtime.GOOS {
	case "darwin":
		home, _ := os.UserHomeDir()
		return []string{filepath.Join(home, "Library", "Application Support", "Steam")}
	case "windows":
		var roots []string
		for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
			if base := os.Getenv(env); base != "" {
				roots = append(roots, filepath.Join(base, "Steam"))
			}
		}
		return roots
	default:
		home, _ := os.UserHomeDir()
		return []string{
			filepath.Join(home, ".steam", "steam"),
			filepath.Join(home, ".local", "share", "Steam"),
		}
	}
}

func libraries(root string) []string {
	libraries := []string{root}
	raw, err := os.ReadFile(filepath.Join(root, "steamapps", "libraryfolders.vdf"))
	if err != nil {
		return libraries
	}
	for _, match := range pathPattern.FindAllStringSubmatch(string(raw), -1) {
		path := unescapeVDF(match[1])
		if path != "" {
			libraries = append(libraries, path)
		}
	}
	return libraries
}

func parseManifest(path string) (Game, bool) {
	file, err := os.Open(path)
	if err != nil {
		return Game{}, false
	}
	defer file.Close()

	game := Game{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if match := appIDPattern.FindStringSubmatch(line); match != nil {
			game.AppID, _ = strconv.Atoi(match[1])
		}
		if match := namePattern.FindStringSubmatch(line); match != nil {
			game.Name = unescapeVDF(match[1])
		}
	}
	if game.AppID == 0 || game.Name == "" {
		return Game{}, false
	}
	return game, true
}

func unescapeVDF(value string) string {
	value = strings.ReplaceAll(value, `\\`, `\`)
	value = strings.ReplaceAll(value, `\"`, `"`)
	return value
}
