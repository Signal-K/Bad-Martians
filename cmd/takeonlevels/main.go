// Command takeonlevels validates proposed campaign documents with the real HM
// loader and prints the real gameplay and terrain hashes. No save or backend IO.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/signal-k/haphazard-martians/game"
)

func main() {
	dir := flag.String("dir", "game/data/levels", "directory of exactly 23 generated campaign JSON files")
	flag.Parse()
	names, err := filepath.Glob(filepath.Join(*dir, "*.json"))
	if err != nil || len(names) != 23 {
		fail("expected exactly 23 campaign documents")
	}
	for i, name := range names {
		raw, err := os.ReadFile(name)
		if err != nil {
			fail(err.Error())
		}
		d, err := game.ParseLevel(raw)
		if err != nil {
			fail(name + ": " + err.Error())
		}
		if d.ID != i+1 || filepath.Base(name) != fmt.Sprintf("%02d.json", d.ID) {
			fail("campaign identity/order changed")
		}
		l := game.BuildLevel(d)
		fmt.Printf("%02d %s %016x length=%g samples=%d\n", d.ID, game.LevelHash(d), game.TerrainHash(l), d.Length, len(l.Samples))
	}
}
func fail(s string) { fmt.Fprintln(os.Stderr, s); os.Exit(1) }
