package netexplain

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

type faultConn struct {
	net.Conn
	deadlines    atomic.Int32
	closes       atomic.Int32
	failDeadline int32
	failClose    bool
}

func (c *faultConn) SetDeadline(d time.Time) error {
	if c.deadlines.Add(1) == c.failDeadline {
		return errors.New("injected deadline failure")
	}
	return c.Conn.SetDeadline(d)
}
func (c *faultConn) Close() error {
	c.closes.Add(1)
	err := c.Conn.Close()
	if c.failClose {
		return errors.Join(err, io.ErrClosedPipe)
	}
	return err
}

func TestConnectionErrors(t *testing.T) {
	for _, tc := range []struct {
		name       string
		deadline   int32
		closeError bool
		want       string
	}{
		{"initial deadline", 1, false, "FAILED"},
		{"cancel deadline", 2, false, "CANCELED"},
		{"socket cleanup", 0, true, "CLEANUP_FAILED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			client, peer := net.Pipe()
			defer checkClose(t, peer)
			c := &faultConn{Conn: client, failDeadline: tc.deadline, failClose: tc.closeError}
			e := engine{dial: func(context.Context, string, string) (net.Conn, error) { return c, nil }}
			done := make(chan error, 1)
			if err := peer.SetDeadline(time.Now().Add(time.Second)); err != nil {
				t.Fatal(err)
			}
			go func() {
				if tc.deadline == 1 {
					_, err := peer.Read(make([]byte, 1))
					if err != io.EOF {
						done <- fmt.Errorf("expected EOF, got %v", err)
						return
					}
					done <- nil
					return
				}
				reader := bufio.NewReader(peer)
				for {
					line, err := reader.ReadString('\n')
					if err != nil {
						done <- err
						return
					}
					if line == "\r\n" {
						break
					}
				}
				if tc.deadline == 2 {
					cancel()
					done <- nil
					return
				}
				_, err := fmt.Fprint(peer, "HTTP/1.1 200 OK\r\n\r\n")
				done <- err
			}()
			r := e.check(ctx, mustOptions(t, "http://127.0.0.1", "--timeout=2s"))
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if c.closes.Load() != 1 || r.V4.Status != tc.want || r.Status == "PASS" {
				t.Fatal(c.closes.Load(), r)
			}
		})
	}
}

func TestHeaderOnlyGET(t *testing.T) {
	client, peer := net.Pipe()
	defer checkClose(t, peer)
	done := make(chan error, 1)
	go func() {
		if err := peer.SetDeadline(time.Now().Add(time.Second)); err != nil {
			done <- err
			return
		}
		reader := bufio.NewReader(peer)
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				done <- err
				return
			}
			if line == "\r\n" {
				break
			}
		}
		_, err := fmt.Fprint(peer, "HTTP/1.1 103 Early Hints\r\n\r\nHTTP/1.1 200 OK\r\nContent-Length: 1000000000\r\n\r\n")
		if err == nil {
			_, err = peer.Read(make([]byte, 1))
			switch err {
			case io.EOF:
				err = nil
			case nil:
				err = errors.New("unexpected data")
			}
		}
		done <- err
	}()
	e := engine{dial: func(context.Context, string, string) (net.Conn, error) { return client, nil }}
	a := e.request(t.Context(), mustOptions(t, "http://127.0.0.1", "--timeout=500ms"), "127.0.0.1", "GET")
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if a.Code != 200 || a.HTTP.Status != "PASS" {
		t.Fatal(a)
	}
}

type partialWriter struct{ writes int }

func (p *partialWriter) Write(b []byte) (int, error) {
	p.writes++
	if p.writes == 2 {
		return 1, io.ErrClosedPipe
	}
	return len(b), nil
}
func TestRenderErrors(t *testing.T) {
	w := new(partialWriter)
	if err := newReport().render(w, true, true); !errors.Is(err, io.ErrClosedPipe) || w.writes != 2 {
		t.Fatal(err, w.writes)
	}
	for _, args := range [][]string{{"check", "169.254.169.254"}, {"check", "169.254.169.254", "--json"}} {
		if got := run(t.Context(), args, failingWriter{}, io.Discard, false, engine{}); got != 6 {
			t.Fatal(got)
		}
	}
}
