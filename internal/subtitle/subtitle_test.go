package subtitle

import (
	"strings"
	"testing"
)

func TestToVTT(t *testing.T) {
	in := "\ufeff1\r\n00:00:01,500 --> 00:00:03,000\r\nHello, world\r\n\r\n2\r\n00:01:00,000 --> 00:01:02,250\r\nOne, two\r\n"
	want := "WEBVTT\n\n1\n00:00:01.500 --> 00:00:03.000\nHello, world\n\n2\n00:01:00.000 --> 00:01:02.250\nOne, two\n"
	if got := string(ToVTT([]byte(in))); got != want {
		t.Errorf("ToVTT =\n%q\nwant\n%q", got, want)
	}
}

func FuzzToVTT(f *testing.F) {
	f.Add([]byte("1\n00:00:01,000 --> 00:00:02,000\nhi\n"))
	f.Fuzz(func(t *testing.T, in []byte) {
		if !strings.HasPrefix(string(ToVTT(in)), "WEBVTT\n\n") {
			t.Fatal("missing header")
		}
	})
}
