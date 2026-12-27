package capture

import "testing"

func TestPcapngWallPrecision(t *testing.T) {
	// A 2^30 units-per-second interface (binary tsresol): one second is 2^30
	// ticks, so tick 2^29 is exactly half a second.
	got, ok := pcapngWall(0, 1<<29, 1<<30)
	if !ok || got != 500_000 {
		t.Fatalf("2^30 units: got %d ok=%v, want 500000 true", got, ok)
	}
	// 3e7 ticks of a 1e7-per-second interface = 3 seconds.
	got, ok = pcapngWall(0, 30_000_000, 10_000_000)
	if !ok || got != 3_000_000 {
		t.Fatalf("10^7 units: got %d ok=%v, want 3000000 true", got, ok)
	}
	// Default microsecond resolution passes through unchanged.
	usTs := uint64(1_700_000_000_000_000)
	got, ok = pcapngWall(uint32(usTs>>32), uint32(usTs), 1_000_000)
	if !ok || got != 1_700_000_000_000_000 {
		t.Fatalf("microseconds: got %d ok=%v", got, ok)
	}
	// Large timestamps must not overflow: ~1.7e9 seconds in nanoseconds.
	nsTs := uint64(1_700_000_000_000_000_000)
	got, ok = pcapngWall(uint32(nsTs>>32), uint32(nsTs), 1_000_000_000)
	if !ok || got != 1_700_000_000_000_000 {
		t.Fatalf("nanoseconds: got %d ok=%v", got, ok)
	}
	// Zero stays unknown.
	if _, ok = pcapngWall(0, 0, 1_000_000); ok {
		t.Fatal("zero timestamp must be unknown")
	}
}
