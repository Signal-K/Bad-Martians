package client

import (
	"bytes"
	"image"
	"testing"
)

func TestBriefingRasterAssetsDecodeFromEmbeddedFiles(t *testing.T) {
	entries, err := briefingAssetFS.ReadDir("assets/briefing")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) < 10 {
		t.Fatalf("expected rescue and multiple terrain archetypes, found %d assets", len(entries))
	}
	for _, entry := range entries {
		b, err := briefingAssetFS.ReadFile("assets/briefing/" + entry.Name())
		if err != nil {
			t.Fatal(err)
		}
		img, format, err := image.Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatalf("%s: %v", entry.Name(), err)
		}
		if format != "jpeg" || img.Bounds().Dx() < 400 || img.Bounds().Dy() < 400 {
			t.Errorf("%s: format=%s size=%v", entry.Name(), format, img.Bounds().Size())
		}
	}
}
