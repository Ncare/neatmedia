package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"neatmedia/internal/config"
	"neatmedia/internal/organizer"
	"neatmedia/internal/server"
)

func main() {
	store, err := config.NewStore("")
	if err != nil {
		log.Fatalf("init config: %v", err)
	}
	engine := organizer.NewEngine(store)

	var (
		winMu   sync.RWMutex
		mainWin *mygo.Window
	)

	pickDir := func(title string, defaultPath string) (string, error) {
		winMu.RLock()
		parent := mainWin
		winMu.RUnlock()
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:            parent,
			Title:             title,
			DefaultPath:       defaultPath,
			Directory:         true,
			CreateDirectories: true,
		})
		if err != nil {
			return "", err
		}
		if len(paths) == 0 {
			return "", nil
		}
		return paths[0], nil
	}

	srv := server.New(server.Options{
		Mode:    "desktop",
		PickDir: pickDir,
		Store:   store,
		Engine:  engine,
	})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatalf("listen loopback: %v", err)
	}
	httpSrv := &http.Server{Handler: srv.Handler()}
	go func() {
		if err := httpSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("http server error: %v", err)
		}
	}()
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(ctx)
	}()

	pageURL := fmt.Sprintf("http://%s/", ln.Addr().String())

	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:  "NeatMedia — 轻量媒体刮削与整理工作台",
			Width:  1280,
			Height: 820,
			URL:    pageURL,
		})
		winMu.Lock()
		mainWin = win
		winMu.Unlock()
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
