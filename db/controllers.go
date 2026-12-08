package db

import (
	"api-devices/models"
	"context"
	"maps"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// ControllerStore reads and writes registered controller features.
type ControllerStore struct {
	collection *mongo.Collection
}

// NewControllerStore creates a store backed by the given MongoDB collection.
func NewControllerStore(collection *mongo.Collection) *ControllerStore {
	return &ControllerStore{collection: collection}
}

// Find looks up a controller feature by device identity, feature identity, and API token hash.
func (s *ControllerStore) Find(ctx context.Context, deviceUUID, mac, featureUUID, featureName, tokenHash string) (models.Controller, error) {
	var controller models.Controller
	err := s.collection.FindOne(ctx, bson.M{
		"deviceUuid":   deviceUUID,
		"mac":          mac,
		"featureUuid":  featureUUID,
		"featureName":  featureName,
		"apiTokenHash": tokenHash,
	}).Decode(&controller)
	return controller, err
}

// FindByID looks up a controller feature by its MongoDB document ID.
func (s *ControllerStore) FindByID(ctx context.Context, id bson.ObjectID) (models.Controller, error) {
	var controller models.Controller
	err := s.collection.FindOne(ctx, bson.M{
		"_id": id,
	}).Decode(&controller)
	return controller, err
}

// Delete removes matching device and feature records and returns the number deleted.
func (s *ControllerStore) Delete(ctx context.Context, deviceUUID, featureUUID string) (int64, error) {
	result, err := s.collection.DeleteMany(ctx, bson.M{
		"deviceUuid":  deviceUUID,
		"featureUuid": featureUUID,
	})
	if err != nil {
		return 0, err
	}
	return result.DeletedCount, nil
}

// Register inserts or updates a controller feature with its registration data and initial status.
func (s *ControllerStore) Register(ctx context.Context, controller models.Controller) error {
	identity := bson.M{
		"profileOwnerId": controller.ProfileOwnerID,
		"apiTokenHash":   controller.APITokenHash,
		"deviceUuid":     controller.DeviceUUID,
		"mac":            controller.Mac,
		"model":          controller.Model,
		"manufacturer":   controller.Manufacturer,
		"featureUuid":    controller.FeatureUUID,
		"featureName":    controller.FeatureName,
	}
	// Keep the dotted updates so re-registration preserves other status fields.
	fields := bson.M{
		"apiTokenEncrypted": controller.APITokenEncrypted,
		"status.value":      controller.Status.Value,
		"status.createdAt":  controller.Status.CreatedAt,
		"status.modifiedAt": controller.Status.ModifiedAt,
		"createdAt":         controller.CreatedAt,
		"modifiedAt":        controller.ModifiedAt,
	}
	maps.Copy(fields, identity)
	_, err := s.collection.UpdateOne(ctx, identity, bson.M{"$set": fields}, options.UpdateOne().SetUpsert(true))
	return err
}
