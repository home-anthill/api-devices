package initialization

import (
	"api-devices/controllercommands"
	"api-devices/db"
	"api-devices/mqttclient"
	"context"
	"net"
	"os"
	"strconv"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

type Runtime struct {
	Logger   *zap.SugaredLogger
	Server   *grpc.Server
	Listener net.Listener
	Mongo    *mongo.Client
	MQTT     *mqttclient.Client
}

// Start wires the service and waits until MQTT is ready before returning.
func Start() Runtime {
	// 1. Init logger
	logger := InitLogger()

	// 2. Init env
	if err := InitEnv(logger); err != nil {
		logger.Fatalf("InitEnv failed: %v", err)
	}

	// 2. Init mongo
	mongoClient := db.InitDb(logger)
	collection := db.GetCollections(mongoClient).Controllers
	controllers := db.NewControllerStore(collection)
	commandStore := db.NewCommandStore(collection)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	indexErr := commandStore.EnsureIndexes(ctx)
	cancel()
	if indexErr != nil {
		logger.Fatalf("Command collection initialization failed: %v", indexErr)
	}

	// 3. Init mqtt
	var commands *controllercommands.Service
	mqttBroker, err := mqttclient.New(logger, func(topic string, payload []byte) {
		commands.HandleAcknowledgment(topic, payload)
	})
	if err != nil {
		logger.Fatalf("MQTT initialization failed: %v", err)
	}
	commands = controllercommands.New(logger, controllers, commandStore, mqttBroker.PublishCommand, commandTimeout())

	mqttToken := mqttBroker.Connect()
	mqttToken.Wait()
	if err = mqttToken.Error(); err != nil {
		logger.Fatalf("MQTT connection failed: %v", err)
	}
	if !mqttBroker.WaitForCommandReplies(6 * time.Second) {
		logger.Fatal("MQTT command acknowledgment subscription failed")
	}
	logger.Info("MQTT running")

	server, listener := startServer(logger, controllers, commands)
	return Runtime{Logger: logger, Server: server, Listener: listener, Mongo: mongoClient, MQTT: mqttBroker}
}

func commandTimeout() time.Duration {
	if seconds, err := strconv.Atoi(os.Getenv("CONTROLLER_COMMAND_TIMEOUT_SECONDS")); err == nil && seconds >= 1 && seconds <= 60 {
		return time.Duration(seconds) * time.Second
	}
	return 15 * time.Second
}
