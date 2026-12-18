// Command specview serves a read-only web view of the OpenSpec changes and
// Markdown files of a project.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"specview/internal/server"
	"specview/internal/watcher"
)

func main() {
	port := flag.Int("port", 3100, "puerto HTTP (solo en localhost)")
	dir := flag.String("dir", ".", "directorio raíz del proyecto")
	flag.Parse()
	if err := run(*dir, *port); err != nil {
		log.Fatalf("specview: %v", err)
	}
}

func run(dir string, port int) error {
	root, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if root, err = filepath.EvalSymlinks(root); err != nil {
		return err
	}
	info, err := os.Stat(root)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s no es un directorio", root)
	}

	// Listen before watching so a busy port fails immediately.
	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return err
	}
	defer listener.Close()

	watch, err := watcher.New(root)
	if err != nil {
		log.Printf("recarga en vivo desactivada: %v", err)
	}

	srv := &http.Server{
		Handler:           server.New(root, watch),
		ReadHeaderTimeout: 5 * time.Second,
	}
	if watch != nil {
		// Ends the SSE streams so that Shutdown does not wait for them.
		srv.RegisterOnShutdown(func() { _ = watch.Close() })
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	done := make(chan error, 1)
	go func() { done <- srv.Serve(listener) }()
	log.Printf("specview: %s en http://localhost:%d", root, listener.Addr().(*net.TCPAddr).Port)

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return nil
}
