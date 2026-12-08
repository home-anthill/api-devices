package api

import (
	"api-devices/api/device"
	"api-devices/controllercommands"
	"api-devices/db"
	"api-devices/models"
	"api-devices/utils"
	"context"
	"errors"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// DeviceHandler implements the gRPC Device service.
type DeviceHandler struct {
	device.UnimplementedDeviceServer
	controllers *db.ControllerStore
	commands    *controllercommands.Service
	logger      *zap.SugaredLogger
}

// NewDeviceHandler creates a handler backed by the controller store and command service.
func NewDeviceHandler(logger *zap.SugaredLogger, controllers *db.ControllerStore, commands *controllercommands.Service) *DeviceHandler {
	return &DeviceHandler{controllers: controllers, commands: commands, logger: logger}
}

// GetValue retrieves the current value of a device feature from the database.
func (d *DeviceHandler) GetValue(ctx context.Context, in *device.GetValueRequest) (*device.GetValueResponse, error) {
	d.logger.Infof("gRPC - GetValue - Called for deviceUuid: %s, mac: %s", in.DeviceUuid, in.Mac)

	if _, err := uuid.Parse(in.DeviceUuid); err != nil {
		d.logger.Errorf("gRPC - GetValue - invalid deviceUuid: %v", err)
		return nil, status.Errorf(codes.InvalidArgument, "deviceUuid is not a valid UUID")
	}
	mac, err := utils.NormalizeMAC(in.Mac)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	apiTokenHash, err := utils.HashAPIToken(in.ApiToken)
	if err != nil {
		d.logger.Errorf("gRPC - GetValue - Cannot hash apiToken: %v", err)
		return nil, status.Errorf(codes.Internal, "cannot get controller")
	}

	// find controller from db by deviceUuid, mac, featureUuid, featureName, apiTokenHash
	controller, err := d.controllers.Find(ctx, in.DeviceUuid, mac, in.FeatureUuid, in.FeatureName, apiTokenHash)
	if err != nil {
		d.logger.Errorf("gRPC - GetValue - Cannot get device: %v", err)
		return nil, status.Errorf(codes.NotFound, "cannot find controller: %v", err)
	}

	statusResponse := device.GetValueResponse{
		FeatureUuid: controller.FeatureUUID,
		FeatureName: controller.FeatureName,
		Value:       controller.Status.Value,
		CreatedAt:   controller.Status.CreatedAt.UnixMilli(),
		ModifiedAt:  controller.Status.ModifiedAt.UnixMilli(),
	}
	return &statusResponse, nil
}

// DeleteValue removes a stored controller feature document from the database.
func (d *DeviceHandler) DeleteValue(ctx context.Context, in *device.DeleteValueRequest) (*device.SetValueResponse, error) {
	d.logger.Infof("gRPC - DeleteValue - Called for deviceUuid: %s, featureUuid: %s", in.DeviceUuid, in.FeatureUuid)

	if _, err := uuid.Parse(in.DeviceUuid); err != nil {
		d.logger.Errorf("gRPC - DeleteValue - invalid deviceUuid: %v", err)
		return nil, status.Errorf(codes.InvalidArgument, "deviceUuid is not a valid UUID")
	}
	if _, err := uuid.Parse(in.FeatureUuid); err != nil {
		d.logger.Errorf("gRPC - DeleteValue - invalid featureUuid: %v", err)
		return nil, status.Errorf(codes.InvalidArgument, "featureUuid is not a valid UUID")
	}

	// delete controller from db by deviceUuid, mac, featureUuid, featureName, apiTokenHash
	deleted, err := d.controllers.Delete(ctx, in.DeviceUuid, in.FeatureUuid)
	if err != nil {
		d.logger.Errorf("gRPC - DeleteValue - Cannot delete controller: %v", err)
		return nil, status.Errorf(codes.Internal, "cannot delete controller: %v", err)
	}

	d.logger.Debugf("gRPC - DeleteValue - deletedCount = %d", deleted)
	return &device.SetValueResponse{Status: "200", Message: "Deleted"}, nil
}

// SetValues submits controller values for firmware confirmation.
func (d *DeviceHandler) SetValues(ctx context.Context, in *device.SetValuesRequest) (*device.SetValueResponse, error) {
	values := make([]controllercommands.FeatureValue, len(in.FeatureValues))
	for i, value := range in.FeatureValues {
		values[i] = controllercommands.FeatureValue{
			FeatureUUID: value.GetFeatureUuid(),
			FeatureName: value.GetFeatureName(),
			Value:       value.GetValue(),
		}
	}
	// publish a command via MQTT and wait for response
	submission, err := d.commands.Submit(ctx, controllercommands.Request{
		DeviceUUID: in.DeviceUuid,
		Mac:        in.Mac,
		APIToken:   in.ApiToken,
		Values:     values,
	})
	if err != nil {
		return nil, commandRPCError(err)
	}
	responseStatus := "202"
	if submission.Conflict {
		responseStatus = "409"
	}
	return &device.SetValueResponse{
		Status:  responseStatus,
		Command: commandResponse(submission.Command),
	}, nil
}

// GetCommand returns the current status of a device's controller command.
func (d *DeviceHandler) GetCommand(ctx context.Context, in *device.GetCommandRequest) (*device.CommandStatus, error) {
	command, err := d.commands.GetStatus(ctx, in.DeviceUuid, in.CommandId)
	if err != nil {
		return nil, commandRPCError(err)
	}
	return commandResponse(command), nil
}

// commandResponse converts a tracked command to its gRPC status response.
func commandResponse(record models.ControllerCommand) *device.CommandStatus {
	values := make([]*device.SetValueRequest, 0, len(record.Result.Values))
	for _, value := range record.Result.Values {
		values = append(values, &device.SetValueRequest{FeatureUuid: value.FeatureUUID, Value: value.Value})
	}
	return &device.CommandStatus{
		CommandId:     record.ID,
		Status:        record.Status,
		ExpiresAt:     record.ExpiresAt.UnixMilli(),
		Message:       record.Result.Message,
		AppliedValues: values,
	}
}

// commandRPCError maps command service errors to gRPC status codes.
func commandRPCError(err error) error {
	var failure *controllercommands.Error
	if !errors.As(err, &failure) {
		return status.Error(codes.Internal, "controller command failed")
	}
	switch failure.Kind {
	case controllercommands.InvalidArgument:
		return status.Error(codes.InvalidArgument, failure.Message)
	case controllercommands.NotFound:
		return status.Error(codes.NotFound, failure.Message)
	case controllercommands.Aborted:
		return status.Error(codes.Aborted, failure.Message)
	default:
		return status.Error(codes.Internal, failure.Message)
	}
}
