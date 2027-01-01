package engine

import (
	"context"
	"os"
	"testing"

	"poe2filter/internal/filtereval"
)

// A filter made without writing it is the one a run writes: after
// "poe2filter -headless -data <dir> -out <file>", with
// POE2_APP_DIR=<dir> POE2_FILTER_FILE=<file>.
func TestComposeIsWhatARunWrites(t *testing.T) {
	dir, file := os.Getenv("POE2_APP_DIR"), os.Getenv("POE2_FILTER_FILE")
	if dir == "" || file == "" {
		t.Skip("POE2_APP_DIR and POE2_FILTER_FILE are not set")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	e := New(Options{Dir: dir, OutPath: file})
	got, err := e.Compose(context.Background(), e.Config())
	if err != nil {
		t.Fatal(err)
	}
	want, made := filtereval.Parse(string(raw)), filtereval.Parse(got.Text)
	if len(want) != len(made) {
		t.Fatalf("%d rules, the file has %d", len(made), len(want))
	}
	for i := range want {
		if want[i].Text != made[i].Text {
			t.Errorf("line %d differs:\n%s\n---\n%s", want[i].Line, want[i].Text, made[i].Text)
		}
	}
}
