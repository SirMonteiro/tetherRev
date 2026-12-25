package hostnet

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAutomaticUSBSelection(t *testing.T) {
	sysfs := t.TempDir()
	for name, driver := range map[string]string{
		"enp3s0": "e1000", "enp2s0f0u3c4i2": "ipheth", "enp4s0u2": "cdc_ncm",
	} {
		device := filepath.Join(sysfs, name, "device")
		if err := os.MkdirAll(device, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("/sys/bus/usb/drivers/"+driver, filepath.Join(device, "driver")); err != nil {
			t.Fatal(err)
		}
	}
	iface, err := findInterface(sysfs, "")
	if err != nil || iface != "enp2s0f0u3c4i2" {
		t.Fatalf("automatic selection = %q, %v", iface, err)
	}
	if _, err := findInterface(sysfs, "enp3s0"); err == nil {
		t.Fatal("explicit non-USB interface was accepted")
	}
	if _, err := findInterface(sysfs, "enp4s0u2"); err != nil {
		t.Fatalf("explicit CDC-NCM interface: %v", err)
	}
	if err := os.RemoveAll(filepath.Join(sysfs, "enp2s0f0u3c4i2")); err != nil {
		t.Fatal(err)
	}
	if _, err := findInterface(sysfs, ""); err == nil {
		t.Fatal("automatic selection fell back to an unrelated interface")
	}
}

func TestConfigureAndRemovePreserveDHCPLease(t *testing.T) {
	dir, log := fakeCommands(t)
	writeCommand(t, dir, "ip", `if [ "$1" = "-4" ]; then
	printf '%s\n' 'inet 10.43.0.1/24 brd 10.43.0.255 scope global dynamic usb0'
fi`)
	added, err := Configure(Config{Iface: "usb0", HostIP: "10.43.0.1", Prefix: 24})
	if err != nil || added {
		t.Fatalf("configure an existing DHCP lease = %v, %v", added, err)
	}
	if err := Remove("usb0", "10.43.0.1", 24); err != nil {
		t.Fatal(err)
	}
	if commands := commandLog(t, log); strings.Contains(commands, "addr add") || strings.Contains(commands, "addr del") {
		t.Fatalf("DHCP lease was changed:\n%s", commands)
	}
}

func TestNATFailureLeavesForwardingUnsetAndRulesRecoverable(t *testing.T) {
	dir, log := fakeCommands(t)
	writeCommand(t, dir, "sysctl", `if [ "$1" = "-n" ]; then echo 0; fi`)
	writeCommand(t, dir, "iptables", `case "$5" in
	-C) exit 1 ;;
	-A) if [ "$4" = "filter" ]; then exit 1; fi ;;
esac`)
	rules, previous, err := EnableNAT("usb0", "eth0", "10.43.0.2/32")
	if err == nil || len(rules) != 1 || previous != "" {
		t.Fatalf("NAT failure returned %v, %q, %v", rules, previous, err)
	}
	if err := DisableNAT(rules, previous); err != nil {
		t.Fatal(err)
	}
	commands := commandLog(t, log)
	if strings.Contains(commands, "sysctl -w") || !strings.Contains(commands, "-D POSTROUTING -s 10.43.0.2/32") {
		t.Fatalf("unexpected recovery commands:\n%s", commands)
	}
}

func fakeCommands(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "commands")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("COMMAND_LOG", log)
	return dir, log
}

func writeCommand(t *testing.T, dir, name, script string) {
	t.Helper()
	body := "#!/bin/sh\nprintf '%s %s\\n' " + name + " \"$*\" >>\"$COMMAND_LOG\"\n" + script + "\n"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0755); err != nil {
		t.Fatal(err)
	}
}

func commandLog(t *testing.T, file string) string {
	t.Helper()
	commands, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(commands)
}
