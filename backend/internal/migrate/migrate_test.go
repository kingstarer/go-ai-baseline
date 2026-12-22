package migrate

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestVersionParsingAndOrdering(t *testing.T) {
	cases := []struct {
		name   string
		want   string
		wantOK bool
	}{
		{"V1__init.sql", "1", true},
		{"V20261221_01__add_index.sql", "20261221_01", true},
		{"0001_init.sql", "", false},
		{"V1__Init.sql", "", false},
		{"V1__init.SQL", "", false},
		{"V__init.sql", "", false},
		{"v1__init.sql", "", false},
	}
	for _, tc := range cases {
		got, ok := versionFromScript(tc.name)
		if ok != tc.wantOK || got != tc.want {
			t.Fatalf("versionFromScript(%q) = (%q, %v), want (%q, %v)", tc.name, got, ok, tc.want, tc.wantOK)
		}
	}

	ordered := []string{"1", "2", "20261221_01", "20261221_02", "20261222_01"}
	for i := 0; i+1 < len(ordered); i++ {
		if compareVersions(ordered[i], ordered[i+1]) >= 0 {
			t.Fatalf("expected %s < %s", ordered[i], ordered[i+1])
		}
		if compareVersions(ordered[i+1], ordered[i]) <= 0 {
			t.Fatalf("expected %s > %s", ordered[i+1], ordered[i])
		}
	}
	if compareVersions("1", "1") != 0 {
		t.Fatal("equal versions should compare equal")
	}
}

func TestLoadFSSortsByVersionAndRejectsBadNames(t *testing.T) {
	fsys := fstest.MapFS{
		"V20261221_01__later.sql": &fstest.MapFile{Data: []byte("select 1;")},
		"V1__init.sql":            &fstest.MapFile{Data: []byte("select 2;")},
		"notes.txt":               &fstest.MapFile{Data: []byte("ignored")},
	}
	got, err := loadFS(fsys)
	if err != nil {
		t.Fatalf("loadFS() error = %v", err)
	}
	if len(got) != 2 || got[0].Label != "V1" || got[1].Label != "V20261221_01" {
		t.Fatalf("loadFS() order = %+v", got)
	}
	if len(got[0].Checksum) != 64 {
		t.Fatalf("checksum = %q, want sha256 hex", got[0].Checksum)
	}

	bad := fstest.MapFS{"0001_init.sql": &fstest.MapFile{Data: []byte("select 1;")}}
	if _, err := loadFS(bad); err == nil || !strings.Contains(err.Error(), "invalid migration file name") {
		t.Fatalf("loadFS(bad) error = %v, want invalid name", err)
	}

	dup := fstest.MapFS{
		"V1__a.sql": &fstest.MapFile{Data: []byte("select 1;")},
		"V1__b.sql": &fstest.MapFile{Data: []byte("select 1;")},
	}
	if _, err := loadFS(dup); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("loadFS(dup) error = %v, want duplicate", err)
	}
}

func TestPlan(t *testing.T) {
	local, err := loadFS(fstest.MapFS{
		"V1__init.sql":           &fstest.MapFile{Data: []byte("select 1;")},
		"V2__seed.sql":           &fstest.MapFile{Data: []byte("select 2;")},
		"V20261221_01__more.sql": &fstest.MapFile{Data: []byte("select 3;")},
	})
	if err != nil {
		t.Fatal(err)
	}
	row := func(m Migration) appliedRow {
		return appliedRow{Version: m.Version, Script: m.Script, Checksum: m.Checksum}
	}

	pending, err := plan(local, nil)
	if err != nil || len(pending) != 3 {
		t.Fatalf("plan(empty) = %v, %v; want 3 pending", pending, err)
	}

	pending, err = plan(local, []appliedRow{row(local[0])})
	if err != nil || len(pending) != 2 || pending[0].Label != "V2" {
		t.Fatalf("plan(partial) = %+v, %v", pending, err)
	}

	pending, err = plan(local, []appliedRow{row(local[0]), row(local[1]), row(local[2])})
	if err != nil || len(pending) != 0 {
		t.Fatalf("plan(all applied) = %v, %v; want 0 pending", pending, err)
	}

	tampered := row(local[0])
	tampered.Checksum = strings.Repeat("0", 64)
	if _, err := plan(local, []appliedRow{tampered}); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("plan(tampered) error = %v, want checksum mismatch", err)
	}

	renamed := row(local[0])
	renamed.Script = "V1__renamed.sql"
	if _, err := plan(local, []appliedRow{renamed}); err == nil || !strings.Contains(err.Error(), "renamed") {
		t.Fatalf("plan(renamed) error = %v, want rename error", err)
	}

	missing := appliedRow{Version: "99", Script: "V99__gone.sql", Checksum: strings.Repeat("a", 64)}
	if _, err := plan(local, []appliedRow{missing}); err == nil || !strings.Contains(err.Error(), "missing from embedded") {
		t.Fatalf("plan(missing) error = %v, want missing error", err)
	}

	outOfOrder := []appliedRow{row(local[0]), row(local[2])}
	if _, err := plan(local, outOfOrder); err == nil || !strings.Contains(err.Error(), "out-of-order") {
		t.Fatalf("plan(outOfOrder) error = %v, want out-of-order error", err)
	}
}
