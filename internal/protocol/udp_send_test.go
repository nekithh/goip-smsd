package protocol

import "testing"

func TestJSStrLen_surrogatePair(t *testing.T) {
	// "😀" is one JS char, length 2
	s := "😀"
	if JSStrLen(s) != 2 {
		t.Fatalf("got %d", JSStrLen(s))
	}
}

func TestBuildSendMSG(t *testing.T) {
	line := BuildSendMSG(42, "hi")
	// "MSG 42 2 hi" — 2 is JS len of "hi"
	if line != "MSG 42 2 hi" {
		t.Fatalf("got %q", line)
	}
}

func TestResponseHasPrefix(t *testing.T) {
	if !ResponseHasPrefix("OK 12345 1 2 3", "OK", 12345) {
		t.Fatal()
	}
	if ResponseHasPrefix("OK 1234 x", "OK", 12345) {
		t.Fatal()
	}
}
