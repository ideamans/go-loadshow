package h264encoder

import (
	"bytes"
	"testing"
)

func TestFrameTimerHoldsFramesForTheirDuration(t *testing.T) {
	var buf bytes.Buffer
	tm := frameTimer{fps: 10}
	// 0ms: A, 300ms: B, 400ms: C（最後） → A を3コマ、B を1コマ、C を1コマ
	for _, f := range []struct {
		pix byte
		ts  int
	}{{'A', 0}, {'B', 300}, {'C', 400}} {
		if err := tm.push(&buf, []byte{f.pix}, f.ts); err != nil {
			t.Fatal(err)
		}
	}
	if err := tm.finish(&buf); err != nil {
		t.Fatal(err)
	}
	if got := buf.String(); got != "AAABC" {
		t.Fatalf("got %q, want %q", got, "AAABC")
	}
}

func TestFrameTimerDropsFramesShorterThanOneTick(t *testing.T) {
	var buf bytes.Buffer
	tm := frameTimer{fps: 10}
	_ = tm.push(&buf, []byte{'A'}, 0)
	_ = tm.push(&buf, []byte{'B'}, 30) // A は1コマに満たないので B に置き換わる
	_ = tm.push(&buf, []byte{'C'}, 200)
	_ = tm.finish(&buf)
	if got := buf.String(); got != "BBC" {
		t.Fatalf("got %q, want %q", got, "BBC")
	}
}
