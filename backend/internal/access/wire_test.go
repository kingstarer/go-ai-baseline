package access

import "testing"

func TestOnlineListCompletenessAndCountAreIndependent(t *testing.T) {
	complete := onlineList{complete: true}
	if online, known := complete.resolve(1); online || !known {
		t.Fatalf("complete empty list: online=%v known=%v", online, known)
	}
	truncated := onlineList{complete: false, ids: []int64{1}, count: 1}
	if _, known := truncated.resolve(1); known {
		t.Fatal("truncated list treated as authoritative")
	}
	wrongCount := onlineList{complete: true, ids: []int64{1}, count: 2}
	if _, known := wrongCount.resolve(1); known {
		t.Fatal("list with inconsistent declared count treated as authoritative")
	}
}

func TestBConfigUnitAndFractionalSeconds(t *testing.T) {
	b := newSimulator(simProtocol{unitsPerSecond: 1000, intervalUnit: "ms"})
	if value, issue := b.decodeInterval(30_000, "ms"); value != int64(30) || issue != "" {
		t.Fatalf("30 seconds = %v, issue %q", value, issue)
	}
	if value, issue := b.decodeInterval(30_001, "ms"); value != nil || issue != "invalid_interval_unit" {
		t.Fatalf("fractional seconds = %v, issue %q", value, issue)
	}
	if value, issue := b.decodeInterval(30, "ticks"); value != nil || issue != "invalid_interval_unit" {
		t.Fatalf("unknown unit = %v, issue %q", value, issue)
	}
}
