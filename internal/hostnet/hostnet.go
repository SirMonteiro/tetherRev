package hostnet

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Config is the host-side USB NCM/IPv4 configuration.
type Config struct {
	Iface  string
	HostIP string
	Prefix int
}

// Rule is one iptables rule we may need to delete again.
type Rule struct {
	Table string
	Args  []string
}

func run(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func runOK(name string, args ...string) bool {
	_, err := run(name, args...)
	return err == nil
}

// Drivers that expose an iOS USB Ethernet interface. The iPad 2 uses ipheth;
// newer iOS devices may use cdc_ncm or cdc_ether.
var usbDrivers = map[string]bool{
	"ipheth":     true,
	"cdc_ncm":    true,
	"cdc_ether":  true,
	"rndis_host": true,
	"usbnet":     true,
}

// FindInterface selects one Apple USB Ethernet interface or an explicitly named USB Ethernet interface.
func FindInterface(preferred string) (string, error) {
	return findInterface("/sys/class/net", preferred)
}

func findInterface(sysfs, preferred string) (string, error) {
	if preferred != "" {
		if preferred != filepath.Base(preferred) || !usbDrivers[driver(sysfs, preferred)] {
			return "", fmt.Errorf("interface %q is not a recognized USB Ethernet device", preferred)
		}
		return preferred, nil
	}
	entries, err := os.ReadDir(sysfs)
	if err != nil {
		return "", err
	}
	var candidates []string
	for _, e := range entries {
		name := e.Name()
		driverName := driver(sysfs, name)
		if !usbDrivers[driverName] {
			continue
		}
		device, err := filepath.EvalSymlinks(filepath.Join(sysfs, name, "device"))
		if err == nil {
			vendor, _ := os.ReadFile(filepath.Join(filepath.Dir(device), "idVendor"))
			if driverName == "ipheth" || strings.TrimSpace(string(vendor)) == "05ac" {
				candidates = append(candidates, name)
			}
		}
	}
	if len(candidates) == 0 {
		return "", errors.New("no Apple USB Ethernet interface found; use --iface for another USB Ethernet driver")
	}
	if len(candidates) > 1 {
		return "", fmt.Errorf("multiple Apple USB Ethernet interfaces (%s); specify --iface", strings.Join(candidates, ", "))
	}
	return candidates[0], nil
}

func driver(sysfs, name string) string {
	target, _ := os.Readlink(filepath.Join(sysfs, name, "device", "driver"))
	return filepath.Base(target)
}

func cidr(ip string, prefix int) string {
	return fmt.Sprintf("%s/%d", ip, prefix)
}

// Configure adds the host address and brings the link up. It returns true when
// the address was added by this call.
func Configure(cfg Config) (bool, error) {
	if _, err := run("ip", "link", "set", cfg.Iface, "up"); err != nil {
		return false, fmt.Errorf("ip link set up: %w", err)
	}
	addr := cidr(cfg.HostIP, cfg.Prefix)
	if ipv4Present(cfg.Iface, addr) {
		return false, nil
	}
	if out, err := run("ip", "addr", "add", addr, "dev", cfg.Iface); err != nil {
		if ipv4Present(cfg.Iface, addr) {
			return false, nil
		}
		return false, fmt.Errorf("ip addr add: %s: %w", out, err)
	}
	return true, nil
}

func ipv4Present(iface, address string) bool {
	return len(ipv4Flags(iface, address)) != 0
}

func ipv4Flags(iface, address string) []string {
	out, err := run("ip", "-4", "addr", "show", "dev", iface)
	if err != nil {
		return nil
	}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "inet" && fields[1] == address {
			return fields
		}
	}
	return nil
}

// Remove deletes the host address if we added it.
func Remove(iface, ip string, prefix int) error {
	address := cidr(ip, prefix)
	for _, flag := range ipv4Flags(iface, address) {
		if flag == "dynamic" {
			return nil
		}
	}
	if out, err := run("ip", "addr", "del", address, "dev", iface); err != nil && ipv4Present(iface, address) {
		return fmt.Errorf("ip addr del: %s: %w", out, err)
	}
	return nil
}

func UpstreamInterface() (string, error) {
	out, err := run("ip", "route", "get", "1.1.1.1")
	if err != nil {
		return "", fmt.Errorf("ip route get: %s: %w", out, err)
	}
	fields := strings.Fields(out)
	for i := 0; i+1 < len(fields); i++ {
		if fields[i] == "dev" {
			return fields[i+1], nil
		}
	}
	return "", errors.New("cannot determine upstream interface")
}

// EnableNAT turns on IPv4 forwarding and installs MASQUERADE/forward rules.
// It returns the rules that were actually added, plus the previous
// net.ipv4.ip_forward value so it can be restored.
func EnableNAT(iface, upstream, subnet string) ([]Rule, string, error) {
	prev, err := run("sysctl", "-n", "net.ipv4.ip_forward")
	if err != nil || (prev != "0" && prev != "1") {
		return nil, "", fmt.Errorf("cannot read net.ipv4.ip_forward: %s", prev)
	}
	if prev == "1" {
		prev = ""
	}

	rules := []Rule{
		{Table: "nat", Args: []string{"POSTROUTING", "-s", subnet, "-o", upstream, "-m", "comment", "--comment", "tetherrev", "-j", "MASQUERADE"}},
		{Table: "filter", Args: []string{"FORWARD", "-i", iface, "-o", upstream, "-s", subnet, "-m", "comment", "--comment", "tetherrev", "-j", "ACCEPT"}},
		{Table: "filter", Args: []string{"FORWARD", "-i", upstream, "-o", iface, "-d", subnet, "-m", "conntrack", "--ctstate", "RELATED,ESTABLISHED", "-m", "comment", "--comment", "tetherrev", "-j", "ACCEPT"}},
	}
	var added []Rule
	for _, r := range rules {
		if runOK("iptables", ruleCommand("-C", r)...) {
			continue
		}
		insert := ruleCommand("-A", r)
		if out, err := run("iptables", insert...); err != nil {
			return added, "", fmt.Errorf("iptables %v: %s: %w", insert, out, err)
		}
		added = append(added, r)
	}
	if prev != "" {
		if _, err := run("sysctl", "-w", "net.ipv4.ip_forward=1"); err != nil {
			return added, prev, fmt.Errorf("sysctl ip_forward: %w", err)
		}
	}
	return added, prev, nil
}

func ruleCommand(action string, rule Rule) []string {
	return append([]string{"-w", "5", "-t", rule.Table, action}, rule.Args...)
}

func DisableNAT(rules []Rule, prevForward string) error {
	var result error
	for _, r := range rules {
		if out, err := run("iptables", ruleCommand("-D", r)...); err != nil && !strings.Contains(out, "Bad rule") {
			result = errors.Join(result, fmt.Errorf("delete TetherRev iptables rule: %s: %w", out, err))
		}
	}
	if prevForward != "" {
		if out, err := run("sysctl", "-w", "net.ipv4.ip_forward="+prevForward); err != nil {
			result = errors.Join(result, fmt.Errorf("restore ip_forward: %s: %w", out, err))
		}
	}
	return result
}

func HostIPForIface(iface string) net.IP {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	for _, i := range ifaces {
		if i.Name != iface {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok {
				if ip4 := ipn.IP.To4(); ip4 != nil {
					return ip4
				}
			}
		}
	}
	return nil
}
