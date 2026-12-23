package mail

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/textproto"
	"strings"
	"testing"
	"time"
)

func testSender(t *testing.T, server string) *Sender {
	t.Helper()
	h, p, e := net.SplitHostPort(server)
	if e != nil {
		t.Fatal(e)
	}
	for key, value := range map[string]string{"SMTP_HOST": h, "SMTP_PORT": p, "SMTP_TIMEOUT": "", "SMTP_FROM": "fixture@example.test", "SMTP_TLS_MODE": "none", "SMTP_USERNAME": "", "SMTP_PASSWORD": ""} {
		t.Setenv(key, value)
	}
	s, e := FromEnv()
	if e != nil {
		t.Fatal(e)
	}
	return s
}

func TestSMTPTimeoutConfig(t *testing.T) {
	s := testSender(t, "127.0.0.1:1025")
	if s.Timeout != 15*time.Second {
		t.Fatalf("default timeout %v", s.Timeout)
	}
	for _, value := range []string{"0s", "-1ms", "21s", "invalid"} {
		t.Setenv("SMTP_TIMEOUT", value)
		if _, err := FromEnv(); err == nil {
			t.Fatalf("accepted invalid %q", value)
		}
	}
	t.Setenv("SMTP_TIMEOUT", "18s")
	s, err := FromEnv()
	if err != nil || s.Timeout != 18*time.Second {
		t.Fatal("valid override not applied")
	}
}

func TestProviderDelayedAcceptance(t *testing.T) {
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	s := testSender(t, l.Addr().String())
	done := make(chan error, 1)
	go func() {
		c, e := l.Accept()
		if e != nil {
			done <- e
			return
		}
		defer c.Close()
		if e = c.SetDeadline(time.Now().Add(10 * time.Second)); e != nil {
			done <- e
			return
		}
		r := textproto.NewReader(bufio.NewReader(c))
		write := func(v string) error { _, e := fmt.Fprint(c, v+"\r\n"); return e }
		if e = write("220 test"); e != nil {
			done <- e
			return
		}
		for _, step := range []struct{ command, reply string }{{"EHLO ", "250 test"}, {"MAIL FROM:", "250 OK"}, {"RCPT TO:", "250 OK"}, {"DATA", "354 go"}} {
			line, e := r.ReadLine()
			if e != nil || !strings.HasPrefix(line, step.command) {
				done <- fmt.Errorf("expected %s", step.command)
				return
			}
			if e = write(step.reply); e != nil {
				done <- e
				return
			}
		}
		if _, e = r.ReadDotBytes(); e != nil {
			done <- e
			return
		}
		time.Sleep(4200 * time.Millisecond)
		if e = write("250 accepted"); e != nil {
			done <- e
			return
		}
		line, e := r.ReadLine()
		if e != nil || line != "QUIT" {
			done <- fmt.Errorf("expected QUIT")
			return
		}
		done <- write("221 done")
	}()
	if err := s.SendCode(context.Background(), "recipient@example.test", "fixture"); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestProviderErrorIsSanitized(t *testing.T) {
	err := failed(context.Background(), "recipient", &textproto.Error{Code: 550, Msg: "sensitive fixture"})
	if err.Error() != "SMTP recipient: smtp_550" {
		t.Fatal("provider text or private data escaped")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 0)
	defer cancel()
	if err := failed(ctx, "accept", net.ErrClosed); err.Error() != "SMTP accept: timeout" {
		t.Fatal("wrong timeout classification")
	}
}
