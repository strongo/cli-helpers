package skillsync

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestStateAndRecoveryLegacyBytes(t *testing.T) {
	dir := t.TempDir()
	entry := contractPluginState(t)
	entry.SyncedAt = time.Date(2026, 1, 2, 3, 4, 5, 600, time.UTC)
	entry.SupplierCLIVersions = map[string]string{"strongo/tool": "1.2.3"}
	s := state{Schema: stateSchema, Plugins: map[string]pluginState{"strongo/plugin": entry}}
	want, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := writeState(dir, s); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(statePath(dir))
	if err != nil || !bytes.Equal(got, append(want, '\n')) {
		t.Fatalf("state bytes=%q error=%v want=%q", got, err, want)
	}
	decoded, err := readState(dir)
	if err != nil || !reflect.DeepEqual(s, decoded) {
		t.Fatalf("state roundtrip=%#v error=%v", decoded, err)
	}
	tx := transaction{dir: dir, id: transactionPrefix + strings.Repeat("a", 32), changes: []txChange{{Name: "alpha", Old: "<>&\u2028雪", New: "new", Existed: false}}}
	want, err = json.Marshal(recoveryJournal{Schema: 2, ID: strings.TrimPrefix(tx.id, transactionPrefix), Transaction: tx.id, Changes: []recoveryChange{recoveryChange(tx.changes[0])}})
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.writeJournal(); err != nil {
		t.Fatal(err)
	}
	got, err = os.ReadFile(filepath.Join(dir, recoveryFileName))
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("journal bytes=%q error=%v want=%q", got, err, want)
	}
}
