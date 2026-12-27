package terminal

import (
	"net"
	"os"
	"os/signal"
	"syscall"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/terminal/internal/pty"
)

// outlivesHangup, set to an address, has TestOutlivesHangup stand in for a
// program that a hangup does not end; it dials the address once that is so.
const outlivesHangup = "TERMINAL_TEST_OUTLIVES_HANGUP"

func TestOutlivesHangup(t *testing.T) {
	address := os.Getenv(outlivesHangup)
	if address == "" {
		t.Skip("run by TestCloseWhileStarting")
	}
	signal.Ignore(syscall.SIGHUP)
	leaveConsole()
	if _, err := net.Dial("tcp", address); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Minute)
}

// A terminal closed while its program starts ends the program as Close does
// one that runs, also one that the hangup does not end.
func TestCloseWhileStarting(t *testing.T) {
	loadLib(t)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var term *Terminal
	created, started := make(chan struct{}), make(chan *pty.PTY, 1)
	original := startPTY
	defer func() { startPTY = original }()
	startPTY = func(o pty.Options) (*pty.PTY, error) {
		<-created
		proc, err := pty.Start(o)
		if err == nil {
			if conn, err := l.Accept(); err == nil {
				defer conn.Close()
			}
			term.Close()
			started <- proc
		}
		return proc, err
	}
	term, err = New(Options{Command: []string{self, "-test.run=^TestOutlivesHangup$"}, Env: []string{outlivesHangup + "=" + l.Addr().String()}})
	if err != nil {
		t.Fatal(err)
	}
	close(created)
	hang := time.After(20 * time.Second)
	var proc *pty.PTY
	select {
	case proc = <-started:
	case <-hang:
		t.Fatal("the program did not start")
	}
	defer proc.Kill()
	select {
	case <-proc.Exited():
	case <-hang:
		t.Fatal("the program outlived its terminal")
	}
	select {
	case <-term.Done():
	case <-hang:
		t.Fatal("Done was not closed")
	}
}

// WaitClosed returns once the program of a closed terminal is gone, also one
// that outlives the hangup, for an app that quits right after Close.
func TestWaitClosed(t *testing.T) {
	loadLib(t)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	term, err := New(Options{Command: []string{self, "-test.run=^TestOutlivesHangup$"}, Env: []string{outlivesHangup + "=" + l.Addr().String()}})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	term.Close()
	if !WaitClosed(10 * time.Second) {
		t.Fatal("the program goes on")
	}
	// Its end closes the connection.
	conn.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := conn.Read(make([]byte, 1)); err == nil || os.IsTimeout(err) {
		t.Fatalf("the program was still there: %v", err)
	}
}
