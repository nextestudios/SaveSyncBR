package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"savesyncpspc/internal/central"
	"time"
)

func main() {
	dir, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	root := flag.String("dados", filepath.Join(dir, "SaveSyncBR"), "Pasta de dados e backups")
	port := flag.Int("porta", 8766, "Porta local")
	open := flag.Bool("abrir", true, "Abrir navegador padrão no Windows")
	flag.Parse()
	path, err := filepath.Abs(*root)
	if err != nil {
		log.Fatal(err)
	}
	ln, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		log.Fatal(err)
	}
	host := ln.Addr().String()
	url := "http://" + host
	fmt.Printf("SaveSync BR  |  %s\nDados: %s\nMantenha esta janela aberta. Ctrl+C para sair.\n", url, path)
	if *open && runtime.GOOS == "windows" {
		if err := exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url).Start(); err != nil {
			log.Print(err)
		}
	}
	s := http.Server{Handler: central.Handler(path, host), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: time.Minute}
	log.Fatal(s.Serve(ln))
}
