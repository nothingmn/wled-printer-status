// GET /frames, when the module knows what it sent.
//
// The route used to reconstruct the picture from the frame, and the reconstruction lied twice on the
// operator's own panel: 16,384 black pixels during a dialog, and one flat colour while the panel was
// lit amber. Both had the same cause — the frame it drew from had lost a fact the painter had — and
// the fix is not a better reconstruction: it is that the writer publishes the array it pushed and the
// route serves those bytes.
//
// Three questions:
//
//  1. **The pushed picture is the picture.** What the route returns is what the writer was handed,
//     pixel for pixel, and it says so.
//  2. **A picture that was never pushed is drawn and labelled.** No pixels published, so the route
//     falls back to the frame — and the answer says it is an approximation rather than passing it off
//     as what is on the wall.
//  3. **What cannot be drawn is said, not blanked.** A binding with no known geometry and no pushed
//     picture answers a sentence; it does not answer a black rectangle that looks like an answer.
package main

import (
	"testing"
	"time"

	"github.com/nothingmn/wled-printer-status/internal/render"
	"github.com/nothingmn/wled-printer-status/internal/wled"
)

// pushedArray is a picture no renderer would draw: a diagonal of one colour across a panel of
// another. It is used so that "the route served the pushed array" is a claim about the array and not
// about two renderers agreeing.
func pushedArray(width, height int) []wled.RGB {
	pixels := make([]wled.RGB, width*height)

	for index := range pixels {
		pixels[index] = render.ColourError
	}

	for row := 0; row < height; row++ {
		pixels[row*width+row%width] = render.ColourPrinting
	}

	return pixels
}

// TestThePictureIsTheOneTheWriterPushed is the fix: the answer is the array the writer handed the
// light, and the answer says that is where it came from.
func TestThePictureIsTheOneTheWriterPushed(t *testing.T) {
	under := newFramesUnderTest(t, bindings{panelBinding()})

	publishPanel(t, 41, false, time.Second)

	want := pushedArray(256, 64)
	publishPushed(panelBinding().Address, panelBinding().Segment, pushedPicture{
		pixels: want, width: 256, height: 64, at: framesAt,
	})

	pixels, width, height, one := publishedPicture(t, under)

	if width != 256 || height != 64 {
		t.Fatalf("the picture is %dx%d, want the panel's 256x64", width, height)
	}

	for index := range want {
		if pixels[index] != want[index] {
			t.Fatalf("pixel %d is %+v, want the %+v the writer pushed", index, pixels[index], want[index])
		}
	}

	image, _ := one["image"].(map[string]any)
	if source, _ := image["source"].(string); source != picturePushed {
		t.Fatalf("the answer says the picture's source is %q, want %q", source, picturePushed)
	}

	if note, _ := one["note"].(string); note == pushedNote {
		t.Fatal("a pushed picture carried the reconstruction's disclaimer")
	}
}

// TestAPictureThatWasNeverPushedIsLabelled is the honest half of the fallback: a binding the module
// has not written to yet still draws, and the answer says it is drawn from the frame rather than read
// off what was sent.
func TestAPictureThatWasNeverPushedIsLabelled(t *testing.T) {
	under := newFramesUnderTest(t, bindings{panelBinding()})

	publishPanel(t, 41, false, time.Second)

	_, _, _, one := publishedPicture(t, under)

	image, _ := one["image"].(map[string]any)
	if source, _ := image["source"].(string); source != pictureDrawn {
		t.Fatalf("the answer says the picture's source is %q, want %q", source, pictureDrawn)
	}

	if note, _ := one["note"].(string); note != pushedNote {
		t.Fatalf("a reconstructed picture says %q, want the sentence about being an approximation", note)
	}
}

// TestAPictureThatCannotBeDrawnIsSaidNotBlanked: the geometry is unknown and nothing was pushed, so
// the row carries a sentence and no picture at all — an empty buffer would render as a black panel
// that reads as "the light is black".
func TestAPictureThatCannotBeDrawnIsSaidNotBlanked(t *testing.T) {
	under := newFramesUnderTest(t, bindings{panelBinding()})

	publishShape(panelBinding(), bindingShape{})
	publishBinding(panelBinding(), printingJob("printer-a", 41), render.Frame{
		Colour: render.ColourPrinting, Total: 0, Percent: 41, Reason: render.ReasonProgress,
	})

	status, body := under.do(t)
	if status != 200 {
		t.Fatalf("the route answered %d, want 200 with a row that says it cannot draw", status)
	}

	frames, _ := body["frames"].([]any)
	if len(frames) != 1 {
		t.Fatalf("the answer carries %d frames, want 1", len(frames))
	}

	one, _ := frames[0].(map[string]any)

	note, _ := one["note"].(string)
	if note == "" {
		t.Fatal("a frame that cannot be drawn carried no sentence about why")
	}

	if image, held := one["image"].(map[string]any); held {
		if encoded, _ := image["base64"].(string); encoded != "" {
			t.Fatal("a frame that cannot be drawn carried a picture anyway")
		}
	}
}
