package desktop

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"syscall"
)

// Açılışta başlatma: oturum açılınca en yüksek yetkiyle çalışan bir
// zamanlanmış görev. Böylece derin kip için her açılışta yönetici onayı
// sorulmaz. Görevi kurmak için programın yönetici olarak çalışması gerekir.
const taskName = "levi-dpi"

func schtasks(args ...string) ([]byte, error) {
	cmd := exec.Command("schtasks.exe", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.CombinedOutput()
}

// Autostart, açılışta başlatmanın açık olup olmadığını söyler.
func Autostart() bool {
	_, err := schtasks("/Query", "/TN", taskName)
	return err == nil
}

// SetAutostart, açılışta başlatmayı açar ya da kapatır. app, programın
// yoludur.
func SetAutostart(app string, on bool) error {
	if !on {
		if !Autostart() {
			return nil
		}
		if out, err := schtasks("/Delete", "/TN", taskName, "/F"); err != nil {
			return fmt.Errorf("schtasks: %v: %s", err, bytes.TrimSpace(out))
		}
		return nil
	}
	u, err := user.Current()
	if err != nil {
		return err
	}
	f, err := os.CreateTemp("", "levi-dpi-gorev-*.xml")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(utf16File(taskXML(app, u.Username)))
	f.Close()
	if err != nil {
		return err
	}
	if out, err := schtasks("/Create", "/TN", taskName, "/XML", f.Name(), "/F"); err != nil {
		return fmt.Errorf("schtasks: %v: %s", err, bytes.TrimSpace(out))
	}
	return nil
}
