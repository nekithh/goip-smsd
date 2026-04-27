package protocol

import "testing"

func TestRegReply(t *testing.T) {
	got := RegReply("42")
	want := "reg:42;status:0;"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestReceiveACK(t *testing.T) {
	got := ReceiveACK("abc123")
	want := "RECEIVE abc123 OK"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestHandle_Req(t *testing.T) {
	p := Handle(";foo;req:7;bar")
	if p.Kind != KindReq || p.ReqNum != "7" || p.ShouldFlush {
		t.Fatalf("unexpected: %+v", p)
	}
	p2 := Handle("req:10")
	if !p2.ShouldFlush {
		t.Fatal("req:10 should flush")
	}
}

func TestHandle_Receive(t *testing.T) {
	text := "RECEIVE:rid1;id:goip_2;srcnum:38067;msg:hello%20world;pass:secret"
	p := Handle(text)
	if p.Kind != KindReceive || p.Recvid != "rid1" {
		t.Fatalf("unexpected: %+v", p)
	}
	r := p.Receive
	if r.GoipID != "goip_2" || r.Srcnum != "38067" || r.Msg != "hello world" || r.Pass != "secret" {
		t.Fatalf("receive: %+v", r)
	}
	ch := GSMChannelID("goip_2")
	if ch == nil || *ch != 2 {
		t.Fatalf("gsm channel: %v", ch)
	}
}

func TestMaskSecrets(t *testing.T) {
	s := "id:x;pass:secret123;end"
	if got := MaskSecrets(s); got != "id:x;pass:***;end" {
		t.Fatalf("got %q", got)
	}
}

func TestParseDatagram_Bytes(t *testing.T) {
	b := []byte{0xFF, 'A'}
	s := ParseDatagram(b)
	want := string(rune(0xFFFD)) + "A" // U+FFFD + literal A, like Python UTF-8 replace
	if s != want {
		t.Fatalf("got %q want %q", s, want)
	}
}
