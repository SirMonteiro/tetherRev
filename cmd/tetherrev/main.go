package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/gabriel/tetherrev/internal/dnssrv"
	"github.com/gabriel/tetherrev/internal/hostnet"
	"github.com/gabriel/tetherrev/internal/proxy"
)

const (
	hostIP   = "10.43.0.1"
	deviceIP = "10.43.0.2"
	prefix   = 24
	stateDir = "/run/tetherrev"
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
	if err := run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, "tetherrev:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Println(`tetherrev - USB NCM LAN for legacy iOS

Usage:
  tetherrev [--iface IFACE] [--wan|--no-wan] [--proxy] [--rewrite] [--adblock] [--max-image PX]
  tetherrev --status
  tetherrev --cleanup

Defaults:
  host address 10.43.0.1/24, device 10.43.0.2/24
  The iPad assigns the host address by DHCP. The helper reuses it or adds it if missing.
  WAN mode runs DNS on 10.43.0.1:53 and forwards IPv4 through the host's upstream.

The optional --proxy feature is an HTTP proxy at 10.43.0.1:8080 for image
conversion / rewriting / ad blocking. It is not required for normal TCP,
UDP, or QUIC traffic.`)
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
	st := state{Iface: iface, Started: time.Now(), WAN: cfg.WAN}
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

	serviceErr := make(chan error, 1)
	if cfg.WAN {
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
		go func() { serviceErr <- dns.Serve() }()
	}

	fmt.Printf("TetherRev: %s is %s/24, iPad is %s/24\n", iface, hostIP, deviceIP)
	if cfg.WAN {
		fmt.Printf("WAN: NAT via %s, DNS on %s:53\n", st.Upstream, hostIP)
	} else {
		fmt.Println("WAN: disabled (LAN-only mode)")
	}

	if cfg.Proxy || cfg.Rewrite || cfg.Adblock || cfg.MaxImage > 0 {
		px := proxy.New(proxy.Options{
			Addr:     hostIP + ":8080",
			Rewrite:  cfg.Rewrite,
			Adblock:  cfg.Adblock,
			MaxImage: cfg.MaxImage,
		})
		if err := px.Start(); err != nil {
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

	select {
	case <-signals:
		fmt.Println("\nTetherRev: cleaning up")
		return nil
	case err := <-serviceErr:
		return fmt.Errorf("DNS listener stopped: %w", err)
	}
}

func cleanupState(st state, stateFile string) error {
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
