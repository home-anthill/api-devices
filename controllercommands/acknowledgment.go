package controllercommands

import (
	"api-devices/models"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// acknowledgment carries the signed MQTT reply from the firmware.
type acknowledgment struct {
	DeviceUUID string          `json:"deviceUuid"`
	CommandID  string          `json:"commandId"`
	Timestamp  int64           `json:"timestamp"`
	Result     json.RawMessage `json:"result"`
	Signature  string          `json:"signature"`
}

// HandleAcknowledgment processes a broker reply within the command processing timeout.
func (s *Service) HandleAcknowledgment(topic string, payload []byte) {
	ctx, cancel := context.WithTimeout(context.Background(), processingTimeout)
	defer cancel()
	if err := s.applyAcknowledgment(ctx, topic, payload); err != nil {
		s.logger.Warnw("Could not process controller acknowledgment", "error", err)
	}
}

// applyAcknowledgment verifies a reply and completes its pending command.
func (s *Service) applyAcknowledgment(ctx context.Context, topic string, payload []byte) error {
	// check inputs
	if len(payload) > 2048 {
		return nil
	}
	var reply acknowledgment
	if json.Unmarshal(payload, &reply) != nil || topic != fmt.Sprintf("devices/%s/acks/%s", reply.DeviceUUID, reply.CommandID) {
		return nil
	}
	if _, err := uuid.Parse(reply.DeviceUUID); err != nil {
		return nil
	}
	if _, err := uuid.Parse(reply.CommandID); err != nil {
		return nil
	}
	now := time.Now()
	if reply.Timestamp < now.Unix()-60 || reply.Timestamp > now.Unix()+60 {
		return nil
	}

	// find pending command
	record, err := s.commands.FindPendingCommand(ctx, reply.DeviceUUID, reply.CommandID, now)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(record.Requested) == 0 {
		return errors.New("pending controller command contains no values")
	}

	// find controller
	controller, err := s.controllers.FindByID(ctx, record.Requested[0].Controller)
	if err != nil {
		return err
	}
	key, err := controllerAPIToken(controller)
	if err != nil {
		return err
	}
	if !reply.verify(key) {
		return nil
	}
	var result models.CommandResult
	if json.Unmarshal(reply.Result, &result) != nil || len(result.Message) > 256 {
		return nil
	}
	switch result.Status {
	case models.CommandConfirmed:
		if len(result.Values) != len(record.Requested) {
			return nil
		}
		for i, requested := range record.Requested {
			if result.Values[i].FeatureUUID != requested.FeatureUUID {
				return nil
			}
			result.Values[i].Controller = requested.Controller
		}
	case models.CommandRejected:
		if len(result.Values) != 0 {
			return nil
		}
	default:
		return nil
	}
	return s.commands.CompleteCommand(ctx, record, result, now)
}
