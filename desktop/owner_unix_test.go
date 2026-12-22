//go:build !windows

package desktop

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

func TestOwnerAlive(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if ownerAlive() {
		t.Fatal("kimse tutmazken açık göründü")
	}
	release := holdOwner()
	if !ownerAlive() {
		t.Fatal("kilit tutulurken kapalı göründü")
	}
	release()
	if ownerAlive() {
		t.Fatal("kilit bırakıldıktan sonra açık göründü")
	}
}

// Uykuda donan süreç de kilidi tutmaya devam etmeli; öldürülünce kilit
// kendiliğinden kalkmalı.
func TestOwnerAliveStoppedProcess(t *testing.T) {
	if os.Getenv("LEVI_OWNER_CHILD") == "1" {
		holdOwner()
		os.Stdout.WriteString("hazır\n")
		time.Sleep(time.Minute)
		return
	}
	t.Setenv("HOME", t.TempDir())
	cmd := exec.Command(os.Args[0], "-test.run=^TestOwnerAliveStoppedProcess$")
	cmd.Env = append(os.Environ(), "LEVI_OWNER_CHILD=1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 64)
	if _, err := out.Read(buf); err != nil {
		t.Fatal(err)
	}
	cmd.Process.Signal(syscall.SIGSTOP)
	if !ownerAlive() {
		t.Fatal("donmuş süreç kapalı sayıldı")
	}
	cmd.Process.Kill()
	cmd.Wait()
	if ownerAlive() {
		t.Fatal("ölen sürecin kilidi kalkmadı")
	}
}
