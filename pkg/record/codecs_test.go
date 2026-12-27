package record

import (
	"bytes"
	"testing"
)

// TestH264ParamsAnnexBSkipsEmptyNALU checks the Annex B parameter-set scan
// against back-to-back start codes: an empty NALU must be skipped rather than
// indexed at nalu[0], and the real SPS/PPS after it must still be found.
func TestH264ParamsAnnexBSkipsEmptyNALU(t *testing.T) {
	extra := []byte{
		0x00, 0x00, 0x01, // empty NALU
		0x00, 0x00, 0x01, 0x67, 0x42, 0x00, 0x1f, // SPS
		0x00, 0x00, 0x01, 0x68, 0xce, 0x3c, 0x80, // PPS
	}
	sps, pps, err := h264Params(extra, nil)
	if err != nil {
		t.Fatalf("h264Params: %v", err)
	}
	if !bytes.Equal(sps, []byte{0x67, 0x42, 0x00, 0x1f}) {
		t.Errorf("sps = % x", sps)
	}
	if !bytes.Equal(pps, []byte{0x68, 0xce, 0x3c, 0x80}) {
		t.Errorf("pps = % x", pps)
	}
}
