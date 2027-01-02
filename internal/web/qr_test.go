package web

import (
	"net/url"
	"strings"
	"testing"
)

func TestQRCodeEncodingAndSettingsDisplay(t *testing.T) {
	uri := connectionQRURI("https://nozcast.example.com/", "noz_example_token_1234567890")
	want := "nozcast://connect?url=https%3A%2F%2Fnozcast.example.com&token=noz_example_token_1234567890"
	if uri != want {
		t.Fatalf("connectionQRURI = %q, want %q", uri, want)
	}

	m, err := encodeQR(uri)
	if err != nil {
		t.Fatalf("encodeQR: %v", err)
	}
	size := len(m)
	if size < 21 || (size-17)%4 != 0 {
		t.Fatalf("unexpected QR matrix size %d", size)
	}
	// Verify all three 7×7 finder pattern corners and fixed dark module.
	for _, corner := range [][2]int{{0, 0}, {0, size - 7}, {size - 7, 0}} {
		if !m[corner[0]][corner[1]] || !m[corner[0]+3][corner[1]+3] || m[corner[0]+1][corner[1]+1] {
			t.Fatalf("invalid finder pattern at %v", corner)
		}
	}
	if !m[size-8][8] {
		t.Fatal("fixed dark module (size-8, 8) must be dark")
	}

	svg, err := qrSVG(uri, "QR code")
	if err != nil {
		t.Fatalf("qrSVG: %v", err)
	}
	s := string(svg)
	if !strings.HasPrefix(s, `<svg class="token-qr"`) || !strings.Contains(s, `<path fill="#111111"`) {
		t.Fatalf("unexpected SVG: %.120s", s)
	}

	// Integration: creating an API token on /reglages displays the inline QR code.
	v := newVisitor(t)
	v.signUp()
	_, page := v.post("/reglages/jetons", url.Values{"nom": {"Pixel"}}, "/reglages")
	has(t, page, `class="token-qr"`, "Scannez ce QR code")
}
