package api

import (
	"api-devices/api/register"
	"api-devices/db"
	"api-devices/models"
	"api-devices/utils"
	"context"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// RegistrationHandler implements the gRPC Registration service.
type RegistrationHandler struct {
	register.UnimplementedRegistrationServer
	controllers *db.ControllerStore
	logger      *zap.SugaredLogger
}

// NewRegistrationHandler creates a gRPC registration handler backed by the controller store.
func NewRegistrationHandler(logger *zap.SugaredLogger, controllers *db.ControllerStore) *RegistrationHandler {
	return &RegistrationHandler{
		controllers: controllers,
		logger:      logger,
	}
}

// Register validates the request and inserts or updates the controller feature.
func (r *RegistrationHandler) Register(ctx context.Context, in *register.RegisterRequest) (*register.RegisterReply, error) {
	r.logger.Infof("gRPC - Register - Called for deviceUuid: %s, mac: %s", in.DeviceUuid, in.Mac)

	if in.Feature == nil {
		r.logger.Error("gRPC - Register - missing feature field")
		return nil, status.Errorf(codes.InvalidArgument, "feature is required")
	}
	if _, err := uuid.Parse(in.DeviceUuid); err != nil {
		r.logger.Errorf("gRPC - Register - deviceUuid is not a valid UUID: %v", err)
		return nil, status.Errorf(codes.InvalidArgument, "deviceUuid is not a valid UUID")
	}

	profileOwnerID, err := bson.ObjectIDFromHex(in.ProfileOwnerId)
	if err != nil {
		r.logger.Errorf("gRPC - Register - Cannot update db: profileOwnerId is not a valid ObjectID: %v", err)
		return nil, status.Errorf(codes.InvalidArgument, "profileOwnerId is not a valid ObjectID: %v", err)
	}
	mac, err := utils.NormalizeMAC(in.Mac)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if err = utils.ValidateDeviceText(in.Model, in.Manufacturer); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	now := time.Now()
	apiTokenEncrypted, err := utils.EncryptAPIToken(in.ApiToken)
	if err != nil {
		r.logger.Errorf("gRPC - Register - Cannot encrypt apiToken: %v", err)
		return nil, status.Errorf(codes.Internal, "cannot register controller")
	}
	apiTokenHash, err := utils.HashAPIToken(in.ApiToken)
	if err != nil {
		r.logger.Errorf("gRPC - Register - Cannot hash apiToken: %v", err)
		return nil, status.Errorf(codes.Internal, "cannot register controller")
	}

	err = r.controllers.Register(ctx, models.Controller{
		ProfileOwnerID:    profileOwnerID,
		APITokenHash:      apiTokenHash,
		APITokenEncrypted: apiTokenEncrypted,
		DeviceUUID:        in.DeviceUuid,
		Mac:               mac,
		Model:             in.Model,
		Manufacturer:      in.Manufacturer,
		FeatureUUID:       in.Feature.FeatureUuid,
		FeatureName:       in.Feature.FeatureName,
		Status:            models.Status{Value: -999, CreatedAt: now, ModifiedAt: now},
		CreatedAt:         now, ModifiedAt: now,
	})

	if err != nil {
		r.logger.Errorf("gRPC - Register - Cannot update db with the registered device: %v", err)
		return nil, status.Errorf(codes.Internal, "cannot register controller: %v", err)
	}

	return &register.RegisterReply{
		Status:  "200",
		Message: "Inserted",
	}, nil
}
