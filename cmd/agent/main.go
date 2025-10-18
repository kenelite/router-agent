package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"router-agent/internal/alerts"
	"router-agent/internal/api"
	"router-agent/internal/calendar"
	"router-agent/internal/core"
	"router-agent/internal/homeassistant"
	"router-agent/internal/memory"
)

func main() {
	cfgPath := flag.String("c", "/etc/config/router-agent", "UCI config path")
	flag.Parse()

	cfg, err := core.LoadUCI(*cfgPath)
	if err != nil {
		log.Printf("warn: load uci: %v (using defaults)", err)
	}

	store, err := memory.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer store.Close()

	mux := api.NewMux(cfg, store)
	srv := &http.Server{Addr: cfg.Listen, Handler: mux}

	ctx, cancel := context.WithCancel(context.Background())

	// Start Home Assistant MQTT integration if configured
	var mqttIntegration *homeassistant.MQTTIntegration
	if cfg.HomeAssistant.MQTTBroker != "" {
		mqttIntegration = homeassistant.NewMQTTIntegration(*cfg)
		go func() {
			if err := mqttIntegration.Start(ctx); err != nil {
				log.Printf("mqtt: %v", err)
			}
		}()
	}

	// Start calendar sync scheduler (hourly)
	calendar.StartScheduler(ctx, store, time.Hour)

	// Start inventory alert scheduler (daily)
	if cfg.Alerts.InventoryCheckTime != "" {
		alerts.StartDailyScheduler(ctx, store, homeassistant.NewClient(*cfg), cfg.Alerts.InventoryCheckTime)
	}
	go func() {
		log.Printf("router-agent (Home AI) listening on %s", cfg.Listen)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http: %v", err)
		}
	}()

	sigc := make(chan os.Signal, 2)
	signal.Notify(sigc, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	for {
		s := <-sigc
		switch s {
		case syscall.SIGHUP:
			log.Printf("SIGHUP received (future: reload YAML/config)")
		case syscall.SIGINT, syscall.SIGTERM:
			log.Printf("signal %s: shutting down", s)
			cancel()
			ctx2, cancel2 := context.WithTimeout(ctx, 3*time.Second)
			_ = srv.Shutdown(ctx2)
			if mqttIntegration != nil {
				mqttIntegration.Stop()
			}
			cancel2()
			return
		}
	}
}
