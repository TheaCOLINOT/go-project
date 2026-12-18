package integration

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDemoMigrations(t *testing.T) {
	files, err := filepath.Glob("../../migrations/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("migrations introuvables : %v", err)
	}
	initSQL, err := os.ReadFile("../demo/init.sql")
	if err != nil {
		t.Fatal(err)
	}
	var expected, included []string
	for _, file := range files {
		expected = append(expected, "/scripts/"+filepath.Base(file))
	}
	for line := range strings.SplitSeq(string(initSQL), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == `\i` {
			included = append(included, fields[1])
		}
	}
	if !slices.Equal(included, expected) {
		t.Fatalf("migrations de la démo : %v, attendu %v", included, expected)
	}
}
