// 南无飒哆喃三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package capture

import "testing"

// Segments that arrive out of order must be joined in sequence order; an
// overlapping retransmission contributes only its uncovered tail, and a
// segment already fully joined counts as a duplicate.
func TestReassembleTCPOrdersAndTrims(t *testing.T) {
	flow := &tcpFlow{segs: []tcpSeg{
		{seq: 5, data: []byte("fgh")},
		{seq: 0, data: []byte("abcde")},
		{seq: 3, data: []byte("defgh")},
	}}
	blob, gaps, dups, _ := reassembleTCP(flow)
	if got := string(blob); got != "abcdefgh" {
		t.Fatalf("blob = %q, want %q", got, "abcdefgh")
	}
	if gaps != 0 || dups != 1 {
		t.Fatalf("gaps = %d, dups = %d, want 0 and 1", gaps, dups)
	}
}

// Sequence numbers that wrap past 0xFFFFFFFF keep their order and their
// overlapping retransmission is trimmed across the wrap.
func TestReassembleTCPWraps(t *testing.T) {
	flow := &tcpFlow{segs: []tcpSeg{
		{seq: 2, data: []byte("ghi")},
		{seq: 0xFFFFFFFC, data: []byte("abcd")},
		{seq: 0xFFFFFFFE, data: []byte("cdef")},
	}}
	blob, gaps, dups, _ := reassembleTCP(flow)
	if got := string(blob); got != "abcdefghi" {
		t.Fatalf("blob = %q, want %q", got, "abcdefghi")
	}
	if gaps != 0 || dups != 0 {
		t.Fatalf("gaps = %d, dups = %d, want 0 and 0", gaps, dups)
	}
}
