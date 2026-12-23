package boot

import (
	"testing"
	"testing/fstest"
)

func TestSameCapitals(t *testing.T) {
	files := fstest.MapFS{"index.html": {}, "art/Hero.png": {}, "a/x": {}, "A/y": {}}
	for name, want := range map[string]bool{
		"": true, "index.html": true, "art/Hero.png": true, "a/x": true, "A/y": true, "nothing.js": true,
		"Index.html": false, "art/hero.png": false, "Art/Hero.png": false,
	} {
		if got := sameCapitals(files, name); got != want {
			t.Errorf("%q: got %v", name, got)
		}
	}
}
