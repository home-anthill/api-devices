package controllercommands

import (
	"api-devices/db"
	"api-devices/models"
	"api-devices/utils"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.uber.org/zap"
)

const (
	processingTimeout = 5 * time.Second
	maxFeatureValues  = 4
)

// FeatureValue identifies a controller feature and its requested value.
type FeatureValue struct {
	FeatureUUID string
	FeatureName string
	Value       float32
}

// Request carries the device identity, API token, and requested feature values.
type Request struct {
	DeviceUUID string
	Mac        string
	APIToken   string
	Values     []FeatureValue
}

// Submission reports the new command or an existing pending conflict.
type Submission struct {
	Command  models.ControllerCommand
	Conflict bool
}

// ErrorKind classifies a command failure for transport adapters.
type ErrorKind int

const (
	InvalidArgument ErrorKind = iota
	NotFound
	Aborted
	Internal
)

// Error describes a command failure and its category.
type Error struct {
	Kind    ErrorKind
	Message string
}

// Error returns the command failure message.
func (err *Error) Error() string { return err.Message }

// commandError formats a failure with the given category.
func commandError(kind ErrorKind, format string, args ...any) error {
	return &Error{Kind: kind, Message: fmt.Sprintf(format, args...)}
}

// Service coordinates controller commands and firmware acknowledgments.
type Service struct {
	controllers *db.ControllerStore
	commands    *db.CommandStore
	publish     func(context.Context, string, []byte) error
	timeout     time.Duration
	logger      *zap.SugaredLogger
}

// New creates a command service with the given stores, publisher, and timeout.
func New(logger *zap.SugaredLogger, controllers *db.ControllerStore, commands *db.CommandStore,
	publish func(context.Context, string, []byte) error, timeout time.Duration) *Service {
	return &Service{controllers: controllers, commands: commands, publish: publish, timeout: timeout, logger: logger}
}

// GetStatus returns the current status of a command for the specified device.
func (s *Service) GetStatus(ctx context.Context, deviceUUID, commandID string) (models.ControllerCommand, error) {
	record, err := s.commands.FindCommand(ctx, deviceUUID, commandID)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return models.ControllerCommand{}, commandError(NotFound, "command not found")
	}
	if err != nil {
		return models.ControllerCommand{}, commandError(Internal, "cannot read command")
	}
	return visibleStatus(record), nil
}

// visibleStatus reports an expired pending command as timed out.
func visibleStatus(record models.ControllerCommand) models.ControllerCommand {
	if record.Status == models.CommandPending && !time.Now().Before(record.ExpiresAt) {
		record.Status = models.CommandTimedOut
		record.Result.Message = models.CommandTimeoutMessage
	}
	return record
}

// Submit reserves and publishes a command awaiting firmware confirmation.
func (s *Service) Submit(ctx context.Context, in Request) (Submission, error) {
	ctx, cancel := context.WithTimeout(ctx, processingTimeout)
	defer cancel()
	s.logger.Infof("Submitting controller command for deviceUuid: %s, mac: %s, featureValues: %d", in.DeviceUUID, in.Mac, len(in.Values))

	if len(in.Values) == 0 {
		return Submission{}, commandError(InvalidArgument, "no feature values")
	}
	if len(in.Values) > maxFeatureValues {
		s.logger.Errorf("too many feature values: %d", len(in.Values))
		return Submission{}, commandError(InvalidArgument, "too many feature values: got %d, max %d", len(in.Values), maxFeatureValues)
	}
	if _, err := uuid.Parse(in.DeviceUUID); err != nil {
		s.logger.Errorf("invalid deviceUuid: %v", err)
		return Submission{}, commandError(InvalidArgument, "deviceUuid is not a valid UUID")
	}
	for _, value := range in.Values {
		// Device-specific ranges and lists are validated against registration by api-server.
		if math.IsNaN(float64(value.Value)) || math.IsInf(float64(value.Value), 0) {
			return Submission{}, commandError(InvalidArgument, "feature %s value must be finite", value.FeatureName)
		}
	}
	mac, err := utils.NormalizeMAC(in.Mac)
	if err != nil {
		return Submission{}, commandError(InvalidArgument, "%s", err)
	}
	apiTokenHash, err := utils.HashAPIToken(in.APIToken)
	if err != nil {
		s.logger.Errorf("Cannot hash apiToken: %v", err)
		return Submission{}, commandError(Internal, "cannot set controller value")
	}

	results := make([]signedFeature, len(in.Values))
	requested := make([]models.CommandValue, len(in.Values))
	seen := make(map[string]bool, len(in.Values))
	for i, value := range in.Values {
		if seen[value.FeatureUUID] || value.FeatureName == "reboot" {
			return Submission{}, commandError(InvalidArgument, "duplicate or unsupported feature")
		}
		seen[value.FeatureUUID] = true
		controller, lookupErr := s.controllers.Find(ctx, in.DeviceUUID, mac, value.FeatureUUID, value.FeatureName, apiTokenHash)
		if lookupErr != nil {
			s.logger.Errorf("Cannot find controller: %v", lookupErr)
			return Submission{}, commandError(NotFound, "cannot find controller: %v", lookupErr)
		}

		now := time.Now()
		nonce, nonceErr := randomHex(commandNonceBytes)
		if nonceErr != nil {
			s.logger.Errorf("Cannot generate command nonce: %v", nonceErr)
			return Submission{}, commandError(Internal, "cannot generate command nonce: %v", nonceErr)
		}
		command, signingErr := signCommand(controller, value.Value, now.Unix(), nonce)
		if signingErr != nil {
			s.logger.Errorf("Cannot sign MQTT command: %v", signingErr)
			return Submission{}, commandError(Internal, "cannot sign mqtt payload: %v", signingErr)
		}
		results[i] = command
		requested[i] = models.CommandValue{
			FeatureUUID: value.FeatureUUID,
			Value:       value.Value,
			Controller:  controller.ID,
		}
	}

	batch, err := json.Marshal(results)
	if err != nil {
		s.logger.Errorf("Cannot encode command batch: %v", err)
		return Submission{}, commandError(Internal, "cannot encode command batch")
	}
	created := time.Now()
	record := models.ControllerCommand{
		ID:         uuid.NewString(),
		DeviceUUID: in.DeviceUUID,
		Status:     models.CommandPending,
		CreatedAt:  created,
		ExpiresAt:  created.Add(s.timeout).Truncate(time.Second),
		Requested:  requested,
	}
	messageJSON, err := encodeCommand(record, in.APIToken, batch)
	if err != nil || len(messageJSON) > 3900 {
		return Submission{}, commandError(InvalidArgument, "command exceeds MQTT limit")
	}
	pending, err := s.commands.ReserveCommand(ctx, record)
	if errors.Is(err, db.ErrCommandReservationConflict) {
		return Submission{}, commandError(Aborted, "another command was submitted")
	}
	if err != nil {
		s.logger.Errorw("Could not reserve controller command", "error", err)
		if errors.Is(err, db.ErrExpireCommand) {
			return Submission{}, commandError(Internal, "cannot expire command")
		}
		return Submission{}, commandError(Internal, "cannot create command")
	}
	if pending != nil {
		return Submission{Conflict: true, Command: visibleStatus(*pending)}, nil
	}

	if err := s.publish(ctx, record.DeviceUUID, messageJSON); err != nil {
		s.logger.Warnw("MQTT controller publish failed", "error", err, "commandId", record.ID)
		if updateErr := s.commands.RecordPublishFailure(ctx, record.ID); updateErr != nil {
			return Submission{}, commandError(Internal, "cannot record publish failure")
		}
		command, readErr := s.GetStatus(ctx, record.DeviceUUID, record.ID)
		return Submission{Command: command}, readErr
	}
	return Submission{Command: visibleStatus(record)}, nil
}
