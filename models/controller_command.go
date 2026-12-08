package models

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

const (
	CommandPending        = "pending"
	CommandTimedOut       = "timed_out"
	CommandConfirmed      = "confirmed"
	CommandRejected       = "rejected"
	CommandSendFailed     = "send_failed"
	CommandTimeoutMessage = "No confirmation received"
)

type CommandValue struct {
	FeatureUUID string        `json:"featureUuid" bson:"featureUuid"`
	Value       float32       `json:"value" bson:"value"`
	Controller  bson.ObjectID `json:"-" bson:"controller"`
}

type CommandResult struct {
	Status  string         `json:"status" bson:"status"`
	Values  []CommandValue `json:"appliedValues" bson:"values"`
	Message string         `json:"message" bson:"message"`
}

type ControllerCommand struct {
	ID         string         `bson:"_id"`
	DeviceUUID string         `bson:"deviceUuid"`
	CreatedAt  time.Time      `bson:"createdAt"`
	ExpiresAt  time.Time      `bson:"expiresAt"`
	Status     string         `bson:"status"`
	Requested  []CommandValue `bson:"requested"`
	Result     CommandResult  `bson:"result"`
}
