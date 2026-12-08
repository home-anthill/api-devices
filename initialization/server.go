package initialization

import (
	"api-devices/api"
	pbd "api-devices/api/device"
	pbr "api-devices/api/register"
	"api-devices/controllercommands"
	"api-devices/db"
	"net"
	"os"
	"path/filepath"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
)

func startServer(
	logger *zap.SugaredLogger,
	controllers *db.ControllerStore,
	commands *controllercommands.Service,
) (*grpc.Server, net.Listener) {

	// Create new gRPC server with (blank) options
	var server *grpc.Server
	if os.Getenv("GRPC_TLS") == "true" {
		certFolder := os.Getenv("CERT_FOLDER_PATH")
		creds, credErr := credentials.NewServerTLSFromFile(
			filepath.Join(certFolder, "server-cert.pem"),
			filepath.Join(certFolder, "server-key.pem"),
		)
		if credErr != nil {
			logger.Fatalf("StartServer - NewServerTLSFromFile error %v", credErr)
		}
		logger.Info("StartServer - gRPC TLS security enabled")
		server = grpc.NewServer(grpc.Creds(creds))
	} else {
		logger.Info("StartServer - gRPC TLS security not enabled")
		server = grpc.NewServer()
	}

	// Register standard health check server using grpc_health_v1 package
	hs := health.NewServer()
	grpc_health_v1.RegisterHealthServer(server, hs)

	// Register the service with the server
	pbr.RegisterRegistrationServer(server, api.NewRegistrationHandler(logger, controllers))
	pbd.RegisterDeviceServer(server, api.NewDeviceHandler(logger, controllers, commands))

	// Start gRPC listener
	grpcURL := os.Getenv("GRPC_URL")
	listener, errGrpc := net.Listen("tcp", grpcURL)
	if errGrpc != nil {
		logger.Fatalf("StartServer - failed to listen: %v", errGrpc)
	}
	logger.Infof("StartServer - gRPC client listening at %s", listener.Addr().String())

	return server, listener
}
