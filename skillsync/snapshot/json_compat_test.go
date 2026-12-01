package snapshot

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSnapshotLegacyDescriptorBytesAndArchiveHash(t *testing.T) {
	descriptor, content := fixture(t)
	captured, err := Capture(content)
	if err != nil {
		t.Fatal(err)
	}
	normalized, err := captured.NormalizeDescriptor(descriptor)
	if err != nil {
		t.Fatal(err)
	}
	want, err := json.Marshal(normalized)
	if err != nil {
		t.Fatal(err)
	}
	got, err := captured.DescriptorJSON(descriptor)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("descriptor=%q error=%v want=%q", got, err, want)
	}
	artifact, err := Pack(descriptor, content)
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(artifact)
	if got := hex.EncodeToString(hash[:]); got != "41685f9f8bc2bb9f608fe2d22eb1d16a358bfbb0092fc9fb4583f33f1dd86229" {
		t.Fatalf("archive hash=%s", got)
	}
	dir := filepath.Join(t.TempDir(), "embed")
	if err := captured.WriteEmbedDirectory(dir, descriptor); err != nil {
		t.Fatal(err)
	}
	want, err = json.MarshalIndent(normalized, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got, err = os.ReadFile(filepath.Join(dir, descriptorName))
	if err != nil || !bytes.Equal(got, append(want, '\n')) {
		t.Fatalf("embed bytes=%q error=%v want=%q", got, err, want)
	}
}
