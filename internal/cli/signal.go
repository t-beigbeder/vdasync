package cli

import (
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

type SignalHandler struct {
	mx       sync.Mutex
	lgr      *slog.Logger
	cleanups []func(*slog.Logger) error
}

func MakeSignalHandler(lgr *slog.Logger) *SignalHandler {
	sh := &SignalHandler{lgr: lgr}
	chEx := make(chan os.Signal, 1)
	signal.Notify(chEx, os.Interrupt, syscall.SIGTERM)
	go func() {
		for sig := range chEx {
			lgr.Error("main: signal received, preparing to exit", "signal", sig)
			go func() {
				second := false
				for sig2 := range chEx {
					if !second {
						lgr.Error("main: signal already received, preparing to exit, send it 3rd time to abort", "signal", sig2)
						second = true
						continue
					}
					lgr.Error("main: 3rd signal sent, will abort now", "signal", sig2)
					time.Sleep(100 * time.Millisecond)
					os.Exit(1)
				}
			}()
			for _, fcu := range sh.cleanups {
				if err := fcu(sh.lgr); err != nil {
					lgr.Error("main: cleanup error", "err", err)
				}
			}
			lgr.Info("main: shutdown completed")
			time.Sleep(100 * time.Millisecond)
			os.Exit(1)
		}
	}()
	return sh
}

func (sh *SignalHandler) RegisterCleanupFunction(f func(lgr *slog.Logger) error) {
	sh.mx.Lock()
	defer sh.mx.Unlock()
	sh.cleanups = append(sh.cleanups, f)
}
