package main

import (
	"api-devices/initialization"
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	runtime := initialization.Start()
	logger := runtime.Logger
	defer logger.Sync()

	// Start gRPC server in a goroutine
	go func() {
		logger.Infof("gRPC - starting server at %v", runtime.Listener.Addr())
		if err := runtime.Server.Serve(runtime.Listener); err != nil {
			logger.Fatalf("gRPC server failed to serve: %v", err)
		}
	}()

	// Wait for termination signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	sig := <-quit
	logger.Infof("Received signal %v, shutting down...", sig)

	// Gracefully stop gRPC server
	runtime.Server.GracefulStop()
	runtime.MQTT.Disconnect()
	logger.Info("gRPC server stopped")

	// Disconnect MongoDB
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := runtime.Mongo.Disconnect(ctx); err != nil {
		logger.Errorf("MongoDB disconnect error: %v", err)
	} else {
		logger.Info("MongoDB disconnected")
	}
}
