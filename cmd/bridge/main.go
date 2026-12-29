package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"clustta/internal/bridge"
	mcpserver "clustta/internal/bridge/mcp"
	_ "github.com/mattn/go-sqlite3"
)

func main() {
	mcpserver.MountDefault()
	bridge.Start()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	fmt.Println("\nShutting down...")
	bridge.Stop()
}
