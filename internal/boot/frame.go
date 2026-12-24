package boot

import (
	"fmt"
	"image"
)

// look measures one picture. A picture is blank when almost every pixel has
// the same colour: a small line of text is enough to make it not blank.
func look(img *image.RGBA, before *image.RGBA) Shot {
	b := img.Bounds()
	s := Shot{Img: img, W: b.Dx(), H: b.Dy()}
	count := map[[3]uint8]int{}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		row := img.Pix[img.PixOffset(b.Min.X, y) : img.PixOffset(b.Max.X-1, y)+4]
		for i := 0; i < len(row); i += 4 {
			count[[3]uint8{row[i] >> 3, row[i+1] >> 3, row[i+2] >> 3}]++
		}
	}
	var main [3]uint8
	top := 0
	for c, n := range count {
		if n > top {
			top, main = n, c
		}
	}
	// Neighbouring steps count as the same colour, so that a faint gradient
	// or compression noise does not hide a black screen.
	same := 0
	for c, n := range count {
		if near(c[0], main[0]) && near(c[1], main[1]) && near(c[2], main[2]) {
			same += n
		}
	}
	total := s.W * s.H
	s.Blank = total-same <= max(total/5000, 40)
	s.Dark = main[0] < 3 && main[1] < 3 && main[2] < 3
	s.Color = fmt.Sprintf("#%02x%02x%02x", main[0]<<3, main[1]<<3, main[2]<<3)
	s.Moved = before != nil && differs(img, before)
	return s
}

func near(a, b uint8) bool { return a-b <= 1 || b-a <= 1 }

func differs(a, b *image.RGBA) bool {
	if a.Bounds() != b.Bounds() {
		return true
	}
	for i := range a.Pix {
		if d := int(a.Pix[i]) - int(b.Pix[i]); d > 12 || d < -12 {
			return true
		}
	}
	return false
}

// thin drops pictures that will never be shown, so that a long watch does not
// fill the memory. The measurements stay. Pictures from between two steps are
// thinned on their own, because they show what each step did.
func thin(shots []Shot, keep int) {
	var plain, pinned []int
	for i, s := range shots {
		switch {
		case s.Img == nil:
		case s.pin:
			pinned = append(pinned, i)
		default:
			plain = append(plain, i)
		}
	}
	for _, with := range [][]int{plain, pinned} {
		if len(with) <= keep {
			continue
		}
		stay := map[int]bool{}
		for i := range keep {
			stay[with[i*(len(with)-1)/(keep-1)]] = true
		}
		for _, i := range with {
			if !stay[i] {
				shots[i].Img = nil
			}
		}
	}
}
