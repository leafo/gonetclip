package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"
)

func main() {
	listenAddr := flag.String("listen", "0.0.0.0:42817", "listen address")
	maxRequestBytes := flag.Int64("max-request-bytes", 0, "maximum request body size in bytes (0 = unlimited)")
	password := flag.String("password", "", "enable HTTP Basic auth with this password")
	flag.Parse()

	server := NewServer(*maxRequestBytes)
	server.SetPassword(*password)
	httpServer := &http.Server{
		Addr:              *listenAddr,
		Handler:           server.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	printURLs(*listenAddr)
	if *password != "" {
		log.Printf("HTTP Basic auth enabled")
	}

	errCh := make(chan error, 1)
	go func() {
		err := httpServer.ListenAndServe()
		if err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
		close(errCh)
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		if err != nil {
			log.Fatalf("server error: %v", err)
		}
	case sig := <-sigCh:
		log.Printf("received signal %s, shutting down", sig)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(ctx); err != nil {
		log.Printf("graceful shutdown error: %v", err)
	}
}

func printURLs(listenAddr string) {
	host, port, err := net.SplitHostPort(listenAddr)
	if err != nil {
		log.Printf("serving on http://%s", listenAddr)
		return
	}

	log.Printf("gonetclip listening on http://localhost:%s", port)
	for _, ip := range lanIPs(host) {
		log.Printf("gonetclip LAN URL: http://%s:%s", ip, port)
	}
}

func lanIPs(host string) []string {
	host = strings.TrimSpace(host)
	if host != "" && host != "0.0.0.0" && host != "::" {
		if ip := net.ParseIP(host); ip != nil {
			return []string{ip.String()}
		}
		return []string{host}
	}

	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}

	set := map[string]struct{}{}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ip, _, err := net.ParseCIDR(addr.String())
			if err != nil || ip == nil {
				continue
			}
			v4 := ip.To4()
			if v4 == nil {
				continue
			}
			set[v4.String()] = struct{}{}
		}
	}

	ips := make([]string, 0, len(set))
	for ip := range set {
		ips = append(ips, ip)
	}
	sort.Strings(ips)
	return ips
}

func usageText() string {
	return `gonetclip is a LAN clipboard relay.`
}

func init() {
	flag.Usage = func() {
		_, _ = fmt.Fprintln(os.Stderr, usageText())
		flag.PrintDefaults()
	}
}
