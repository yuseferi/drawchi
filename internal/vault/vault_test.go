package vault

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"

	"github.com/yuseferi/drawchi/internal/provider"
	"github.com/yuseferi/drawchi/internal/session"
)

func TestEnvelopeCacheAndVerifier(t *testing.T) {
	key, err := Derive("password", []byte("salt"), 1)
	if err != nil || fmtHex(key) != "120fb6cffcf8b32c43e7225256c4f837a86548c92ccc35480805987cb70be17b" {
		t.Fatalf("KDF: %x %v", key, err)
	}
	v := New(session.NewMemoryStore())
	if _, err = v.Enable("correct horse battery"); err != nil {
		t.Fatal(err)
	}
	data, err := v.Seal([]byte("secret scene"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("secret scene")) {
		t.Fatal(string(data))
	}
	if len(v.cache) != 1 {
		t.Fatal(len(v.cache))
	}
	var cached []byte
	for _, k := range v.cache {
		cached = k
	}
	for i := 0; i < 2; i++ {
		p, err := v.Open(data)
		if err != nil || string(p) != "secret scene" || len(v.cache) != 1 {
			t.Fatal(string(p), err, len(v.cache))
		}
		for _, k := range v.cache {
			if &k[0] != &cached[0] {
				t.Fatal("derived file key was replaced")
			}
		}
	}
	var env envelope
	if err := json.Unmarshal(data, &env); err != nil {
		t.Fatal(err)
	}
	env.Data[0] ^= 1
	bad, _ := json.Marshal(env)
	if _, err = v.Open(bad); !errors.Is(err, provider.ErrBadPassphrase) {
		t.Fatal(err)
	}
	if _, err = v.Lock(); err != nil || len(v.cache) != 0 {
		t.Fatal(err)
	}
	if _, err = v.Open(data); !errors.Is(err, provider.ErrLocked) {
		t.Fatal(err)
	}
	if _, err = v.Unlock("wrong password"); !errors.Is(err, provider.ErrBadPassphrase) {
		t.Fatal(err)
	}
	if _, err = v.Unlock("correct horse battery"); err != nil {
		t.Fatal(err)
	}
	if p, err := v.Open(data); err != nil || string(p) != "secret scene" || len(v.cache) != 1 {
		t.Fatal(string(p), err)
	}
	other := New(session.NewMemoryStore())
	if _, err := other.Enable("another long password"); err != nil {
		t.Fatal(err)
	}
	if _, err := other.Open(data); !errors.Is(err, provider.ErrBadPassphrase) {
		t.Fatal(err)
	}
}

func TestPassphraseEnvelope(t *testing.T) {
	sealed, err := SealWithPassphrase("correct horse battery", []byte("scene"))
	if err != nil {
		t.Fatal(err)
	}
	opened, err := OpenWithPassphrase("correct horse battery", sealed)
	if err != nil || string(opened) != "scene" {
		t.Fatal(string(opened), err)
	}
	if _, err := OpenWithPassphrase("wrong passphrase", sealed); !errors.Is(err, provider.ErrBadPassphrase) {
		t.Fatal(err)
	}
	// The envelope is interchangeable with an unlocked Manager profile.
	manager := New(session.NewMemoryStore())
	if _, err := manager.Enable("correct horse battery"); err != nil {
		t.Fatal(err)
	}
	opened, err = manager.Open(sealed)
	if err != nil || string(opened) != "scene" {
		t.Fatal(string(opened), err)
	}
}

func fmtHex(b []byte) string {
	const hex = "0123456789abcdef"
	out := make([]byte, len(b)*2)
	for i, v := range b {
		out[2*i] = hex[v>>4]
		out[2*i+1] = hex[v&15]
	}
	return string(out)
}

func BenchmarkDerive(b *testing.B) {
	for b.Loop() {
		if _, err := Derive("correct horse battery", []byte("0123456789abcdef"), Iterations); err != nil {
			b.Fatal(err)
		}
	}
}
