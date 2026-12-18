package api

import (
	"bufio"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Microsoft/go-winio"
)

func TestListenOpensAPipeThisUserCanDial(t *testing.T) {
	path := `\\.\pipe\aval-test-` + strconv.FormatInt(time.Now().UnixNano(), 36)
	ln, err := listen(path)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		line, _ := bufio.NewReader(c).ReadString('\n')
		_, _ = c.Write([]byte(line))
		c.Close()
	}()
	timeout := 5 * time.Second
	c, err := winio.DialPipe(path, &timeout)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.Write([]byte("{\"hello\":1}\n")); err != nil {
		t.Fatal(err)
	}
	if got, _ := bufio.NewReader(c).ReadString('\n'); got != "{\"hello\":1}\n" {
		t.Errorf("echo = %q", got)
	}
	sid, err := userSID()
	if err != nil || !strings.HasPrefix(sid, "S-1-") || pipeSDDL(sid) != "D:P(A;;GA;;;"+sid+")" {
		t.Errorf("sid %q (%v), sddl %q", sid, err, pipeSDDL(sid))
	}
}
