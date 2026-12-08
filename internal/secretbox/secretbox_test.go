package secretbox

import "testing"

func TestSealOpen(t *testing.T) {
	raw := make([]byte, KeySize)
	for i := range raw {
		raw[i] = byte(i)
	}
	k, err := New(raw)
	if err != nil {
		t.Fatal(err)
	}
	blob, err := k.Seal([]byte("gho_secret"))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := k.Open(blob)
	if err != nil {
		t.Fatal(err)
	}
	if string(plain) != "gho_secret" {
		t.Fatalf("got %q", plain)
	}
	other, _ := New(make([]byte, KeySize))
	if _, err := other.Open(blob); err == nil {
		t.Fatal("wrong key must fail")
	}
}
