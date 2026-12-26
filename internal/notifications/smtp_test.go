package notifications

import (
	"net"
	"testing"
	"time"
)

// A server that accepts and then says nothing must not hang the sender.
func TestSMTPGivesUpOnSilentServer(t *testing.T) {
	old := smtpTimeout
	smtpTimeout = 200 * time.Millisecond
	defer func() { smtpTimeout = old }()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		conn, err := listener.Accept()
		if err == nil {
			defer conn.Close()
			time.Sleep(3 * time.Second)
		}
	}()

	start := time.Now()
	err = sendEmailOpportunisticTLS(listener.Addr().String(), "127.0.0.1", nil, "a@x.test", "b@x.test", []byte("hi"))
	if err == nil || time.Since(start) > 2*time.Second {
		t.Fatalf("err = %v after %v", err, time.Since(start))
	}
}

func TestDispatchDoesNotBlock(t *testing.T) {
	release := make(chan struct{})
	start := time.Now()
	dispatch("test", func() error { <-release; return nil })
	close(release)
	if time.Since(start) > time.Second {
		t.Fatal("dispatch waited for the send")
	}
}
