// Standalone Android subprocess. Build inside yamabiko/cmd/nb4a.
package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AFK-in-RL/yamabiko/internal/yamabiko"
)

func main() {
	cfg := os.Getenv("NB4A_TSUBASA_CONFIG")
	if cfg == "" || os.Getenv("TSUBASA_PASSWORD") == "" {
		log.Fatal("Tsubasa: missing profile")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// Avoid leaving an orphan tunnel behind if Android kills the VPN process.
	parent := os.Getppid()
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if os.Getppid() != parent || parent == 1 {
					stop()
					return
				}
			}
		}
	}()
	if err := yamabiko.RunProxy(ctx, []byte(cfg), func(_ net.Addr) {
		fmt.Println("Tsubasa ready")
	}); err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
}
