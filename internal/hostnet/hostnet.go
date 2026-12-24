package hostnet

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Config is the host-side USB NCM/IPv4 configuration.
type Config struct {
	Iface    string
	HostIP   string
	DeviceIP string
	Prefix   int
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

// FindInterface returns the requested interface when it exists, otherwise it
// scans sysfs for a USB Ethernet device.
func FindInterface(preferred string) (string, error) {
	if preferred != "" {
		if _, err := os.Stat(filepath.Join("/sys/class/net", preferred)); err == nil {
			return preferred, nil
		}
		return "", fmt.Errorf("interface %q does not exist", preferred)
	}
	entries, err := os.ReadDir("/sys/class/net")
	if err != nil {
		return "", err
	}
	type cand struct {
		name   string
		driver string
	}
	var cands []cand
	for _, e := range entries {
		name := e.Name()
		if name == "lo" {
			continue
		}
		link := filepath.Join("/sys/class/net", name, "device", "driver")
		target, err := os.Readlink(link)
		if err != nil {
			continue
		}
		driver := filepath.Base(target)
		if usbDrivers[driver] || strings.Contains(strings.ToLower(name), "u") && strings.HasPrefix(name, "enp") {
			cands = append(cands, cand{name: name, driver: driver})
		}
	}
	if len(cands) == 0 {
		// Last resort: an en* interface that is not the default route.
		for _, e := range entries {
			name := e.Name()
			if strings.HasPrefix(name, "en") && name != "lo" {
				cands = append(cands, cand{name: name, driver: "unknown"})
			}
		}
	}
	if len(cands) == 0 {
		return "", errors.New("no USB Ethernet interface found; pass --iface")
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].name < cands[j].name })
	return cands[0].name, nil
}

func cidr(ip string, prefix int) string {
	return fmt.Sprintf("%s/%d", ip, prefix)
}

// Configure adds the host address and brings the link up. It returns true when
// the address was added by this call.
func Configure(cfg Config) (bool, error) {
	addr := cidr(cfg.HostIP, cfg.Prefix)
	added := false
	if !ipv4Present(cfg.Iface, cfg.HostIP) {
		if out, err := run("ip", "addr", "add", addr, "dev", cfg.Iface); err != nil {
			if !strings.Contains(out, "File exists") {
				return false, fmt.Errorf("ip addr add: %s: %w", out, err)
			}
		} else {
			added = true
		}
	}
	if _, err := run("ip", "link", "set", cfg.Iface, "up"); err != nil {
		return added, fmt.Errorf("ip link set up: %w", err)
	}
	return added, nil
}

func ipv4Present(iface, ip string) bool {
	out, err := run("ip", "-4", "addr", "show", "dev", iface)
	if err != nil {
		return false
	}
	return strings.Contains(out, "inet "+ip+"/")
}

// Remove deletes the host address if we added it.
func Remove(iface, ip string, prefix int) {
	run("ip", "addr", "del", cidr(ip, prefix), "dev", iface)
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
	prev := ""
	if out, err := run("sysctl", "-n", "net.ipv4.ip_forward"); err == nil {
		prev = strings.TrimSpace(out)
	}
	if _, err := run("sysctl", "-w", "net.ipv4.ip_forward=1"); err != nil {
		return nil, prev, fmt.Errorf("sysctl ip_forward: %w", err)
	}

	rules := []Rule{
		{Table: "nat", Args: []string{"-C", "POSTROUTING", "-s", subnet, "-o", upstream, "-j", "MASQUERADE"}},
		{Table: "filter", Args: []string{"-C", "FORWARD", "-i", iface, "-o", upstream, "-j", "ACCEPT"}},
		{Table: "filter", Args: []string{"-C", "FORWARD", "-i", upstream, "-o", iface, "-m", "conntrack", "--ctstate", "RELATED,ESTABLISHED", "-j", "ACCEPT"}},
	}
	var added []Rule
	for _, r := range rules {
		if runOK("iptables", append([]string{"-t", r.Table}, r.Args...)...) {
			continue
		}
		insert := append([]string{"-t", r.Table}, r.Args...)
		// -C -> -A
		for i, a := range insert {
			if a == "-C" {
				insert[i] = "-A"
				break
			}
		}
		if out, err := run("iptables", insert...); err != nil {
			DisableNAT(added, "")
			return nil, prev, fmt.Errorf("iptables %v: %s: %w", insert, out, err)
		}
		added = append(added, r)
	}
	return added, prev, nil
}

// DisableNAT deletes the rules we added and restores ip_forward when a
// previous value was captured.
func DisableNAT(rules []Rule, prevForward string) {
	for _, r := range rules {
		args := append([]string{"-t", r.Table}, r.Args...)
		for i, a := range args {
			if a == "-C" {
				args[i] = "-D"
				break
			}
		}
		run("iptables", args...)
	}
	if prevForward != "" {
		run("sysctl", "-w", "net.ipv4.ip_forward="+prevForward)
	}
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
