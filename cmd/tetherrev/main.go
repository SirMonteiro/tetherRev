package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/gabriel/tetherrev/internal/dhcpsrv"
	"github.com/gabriel/tetherrev/internal/dnssrv"
	"github.com/gabriel/tetherrev/internal/hostnet"
	"github.com/gabriel/tetherrev/internal/proxy"
)

const (
	hostIP   = "10.43.0.1"
	deviceIP = "10.43.0.2"
	prefix   = 24
)

type config struct {
	Iface     string
	WAN       bool
	Proxy     bool
	Rewrite   bool
	Adblock   bool
	MaxImage  int
	StateFile string
}

type state struct {
	Iface    string         `json:"iface"`
	Upstream string         `json:"upstream,omitempty"`
	Started  time.Time      `json:"started"`
	WAN      bool           `json:"wan"`
	AddedIP  bool           `json:"added_ip"`
	PrevFwd  string         `json:"prev_forward,omitempty"`
	Rules    []hostnet.Rule `json:"-"`
}

func main() {
	cfg := config{
		WAN:       true,
		MaxImage:  0,
		StateFile: filepath.Join(os.TempDir(), "tetherrev-state.json"),
	}
	var showStatus, cleanup bool
	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--iface":
			i++
			if i < len(args) {
				cfg.Iface = args[i]
			}
		case "--no-wan":
			cfg.WAN = false
		case "--wan":
			cfg.WAN = true
		case "--proxy":
			cfg.Proxy = true
		case "--rewrite":
			cfg.Rewrite = true
		case "--adblock":
			cfg.Adblock = true
		case "--max-image":
			i++
			fmt.Sscanf(args[i], "%d", &cfg.MaxImage)
		case "--status":
			showStatus = true
		case "--cleanup":
			cleanup = true
		case "--help", "-h":
			usage()
			return
		default:
			fmt.Fprintf(os.Stderr, "unknown argument %q\n", args[i])
			usage()
			os.Exit(2)
		}
	}
	if cleanup {
		if err := cleanupFromState(cfg.StateFile); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if showStatus {
		printStatus(cfg.StateFile)
		return
	}
	if err := run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, "tetherrev:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Println(`tetherrev - USB NCM LAN for legacy iOS

Usage:
  tetherrev [--iface IFACE] [--no-wan] [--proxy] [--rewrite] [--adblock]
  tetherrev --status
  tetherrev --cleanup

Defaults:
  host address 10.43.0.1/24, device 10.43.0.2/24
  DHCP + DNS on 10.43.0.1
  WAN NAT enabled through the host's default route

The optional --proxy feature is an HTTP proxy at 10.43.0.1:8080 for image
conversion / rewriting / ad blocking. It is not required for normal TCP,
UDP, or QUIC traffic.`)
}

func run(cfg config) error {
	iface, err := hostnet.FindInterface(cfg.Iface)
	if err != nil {
		return err
	}
	cfg.Iface = iface

	added, err := hostnet.Configure(hostnet.Config{
		Iface:    iface,
		HostIP:   hostIP,
		DeviceIP: deviceIP,
		Prefix:   prefix,
	})
	if err != nil {
		return err
	}
	st := state{Iface: iface, Started: time.Now(), WAN: cfg.WAN, AddedIP: added}

	upstream, err := hostnet.UpstreamInterface()
	if err == nil {
		st.Upstream = upstream
	}
	if cfg.WAN && upstream != "" {
		rules, prev, err := hostnet.EnableNAT(iface, upstream, hostIP+"/24")
		if err != nil {
			hostnet.Remove(iface, hostIP, prefix)
			return err
		}
		st.Rules = rules
		st.PrevFwd = prev
	}
	_ = saveState(cfg.StateFile, st)

	fmt.Printf("TetherRev: %s is %s/24, device should use %s/24\n", iface, hostIP, deviceIP)
	fmt.Printf("DHCP: 10.43.0.1:67  DNS: 10.43.0.1:53  Router: %s\n", hostIP)
	if st.Upstream != "" && cfg.WAN {
		fmt.Printf("WAN: NAT via %s\n", st.Upstream)
	} else if !cfg.WAN {
		fmt.Println("WAN: disabled (LAN-only mode)")
	}

	dhcp, err := dhcpsrv.New(net.IPv4zero, net.ParseIP(hostIP), net.ParseIP(deviceIP),
		net.IP(net.CIDRMask(prefix, 32)), net.ParseIP(hostIP), []net.IP{net.ParseIP(hostIP)})
	if err != nil {
		cleanupState(st, iface, cfg.StateFile)
		return err
	}
	defer dhcp.Close()
	go func() {
		if err := dhcp.Serve(); err != nil {
			fmt.Println("dhcp stopped:", err)
		}
	}()

	dns, err := dnssrv.New(hostIP, nil)
	if err != nil {
		cleanupState(st, iface, cfg.StateFile)
		return fmt.Errorf("dns: %w", err)
	}
	defer dns.Close()
	go func() {
		if err := dns.Serve(); err != nil {
			fmt.Println("dns stopped:", err)
		}
	}()

	var px *proxy.Server
	if cfg.Proxy || cfg.Rewrite || cfg.Adblock {
		px = proxy.New(proxy.Options{
			Addr:     hostIP + ":8080",
			Rewrite:  cfg.Rewrite,
			Adblock:  cfg.Adblock,
			MaxImage: cfg.MaxImage,
		})
		if err := px.Start(); err != nil {
			cleanupState(st, iface, cfg.StateFile)
			return err
		}
		defer px.Close()
		fmt.Println("optional proxy: http://10.43.0.1:8080")
	}

	statusSrv := &http.Server{Addr: hostIP + ":8081", Handler: proxy.StatusHandler(func() map[string]any {
		return map[string]any{
			"iface":    iface,
			"host":     hostIP,
			"device":   deviceIP,
			"wan":      cfg.WAN,
			"upstream": st.Upstream,
			"started":  st.Started.Format(time.RFC3339),
		}
	})}
	go statusSrv.ListenAndServe()
	defer statusSrv.Close()

	sig := make(chan os.Signal, 2)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	fmt.Println("\nTetherRev: cleaning up")
	cleanupState(st, iface, cfg.StateFile)
	_ = os.Remove(cfg.StateFile)
	return nil
}

func cleanupState(st state, iface, stateFile string) {
	hostnet.DisableNAT(st.Rules, st.PrevFwd)
	if st.AddedIP {
		hostnet.Remove(iface, hostIP, prefix)
	}
	_ = stateFile
}

func saveState(path string, st state) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0600)
}

func printStatus(path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		fmt.Println("no active tetherrev state")
		return
	}
	var st state
	if err := json.Unmarshal(b, &st); err != nil {
		fmt.Println("unreadable state:", err)
		return
	}
	fmt.Printf("iface=%s host=%s/24 device=%s/24 wan=%v upstream=%s since=%s\n",
		st.Iface, hostIP, deviceIP, st.WAN, st.Upstream, st.Started.Format(time.RFC3339))
}

func cleanupFromState(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var st state
	if err := json.Unmarshal(b, &st); err != nil {
		return err
	}
	cleanupState(st, st.Iface, path)
	return nil
}

// keep context linked for future supervised mode
var _ = context.Background
var _ = errors.New
var _ = io.Discard
var _ = strings.TrimSpace
