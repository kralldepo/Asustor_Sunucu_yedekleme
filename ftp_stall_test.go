package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// A server that logs in fine but never answers a listing must turn into an
// error after ftpIdle (not hang the backup), and stopping the job must end
// a stalled command at once.
func TestFTPStallTimesOutAndCancels(t *testing.T) {
	old := ftpIdle
	ftpIdle = 1500 * time.Millisecond
	defer func() { ftpIdle = old }()

	dataLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer dataLn.Close()
	var hold []net.Conn // keep data connections open (and silent)
	var holdMu sync.Mutex
	go func() {
		for {
			c, err := dataLn.Accept()
			if err != nil {
				return
			}
			holdMu.Lock()
			hold = append(hold, c)
			holdMu.Unlock()
		}
	}()
	defer func() {
		holdMu.Lock()
		for _, c := range hold {
			c.Close()
		}
		holdMu.Unlock()
	}()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go serveStallingFTP(c, dataLn.Addr().(*net.TCPAddr).Port)
		}
	}()
	h := Hosting{Name: "x", Protocol: "ftp", Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, User: "u", Password: "p"}

	fs, err := dialFTP(context.Background(), h)
	if err != nil {
		t.Fatalf("giriş: %v", err)
	}
	defer fs.Close()
	start := time.Now()
	_, err = fs.List("/public_html")
	var se *ftpStallError
	if !errors.As(err, &se) {
		t.Fatalf("takılma hatası bekleniyordu: %v", err)
	}
	if el := time.Since(start); el > 6*time.Second {
		t.Errorf("çok geç: %s", el)
	}
	if !strings.Contains(hostingError(err), "yanıt vermedi") {
		t.Errorf("mesaj: %s", hostingError(err))
	}

	ctx, cancel := context.WithCancel(context.Background())
	fs2, err := dialFTP(ctx, h)
	if err != nil {
		t.Fatalf("giriş 2: %v", err)
	}
	defer fs2.Close()
	time.AfterFunc(300*time.Millisecond, cancel)
	start = time.Now()
	if _, err = fs2.List("/x"); err == nil {
		t.Fatal("hata bekleniyordu")
	}
	if el := time.Since(start); el > time.Second {
		t.Errorf("iptal hemen etkili olmalıydı: %s (%v)", el, err)
	}
}

func serveStallingFTP(c net.Conn, dataPort int) {
	defer c.Close()
	r := bufio.NewReader(c)
	w := bufio.NewWriter(c)
	send := func(lines ...string) {
		for _, l := range lines {
			w.WriteString(l + "\r\n")
		}
		w.Flush()
	}
	send("220 test")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		cmd := strings.ToUpper(strings.Fields(strings.TrimSpace(line) + " _")[0])
		switch cmd {
		case "USER":
			send("331 ok")
		case "PASS":
			send("230 ok")
		case "FEAT":
			send("211-Features:", " MLST type*;size*;modify*;", " EPSV", "211 End")
		case "TYPE", "OPTS":
			send("200 ok")
		case "PWD":
			send(`257 "/" is the current directory`)
		case "EPSV":
			send(fmt.Sprintf("229 Entering Extended Passive Mode (|||%d|)", dataPort))
		case "MLSD", "LIST": // never answers
		case "QUIT":
			send("221 bye")
			return
		default:
			send("500 ?")
		}
	}
}
