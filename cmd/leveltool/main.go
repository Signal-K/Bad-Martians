// Command leveltool validates a level document, writes the canonical JSON into
// the repository, updates the terrain golden hashes when asked, and runs the
// balance and golden checks.
//
//	go run ./cmd/leveltool -in exported-level.json
//	go run ./cmd/leveltool -in exported-level.json -update-golden
//	go run ./cmd/leveltool -in exported-level.json -out game/data/levels/02.json
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/signal-k/haphazard-martians/game"
)

func main() {
	in := flag.String("in", "-", "level JSON file to read, or - for stdin")
	out := flag.String("out", "", "target JSON path (default game/data/levels/NN.json)")
	root := flag.String("root", ".", "repository root")
	updateGolden := flag.Bool("update-golden", false, "rewrite the terrain golden hashes in game/run_test.go")
	check := flag.Bool("check", true, "run the balance and golden tests after writing")
	flag.Parse()

	var raw []byte
	var err error
	if *in == "-" {
		raw, err = io.ReadAll(os.Stdin)
	} else {
		raw, err = os.ReadFile(*in)
	}
	if err != nil {
		die("read level: %v", err)
	}
	def, err := game.ParseLevel(raw)
	if err != nil {
		die("invalid level: %v", err)
	}
	canonical, err := game.MarshalLevel(def)
	if err != nil {
		die("invalid level: %v", err)
	}
	target := *out
	if target == "" {
		if def.ID < 1 || def.ID >= 100 {
			die("level %d is a mission, rotation or new draft; pass -out with its path", def.ID)
		}
		target = filepath.Join(*root, "game", "data", "levels", fmt.Sprintf("%02d.json", def.ID))
	}
	if !filepath.IsAbs(target) && *root != "." && !strings.HasPrefix(target, *root+string(filepath.Separator)) {
		target = filepath.Join(*root, target)
	}
	if err := os.WriteFile(target, canonical, 0o644); err != nil {
		die("write %s: %v", target, err)
	}
	fmt.Printf("wrote level %d (%s) to %s [hash %s]\n", def.ID, def.Name, target, game.LevelHash(def))

	if *updateGolden {
		if err := rewriteGolden(*root); err != nil {
			die("update golden: %v", err)
		}
		fmt.Println("updated terrain golden hashes")
	}
	if !*check {
		return
	}
	cmd := exec.Command("go", "test", "./game", "-run",
		"TestLevelTerrainGolden|TestEveryLevelBeatable|TestEveryMissionBeatable|TestNoSingleDesignClearsEveryLevel", "-count=1")
	cmd.Dir = *root
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		die("balance and golden checks failed: %v", err)
	}
	fmt.Println("balance and golden checks passed")
}

func die(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "leveltool: "+format+"\n", args...)
	os.Exit(1)
}

type idHash struct {
	id int
	h  uint64
}

func rewriteGolden(root string) error {
	files, err := filepath.Glob(filepath.Join(root, "game", "data", "levels", "*.json"))
	if err != nil || len(files) == 0 {
		return fmt.Errorf("no level files found")
	}
	sort.Strings(files)
	var rows []idHash
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		def, err := game.ParseLevel(b)
		if err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		rows = append(rows, idHash{def.ID, game.TerrainHash(game.BuildLevel(def))})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].id < rows[j].id })
	var b strings.Builder
	b.WriteString("var goldenTerrain = map[int]uint64{\n")
	for i, r := range rows {
		if i%3 == 0 {
			b.WriteString("\t")
		} else {
			b.WriteString(" ")
		}
		fmt.Fprintf(&b, "%d: 0x%016x,", r.id, r.h)
		if i%3 == 2 || i == len(rows)-1 {
			b.WriteString("\n")
		}
	}
	b.WriteString("}")
	re := regexp.MustCompile(`(?s)var goldenTerrain = map\[int\]uint64\{.*?\n\}`)
	path := filepath.Join(root, "game", "run_test.go")
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !re.Match(src) {
		return fmt.Errorf("goldenTerrain map not found in %s", path)
	}
	out := re.ReplaceAll(src, []byte(b.String()))
	return os.WriteFile(path, out, 0o644)
}
