package protocol

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func loadCorpus(t *testing.T) map[string]json.RawMessage {
	t.Helper()
	p := filepath.Join("..", "..", "..", "protocol", "corpus", "messages.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read corpus: %v", err)
	}
	var c map[string]json.RawMessage
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatalf("parse corpus: %v", err)
	}
	return c
}

func corpusHex(t *testing.T, c map[string]json.RawMessage, key string) []byte {
	t.Helper()
	var obj struct{ Hex string }
	if err := json.Unmarshal(c[key], &obj); err != nil {
		t.Fatalf("corpus %s: %v", key, err)
	}
	b, err := hex.DecodeString(obj.Hex)
	if err != nil {
		t.Fatalf("corpus %s bad hex: %v", key, err)
	}
	return b
}

func TestGoDecodesGoldenCorpus(t *testing.T) {
	c := loadCorpus(t)

	if v, err := DecodeHello(corpusHex(t, c, "hello")); err != nil || v != ProtocolVersion {
		t.Errorf("hello: v=%d err=%v", v, err)
	}
	in, err := DecodeInput(corpusHex(t, c, "input"))
	if err != nil || in.Seq != 4242 || in.MoveX != 1 || in.MoveY != -1 {
		t.Errorf("input: %+v err=%v", in, err)
	}
	snap, err := DecodeSnapshot(corpusHex(t, c, "snapshot"))
	if err != nil || snap.Tick != 99 || snap.AckSeq != 7 || len(snap.Players) != 1 {
		t.Errorf("snapshot: %+v err=%v", snap, err)
	}
}
