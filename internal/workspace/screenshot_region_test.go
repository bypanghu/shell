package workspace

import "testing"

func TestScreenshotRegionShade(t *testing.T) {
	left := regionRect{regionPoint{-5, 0}, regionSize{5, 3}}
	right := regionRect{regionPoint{0, -1}, regionSize{5, 4}}
	selection := regionRectBetween(regionPoint{3, 2}, regionPoint{-1, 1}) // Reverse drag across the seam.
	for _, frame := range []regionRect{left, right} {
		for _, selected := range []regionRect{{}, frame, selection} {
			tiles := regionShadeRects(frame, selected)
			for y := 0.5; y < frame.Size.Height; y++ {
				for x := 0.5; x < frame.Size.Width; x++ {
					local := regionPoint{x, y}
					global := regionPoint{frame.Origin.X + x, frame.Origin.Y + y}
					count := 0
					for _, tile := range tiles {
						if tile.contains(local) {
							count++
						}
					}
					want := 1
					if selected.contains(global) {
						want = 0
					}
					if count != want {
						t.Fatalf("at %v with selection %+v, got %d shade layers, want %d", global, selected, count, want)
					}
				}
			}
		}
	}
}
