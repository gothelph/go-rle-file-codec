package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("abcabc"), bytes.Repeat([]byte{0}, 65536), {0, 1, 255, 255, 10}} {
		var compressed, restored bytes.Buffer
		if err := encode(bytes.NewReader(data), &compressed, 1000000); err != nil {
			t.Fatal(err)
		}
		if err := decode(&compressed, &restored, 1000000); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(data, restored.Bytes()) {
			t.Fatal("round trip changed bytes")
		}
	}
}

func TestCorruptAndLimitedStreams(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("wrong"), append(append([]byte{}, magic...), 1, 0), append(append([]byte{}, magic...), 0, 0, 65)} {
		if err := decode(bytes.NewReader(data), &bytes.Buffer{}, 100); err == nil {
			t.Fatalf("accepted malformed stream %v", data)
		}
	}
	var encoded bytes.Buffer
	if err := encode(bytes.NewReader([]byte("aaaa")), &encoded, 4); err != nil {
		t.Fatal(err)
	}
	if err := decode(&encoded, &bytes.Buffer{}, 3); err == nil {
		t.Fatal("decoded limit ignored")
	}
	if err := encode(bytes.NewReader([]byte("abcd")), &bytes.Buffer{}, 3); err == nil {
		t.Fatal("input limit ignored")
	}
}

func TestOutputProtectionAndCleanup(t *testing.T) {
	dir := t.TempDir()
	source, output := filepath.Join(dir, "source"), filepath.Join(dir, "output")
	if err := os.WriteFile(source, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := transform("compress", source, output, 100); err == nil {
		t.Fatal("overwrote existing output")
	}
	data, _ := os.ReadFile(output)
	if string(data) != "keep" {
		t.Fatal("existing bytes changed")
	}
	partial := filepath.Join(dir, "partial")
	if err := transform("decompress", source, partial, 100); err == nil {
		t.Fatal("accepted invalid archive")
	}
	if _, err := os.Stat(partial); !os.IsNotExist(err) {
		t.Fatal("partial output not cleaned up")
	}
}
