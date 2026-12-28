package main

import "testing"

// The pieces of a landscape, put back together, must give the still picture.
func TestPiecesMatchTheStillPicture(t *testing.T) {
	for name, n := range map[string]int{"forest": 5, "desert": 4, "city": 3} {
		still := backdrop(name, 320, 180)
		sky, _ := piece(name+"-sky", 320, 180)
		for i := 0; i < n; i++ {
			l, clear := piece(name+"-"+string(rune('0'+i)), 320, 180)
			if l == nil || !clear {
				t.Fatalf("%s: layer %d is missing or not see-through", name, i)
			}
			for k := 0; k < len(sky.Pix); k += 4 {
				a := float64(l.Pix[k+3]) / 255
				for j := k; j < k+3; j++ {
					sky.Pix[j] = uint8(float64(sky.Pix[j])*(1-a) + float64(l.Pix[j])*a + .5)
				}
			}
		}
		// Where an edge crosses the sun, the sky piece is already clipped to white, so a few pixels may differ.
		off := 0
		for k := range sky.Pix {
			if d := int(sky.Pix[k]) - int(still.Pix[k]); d > 3 || d < -3 {
				off++
			}
		}
		if off > len(sky.Pix)/1000 {
			t.Errorf("%s: %d of %d values differ", name, off, len(sky.Pix))
		}
	}
}

func TestEveryPiece(t *testing.T) {
	for name := range backParts {
		img, _ := piece(name, 64, 40)
		seen := map[[4]uint8]bool{}
		for k := 0; k < len(img.Pix); k += 4 {
			seen[[4]uint8(img.Pix[k:k+4])] = true
		}
		if len(seen) < 2 {
			t.Errorf("%s is blank", name)
		}
	}
	if img, _ := piece("nothing", 64, 40); img != nil {
		t.Error("made a piece that does not exist")
	}
}
