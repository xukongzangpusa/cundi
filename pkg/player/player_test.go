// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com
package player

import (
	"context"
	"crypto/sha256"
	"errors"
	"image"
	"io"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// openFixture opens the committed clip. The path is relative to this package, so
// the test never depends on a camera, a node or the network.
func openFixture(t *testing.T, opts ...Option) *Stream {
	t.Helper()
	path, err := filepath.Abs("testdata/sample.flv")
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(context.Background(), path, opts...)
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// silentServer accepts connections and never answers, so a pull blocks until the
// watchdog or the caller interrupts it. accepted fires once a client connects.
func silentServer(t *testing.T) (url string, accepted <-chan struct{}) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	acc := make(chan struct{}, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		var conns []net.Conn
		defer func() {
			for _, c := range conns {
				_ = c.Close()
			}
		}()
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			conns = append(conns, conn)
			select {
			case acc <- struct{}{}:
			default:
			}
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		<-done
	})
	return "http://" + ln.Addr().String() + "/live.flv", acc
}

func TestOpenDecodesFirstFrame(t *testing.T) {
	s := openFixture(t)
	if w, h := s.Size(); w != 320 || h != 240 {
		t.Fatalf("Size = %dx%d, want 320x240", w, h)
	}
	if !strings.HasSuffix(s.URL(), "sample.flv") {
		t.Fatalf("URL = %q, want the fixture path", s.URL())
	}
	f, err := s.Next()
	if err != nil {
		t.Fatalf("first Next: %v", err)
	}
	if f.Image == nil {
		t.Fatal("first frame has a nil image")
	}
	if b := f.Image.Bounds(); b.Dx() != 320 || b.Dy() != 240 {
		t.Fatalf("first frame bounds = %v, want 320x240", b)
	}
	if f.Duration <= 0 {
		t.Fatalf("first frame duration = %s, want positive", f.Duration)
	}
}

func TestNextUntilEOF(t *testing.T) {
	s := openFixture(t)
	count := 0
	for {
		f, err := s.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("frame %d: %v", count, err)
		}
		if f.Image == nil {
			t.Fatalf("frame %d has a nil image", count)
		}
		count++
		if count > 1000 {
			t.Fatal("decode ran away past 1000 frames")
		}
	}
	// The clip is 2.133 s at 15 fps, so about 32 pictures.
	if count < 20 {
		t.Fatalf("decoded only %d frames, want at least 20", count)
	}
	if _, err := s.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("Next after EOF = %v, want io.EOF", err)
	}
	t.Logf("decoded %d frames before EOF", count)
}

func TestRewindReplaysFirstFrame(t *testing.T) {
	s := openFixture(t)
	first, err := s.Next()
	if err != nil {
		t.Fatal(err)
	}
	// The picture buffer is reused, so snapshot the bytes before draining.
	firstSum := sha256.Sum256(first.Image.(*image.RGBA).Pix)
	for {
		_, err := s.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Rewind(); err != nil {
		t.Fatalf("Rewind: %v", err)
	}
	again, err := s.Next()
	if err != nil {
		t.Fatalf("Next after Rewind: %v", err)
	}
	againSum := sha256.Sum256(again.Image.(*image.RGBA).Pix)
	if firstSum != againSum {
		t.Fatal("Rewind did not replay the identical first frame")
	}
}

func TestWithMaxHeightKeepsAspect(t *testing.T) {
	s := openFixture(t, WithMaxHeight(120))
	if w, h := s.Size(); w != 160 || h != 120 {
		t.Fatalf("Size = %dx%d, want 160x120", w, h)
	}
	f, err := s.Next()
	if err != nil {
		t.Fatal(err)
	}
	if b := f.Image.Bounds(); b.Dx() != 160 || b.Dy() != 120 {
		t.Fatalf("frame bounds = %v, want 160x120", b)
	}
}

// TestSetMaxHeightRescales covers resizing the grid while a stream plays: the
// destination size has to be part of the scale context's key, or the picture
// keeps the size chosen for the previous split.
func TestSetMaxHeightRescales(t *testing.T) {
	s := openFixture(t, WithMaxHeight(120))
	check := func(want string, stage string) {
		t.Helper()
		f, err := s.Next()
		if err != nil {
			t.Fatalf("%s: %v", stage, err)
		}
		if b := f.Image.Bounds(); b.String() != want {
			t.Fatalf("%s: bounds = %v, want %s", stage, b, want)
		}
	}
	check("(0,0)-(160,120)", "capped")
	s.SetMaxHeight(0)
	check("(0,0)-(320,240)", "uncapped")
	s.SetMaxHeight(90)
	check("(0,0)-(120,90)", "recapped")
}

func TestCloseThenNext(t *testing.T) {
	s := openFixture(t)
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := s.Next(); !errors.Is(err, ErrClosed) {
		t.Fatalf("Next after Close = %v, want ErrClosed", err)
	}
	if err := s.Rewind(); !errors.Is(err, ErrClosed) {
		t.Fatalf("Rewind after Close = %v, want ErrClosed", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

func TestOpenRejectsBadOptions(t *testing.T) {
	if _, err := Open(context.Background(), "testdata/sample.flv", WithTimeout(0)); err == nil {
		t.Fatal("want an error for a zero timeout")
	}
	if _, err := Open(context.Background(), "testdata/sample.flv", WithMaxHeight(-1)); err == nil {
		t.Fatal("want an error for a negative max height")
	}
}

func TestOpenMissingFile(t *testing.T) {
	s, err := Open(context.Background(), "testdata/does-not-exist.flv", WithTimeout(time.Second))
	if err == nil {
		_ = s.Close()
		t.Fatal("want an error for a missing file")
	}
}

func TestOpenTimeoutOnSilentServer(t *testing.T) {
	url, _ := silentServer(t)
	// The outer deadline is a safety net: if the player watchdog were broken the
	// open would hang until it fires, and elapsed would exceed the bound below.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	start := time.Now()
	s, err := Open(ctx, url, WithTimeout(300*time.Millisecond))
	elapsed := time.Since(start)
	if err == nil {
		_ = s.Close()
		t.Fatal("want an error from a server that never answers")
	}
	if elapsed > 2*time.Second {
		t.Fatalf("watchdog did not fire in time: %s (err=%v)", elapsed, err)
	}
	t.Logf("silent server open failed after %s: %v", elapsed.Round(time.Millisecond), err)
}

func TestOpenContextCancelled(t *testing.T) {
	url, accepted := silentServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		s, err := Open(ctx, url, WithTimeout(10*time.Second))
		if err == nil {
			_ = s.Close()
		}
		done <- err
	}()
	select {
	case <-accepted:
	case <-time.After(3 * time.Second):
		t.Fatal("client never connected to the silent server")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Open error = %v, want context.Canceled", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("cancelling the context did not interrupt the open")
	}
}

// Interrupting a closed stream must be a no-op. astiav's IOInterrupter has no
// nil check of its own: calling Interrupt after teardown dereferenced the freed
// C object and killed the process with 0xc0000005 instead of panicking.
func TestInterruptAfterCloseIsSafe(t *testing.T) {
	s := openFixture(t)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s.Interrupt()
	if err := s.Rewind(); err == nil {
		t.Fatal("Rewind on a closed stream should fail")
	}
}

// A cancellation landing while a failing open unwinds used to race the teardown
// that frees the interrupter. The watcher is joined before shutdown now, so the
// 300 iterations below only have to not crash.
func TestCancelDuringFailedOpenIsSafe(t *testing.T) {
	for i := 0; i < 300; i++ {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		s, err := Open(ctx, "testdata/does-not-exist.flv", WithTimeout(time.Second))
		if err == nil {
			_ = s.Close()
			t.Fatal("expected an error")
		}
	}
}

// Interrupt from several goroutines while Close frees the contexts: the cells
// stop a stream on the main thread while the decoder may still be unwinding.
func TestInterruptWhileClosingIsSafe(t *testing.T) {
	for i := 0; i < 20; i++ {
		s := openFixture(t)
		var wg sync.WaitGroup
		for j := 0; j < 4; j++ {
			wg.Add(1)
			go func() { defer wg.Done(); s.Interrupt() }()
		}
		wg.Add(1)
		go func() { defer wg.Done(); _ = s.Close() }()
		wg.Wait()
	}
}
