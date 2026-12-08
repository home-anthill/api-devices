package db

import (
	"api-devices/models"
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

var (
	ErrCommandReservationConflict = errors.New("another command was submitted")
	ErrExpireCommand              = errors.New("cannot expire command")
)

// CommandStore persists controller commands and their confirmed values.
type CommandStore struct {
	commands    *mongo.Collection
	controllers *mongo.Collection
}

// NewCommandStore uses the controller collection and its database's command collection.
func NewCommandStore(controllers *mongo.Collection) *CommandStore {
	return &CommandStore{
		commands:    controllers.Database().Collection("controller_commands"),
		controllers: controllers,
	}
}

// EnsureIndexes creates indexes for pending-command uniqueness and record expiration.
func (s *CommandStore) EnsureIndexes(ctx context.Context) error {
	_, err := s.commands.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "deviceUuid", Value: 1}}, Options: options.Index().SetUnique(true).
			SetPartialFilterExpression(bson.M{"status": models.CommandPending})},
		{Keys: bson.D{{Key: "expiresAt", Value: 1}}, Options: options.Index().SetExpireAfterSeconds(86400)},
	})
	return err
}

// FindCommand looks up a command by device UUID and command ID.
func (s *CommandStore) FindCommand(ctx context.Context, deviceUUID, commandID string) (models.ControllerCommand, error) {
	var command models.ControllerCommand
	err := s.commands.FindOne(ctx, bson.M{
		"deviceUuid": deviceUUID,
		"_id":        commandID,
	}).Decode(&command)
	return command, err
}

// FindPendingCommand looks up a matching command that is still pending and unexpired.
func (s *CommandStore) FindPendingCommand(ctx context.Context, deviceUUID, commandID string, now time.Time) (models.ControllerCommand, error) {
	var command models.ControllerCommand
	err := s.commands.FindOne(ctx, pendingCommandFilter(deviceUUID, commandID, now)).Decode(&command)
	return command, err
}

// ReserveCommand expires stale reservations and inserts the command or returns the pending conflict.
func (s *CommandStore) ReserveCommand(ctx context.Context, command models.ControllerCommand) (*models.ControllerCommand, error) {
	_, err := s.commands.UpdateOne(ctx, bson.M{
		"deviceUuid": command.DeviceUUID,
		"status":     models.CommandPending,
		"expiresAt":  bson.M{"$lte": time.Now()},
	}, bson.M{"$set": bson.M{
		"status":         models.CommandTimedOut,
		"result.message": models.CommandTimeoutMessage,
	}})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrExpireCommand, err)
	}

	_, err = s.commands.InsertOne(ctx, command)
	if mongo.IsDuplicateKeyError(err) {
		var pending models.ControllerCommand
		lookupErr := s.commands.FindOne(ctx, bson.M{
			"deviceUuid": command.DeviceUUID,
			"status":     models.CommandPending,
		}).Decode(&pending)
		if lookupErr == nil {
			return &pending, nil
		}
		return nil, ErrCommandReservationConflict
	}
	if err != nil {
		return nil, fmt.Errorf("cannot create command: %w", err)
	}
	return nil, nil
}

// RecordPublishFailure marks a command as failed if it is still pending.
func (s *CommandStore) RecordPublishFailure(ctx context.Context, commandID string) error {
	result := models.CommandResult{Status: models.CommandSendFailed, Message: "Could not send command"}
	_, err := s.commands.UpdateOne(ctx, bson.M{
		"_id":    commandID,
		"status": models.CommandPending,
	}, bson.M{"$set": bson.M{
		"status": result.Status,
		"result": result,
	}})
	return err
}

// CompleteCommand applies the result and reported values in a single transaction.
func (s *CommandStore) CompleteCommand(ctx context.Context, command models.ControllerCommand, result models.CommandResult, receivedAt time.Time) error {
	session, err := s.commands.Database().Client().StartSession()
	if err != nil {
		return err
	}
	defer session.EndSession(ctx)
	_, err = session.WithTransaction(ctx, func(tx context.Context) (any, error) {
		filter := pendingCommandFilter(command.DeviceUUID, command.ID, time.Now())
		updated, commandUpdateErr := s.commands.UpdateOne(tx, filter,
			bson.M{"$set": bson.M{
				"status": result.Status,
				"result": result,
			}})
		if commandUpdateErr != nil || updated.MatchedCount == 0 {
			return nil, commandUpdateErr
		}
		for _, value := range result.Values {
			update, controllerUpdateErr := s.controllers.UpdateOne(tx, bson.M{
				"_id": value.Controller,
			}, bson.M{"$set": bson.M{
				"status":     models.Status{Value: value.Value, CreatedAt: receivedAt, ModifiedAt: receivedAt},
				"modifiedAt": receivedAt,
			}})
			if controllerUpdateErr != nil {
				return nil, controllerUpdateErr
			}
			if update.MatchedCount != 1 {
				return nil, errors.New("confirmed controller no longer exists")
			}
		}
		return nil, nil
	}, options.Transaction().SetWriteConcern(writeconcern.Majority()))
	return err
}

// pendingCommandFilter matches only the specified command while it can still be completed.
func pendingCommandFilter(deviceUUID, commandID string, now time.Time) bson.M {
	return bson.M{
		"deviceUuid": deviceUUID,
		"_id":        commandID,
		"status":     models.CommandPending,
		"expiresAt":  bson.M{"$gt": now},
	}
}
