package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/strongo/cli-helpers/skillsync"
)

func legacyDescriptor(raw string) (skillsync.BundleDescriptor, error) {
	var descriptor skillsync.BundleDescriptor
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&descriptor); err != nil {
		return skillsync.BundleDescriptor{}, fmt.Errorf("decode descriptor: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return skillsync.BundleDescriptor{}, errors.New("decode descriptor: trailing JSON content")
	}
	return descriptor, nil
}

func TestReadDescriptorLegacyAcceptanceAndConcreteErrors(t *testing.T) {
	sources := []string{"", `null`, `{}`, `{} {}`, `{} junk`, `{} ,`, `{"unknown":true}`, `{"plugin":{"unknown":true}}`, `{"PLUGIN":{"publisher":"old","PUBLISHER":"new","name":"plugin"},"source":null}`, `{"plugin":{"publisher":"old","publisher":null}}`, `{"plugin":{"publisher":123}}`, `{"executable_paths":[null,"alpha"]}`, `{"plugin":{"publisher":"\ud800"}}`, "{\"plugin\":{\"publisher\":\"\xff\"}}"}
	complete := `{"plugin":{"publisher":"strongo","name":"plugin"}}`
	for i := 0; i < len(complete); i++ {
		sources = append(sources, complete[:i])
	}
	path := filepath.Join(t.TempDir(), "descriptor.json")
	for _, source := range sources {
		if err := os.WriteFile(path, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		want, wantErr := legacyDescriptor(source)
		got, gotErr := readDescriptor(path)
		if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(gotErr, wantErr) {
			t.Fatalf("input=%q got=%#v/%T %#v want=%#v/%T %#v", source, got, gotErr, gotErr, want, wantErr, wantErr)
		}
	}
}
