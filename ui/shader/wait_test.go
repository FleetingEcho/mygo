package shader

import "testing"

func TestWait(t *testing.T) {
	s, err := Compile(`package main

func Fragment(dst vec4, pos vec2) vec4 {
	return vec4(pos/rectSize(), 0, 1)
}
`)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Wait(); err != nil {
		t.Fatal(err)
	}
}
