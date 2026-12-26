package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/gabriel/tetherrev/internal/dhcpsrv"
	"github.com/gabriel/tetherrev/internal/dnssrv"
	"github.com/gabriel/tetherrev/internal/hostnet"
	"github.com/gabriel/tetherrev/internal/proxy"
)

const (
	wanHostIP   = "10.42.0.1"
	wanDeviceIP = "10.42.0.2"
	lanHostIP   = "172.20.10.3"
	lanDeviceIP = "172.20.10.2"
	prefix      = 24
	stateDir    = "/run/tetherrev"
)

type config struct {
	Iface     string
	Listen    string
	WAN       bool
	Proxy     bool
	ProxyOnly bool
	Rewrite   bool
	Adblock   bool
	MaxImage  int
	StateFile string
}

type state struct {
	Iface    string         `json:"iface"`
	HostIP   string         `json:"host_ip"`
	DeviceIP string         `json:"device_ip"`
	Upstream string         `json:"upstream,omitempty"`
	Started  time.Time      `json:"started"`
	WAN      bool           `json:"wan"`
	AddedIP  bool           `json:"added_ip"`
	PrevFwd  string         `json:"prev_forward,omitempty"`
	Rules    []hostnet.Rule `json:"rules,omitempty"`
}

func main() {
	cfg := config{
		WAN:       true,
		MaxImage:  0,
		StateFile: filepath.Join(stateDir, "host.json"),
	}
	var showStatus, cleanup bool
	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--iface":
			i++
			if i == len(args) || args[i] == "" || args[i][0] == '-' {
				fmt.Fprintln(os.Stderr, "--iface requires an interface name")
				os.Exit(2)
			}
			cfg.Iface = args[i]
		case "--listen":
			i++
			if i == len(args) || args[i] == "" || args[i][0] == '-' {
				fmt.Fprintln(os.Stderr, "--listen requires HOST:PORT")
				os.Exit(2)
			}
			cfg.Listen = args[i]
		case "--no-wan":
			cfg.WAN = false
		case "--wan":
			cfg.WAN = true
		case "--proxy":
			cfg.Proxy = true
		case "--proxy-only":
			cfg.ProxyOnly = true
			cfg.Proxy = true
		case "--rewrite":
			cfg.Rewrite = true
		case "--adblock":
			cfg.Adblock = true
		case "--max-image":
			i++
			if i == len(args) {
				fmt.Fprintln(os.Stderr, "--max-image requires a nonnegative integer")
				os.Exit(2)
			}
			var err error
			cfg.MaxImage, err = strconv.Atoi(args[i])
			if err != nil || cfg.MaxImage < 0 {
				fmt.Fprintln(os.Stderr, "--max-image requires a nonnegative integer")
				os.Exit(2)
			}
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
	if showStatus {
		if err := printStatus(cfg.StateFile); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if cleanup {
		if err := cleanupFromState(cfg.StateFile); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	var err error
	if cfg.ProxyOnly {
		err = runProxyOnly(cfg)
	} else {
		err = run(cfg)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "tetherrev:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Println(`tetherrev - USB NCM LAN, reverse WAN, and optional proxy helper for legacy iOS

Usage:
  tetherrev --proxy-only [--iface IFACE] [--listen IP:PORT] [--rewrite] [--adblock] [--max-image PX]
  tetherrev [--iface IFACE] [--wan|--no-wan] [--proxy] [--rewrite] [--adblock] [--max-image PX]
  tetherrev --status
  tetherrev --cleanup

Modes:
  --proxy-only (recommended with NetworkManager Shared reverse WAN):
    Runs ONLY the HTTP proxy (default :8080) and status (:8081) on the USB
    interface's existing IPv4 address (e.g. 10.42.0.1). Does not require root
    and does not touch NetworkManager DHCP, DNS, IP addresses, or NAT.

  --wan (standalone helper without NetworkManager Shared):
    Assigns 10.42.0.1/24, runs DHCP (lease 10.42.0.2/24), DNS (:53), and IPv4
    NAT via the host upstream. Requires root; do not run alongside NetworkManager
    Shared mode on the same interface.

  --no-wan:
    LAN-only mode, host 172.20.10.3/24, iPad 172.20.10.2/24 (iPad owns DHCP).`)
}

func runProxyOnly(cfg config) error {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(signals)

	var iface, hostIP, listenAddr string
	if cfg.Listen != "" {
		host, _, err := net.SplitHostPort(cfg.Listen)
		if err != nil {
			return fmt.Errorf("invalid --listen %q: %w", cfg.Listen, err)
		}
		hostIP = host
		listenAddr = cfg.Listen
	} else {
		var err error
		iface, err = hostnet.FindInterface(cfg.Iface)
		if err != nil {
			return err
		}
		ip := hostnet.HostIPForIface(iface)
		if ip == nil {
			return fmt.Errorf("%s has no IPv4 address yet; activate NetworkManager Shared or pass --listen IP:PORT", iface)
		}
		hostIP = ip.String()
		listenAddr = net.JoinHostPort(hostIP, "8080")
	}

	px := proxy.New(proxy.Options{
		Addr:     listenAddr,
		Rewrite:  cfg.Rewrite,
		Adblock:  cfg.Adblock,
		MaxImage: cfg.MaxImage,
		Verbose:  true,
	})
	if err := px.Start(); err != nil {
		return err
	}
	defer px.Close()

	statusAddr := net.JoinHostPort(hostIP, "8081")
	started := time.Now()
	statusSrv := &http.Server{Addr: statusAddr, Handler: proxy.StatusHandler(func() map[string]any {
		return map[string]any{
			"mode":      "proxy-only",
			"iface":     iface,
			"proxy":     px.Addr(),
			"rewrite":   cfg.Rewrite,
			"adblock":   cfg.Adblock,
			"max_image": cfg.MaxImage,
			"stats":     px.Stats(),
			"started":   started.Format(time.RFC3339),
		}
	})}
	go statusSrv.ListenAndServe()
	defer statusSrv.Close()

	fmt.Printf("TetherRev proxy-only: http://%s (status: http://%s)\n", px.Addr(), statusAddr)
	if iface != "" {
		fmt.Printf("Interface: %s (%s) — NetworkManager DHCP/DNS/NAT left untouched\n", iface, hostIP)
	}
	fmt.Printf("Features: rewrite=%v adblock=%v max-image=%d\n", cfg.Rewrite, cfg.Adblock, cfg.MaxImage)
	<-signals
	fmt.Println("\nTetherRev proxy-only: stopped")
	return nil
}

func run(cfg config) (runErr error) {
	lock, err := lockState(cfg.StateFile)
	if err != nil {
		return err
	}
	defer lock.Close()
	if _, err := os.Stat(cfg.StateFile); err == nil {
		return errors.New("saved forwarding state exists; run tetherrev --cleanup before starting again")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(signals)

	iface, err := hostnet.FindInterface(cfg.Iface)
	if err != nil {
		return err
	}
	hostIP, deviceIP := lanHostIP, lanDeviceIP
	if cfg.WAN {
		hostIP, deviceIP = wanHostIP, wanDeviceIP
	}
	st := state{Iface: iface, HostIP: hostIP, DeviceIP: deviceIP, Started: time.Now(), WAN: cfg.WAN}
	if cfg.WAN {
		st.Upstream, err = hostnet.UpstreamInterface()
		if err != nil {
			return err
		}
		if st.Upstream == iface {
			return fmt.Errorf("the host's upstream route uses %s, the iPad interface", iface)
		}
	}

	st.AddedIP, err = hostnet.Configure(hostnet.Config{
		Iface:  iface,
		HostIP: hostIP,
		Prefix: prefix,
	})
	if err != nil {
		return err
	}
	defer func() {
		if err := cleanupState(st, cfg.StateFile); err != nil {
			runErr = errors.Join(runErr, err, saveState(cfg.StateFile, st))
		}
	}()
	if err := saveState(cfg.StateFile, st); err != nil {
		return err
	}

	serviceErr := make(chan error, 2)
	if cfg.WAN {
		dhcp, err := dhcpsrv.New(iface, netip.MustParseAddr(hostIP), netip.MustParseAddr(deviceIP))
		if err != nil {
			return fmt.Errorf("dhcp: %w (if NetworkManager Shared is active, use --proxy-only instead)", err)
		}
		defer dhcp.Close()

		dns, err := dnssrv.New(hostIP, nil)
		if err != nil {
			return fmt.Errorf("dns: %w", err)
		}
		defer dns.Close()

		st.Rules, st.PrevFwd, err = hostnet.EnableNAT(iface, st.Upstream, deviceIP+"/32")
		if err != nil {
			return err
		}
		if err := saveState(cfg.StateFile, st); err != nil {
			return err
		}
		go func() { serviceErr <- fmt.Errorf("DHCP listener stopped: %w", dhcp.Serve()) }()
		go func() { serviceErr <- fmt.Errorf("DNS listener stopped: %w", dns.Serve()) }()
	}

	fmt.Printf("TetherRev: %s is %s/24, iPad is %s/24\n", iface, hostIP, deviceIP)
	if cfg.WAN {
		fmt.Printf("WAN: DHCP on %s:67, DNS on %s:53, NAT via %s\n", iface, hostIP, st.Upstream)
	} else {
		fmt.Println("WAN: disabled (LAN-only mode)")
	}

	var px *proxy.Server
	if cfg.Proxy || cfg.Rewrite || cfg.Adblock || cfg.MaxImage > 0 {
		listenAddr := cfg.Listen
		if listenAddr == "" {
			listenAddr = hostIP + ":8080"
		}
		px = proxy.New(proxy.Options{
			Addr:     listenAddr,
			Rewrite:  cfg.Rewrite,
			Adblock:  cfg.Adblock,
			MaxImage: cfg.MaxImage,
			Verbose:  true,
		})
		if err := px.Start(); err != nil {
			return err
		}
		defer px.Close()
		fmt.Printf("optional proxy: http://%s\n", px.Addr())
	}

	statusSrv := &http.Server{Addr: hostIP + ":8081", Handler: proxy.StatusHandler(func() map[string]any {
		out := map[string]any{
			"iface":    iface,
			"host":     hostIP,
			"device":   deviceIP,
			"wan":      cfg.WAN,
			"upstream": st.Upstream,
			"started":  st.Started.Format(time.RFC3339),
		}
		if px != nil {
			out["proxy"] = px.Addr()
			out["stats"] = px.Stats()
		}
		return out
	})}
	go statusSrv.ListenAndServe()
	defer statusSrv.Close()

	select {
	case <-signals:
		fmt.Println("\nTetherRev: cleaning up")
		return nil
	case err := <-serviceErr:
		return err
	}
}

func cleanupState(st state, stateFile string) error {
	hostIP := st.HostIP
	if hostIP == "" {
		if st.WAN {
			hostIP = wanHostIP
		} else {
			hostIP = lanHostIP
		}
	}
	err := hostnet.DisableNAT(st.Rules, st.PrevFwd)
	if st.AddedIP {
		err = errors.Join(err, hostnet.Remove(st.Iface, hostIP, prefix))
	}
	if err != nil {
		return err
	}
	if err := os.Remove(stateFile); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func saveState(path string, st state) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "host-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func printStatus(path string) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		fmt.Println("no active tetherrev state")
		return nil
	}
	if err != nil {
		return err
	}
	var st state
	if err := json.Unmarshal(b, &st); err != nil {
		return fmt.Errorf("unreadable state: %w", err)
	}
	hostIP, deviceIP := st.HostIP, st.DeviceIP
	if hostIP == "" {
		hostIP, deviceIP = wanHostIP, wanDeviceIP
	}
	fmt.Printf("iface=%s host=%s/24 device=%s/24 wan=%v upstream=%s since=%s\n",
		st.Iface, hostIP, deviceIP, st.WAN, st.Upstream, st.Started.Format(time.RFC3339))
	return nil
}

func cleanupFromState(path string) error {
	lock, err := lockState(path)
	if err != nil {
		return err
	}
	defer lock.Close()
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var st state
	if err := json.Unmarshal(b, &st); err != nil {
		return err
	}
	return cleanupState(st, path)
}

func lockState(stateFile string) (*os.File, error) {
	dir := filepath.Dir(stateFile)
	if err := os.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode().Perm() != 0700 || int(info.Sys().(*syscall.Stat_t).Uid) != os.Geteuid() {
		return nil, fmt.Errorf("%s must be a private directory owned by the current user", dir)
	}
	f, err := os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("another tetherrev instance may be active: %w", err)
	}
	return f, nil
}
