package integration_tests

import (
	"api-devices/api"
	devicepb "api-devices/api/device"
	"api-devices/controllercommands"
	"api-devices/db"
	"api-devices/initialization"
	"api-devices/models"
	"api-devices/testutils"
	"api-devices/utils"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.uber.org/zap"
)

var _ = Describe("Devices", func() {
	var ctx context.Context
	var logger *zap.SugaredLogger
	var deviceHandler *api.DeviceHandler
	var commandService *controllercommands.Service
	var publish func(context.Context, string, []byte) error
	var client *mongo.Client
	var controllersCollection *mongo.Collection

	// profile info
	apiToken := "473a4861-632b-4915-b01e-cf1d41896601"
	profileOwnerId := bson.NewObjectID()
	// device info
	airConditionerUUID := uuid.NewString()
	airConditionerMac := "11:22:33:44:55:66"
	airConditionerModel := "ac-beko"
	airConditionerManufacturer := "ks89"
	thermostatUUID := uuid.NewString()
	thermostatMac := "AA:BB:CC:DD:EE:FF"
	thermostatModel := "thermostat"
	thermostatManufacturer := "ks89"
	// features info
	onFeatureUUID := uuid.NewString()
	setpointFeatureUUID := uuid.NewString()
	modeFeatureUUID := uuid.NewString()
	fanSpeedFeatureUUID := uuid.NewString()
	toleranceFeatureUUID := uuid.NewString()

	var onAirConditioner = models.Controller{
		// profile info
		ProfileOwnerID: profileOwnerId,
		APIToken:       apiToken,
		// device info
		ID:           bson.NewObjectID(), // controller _id
		DeviceUUID:   airConditionerUUID,
		Mac:          airConditionerMac,
		Model:        airConditionerModel,
		Manufacturer: airConditionerManufacturer,
		// feature info
		FeatureUUID: onFeatureUUID,
		FeatureName: "on",
		Status:      models.Status{},
		// dates
		CreatedAt:  time.Time{},
		ModifiedAt: time.Time{},
	}
	var setpointAirConditioner = models.Controller{
		// profile info
		ProfileOwnerID: profileOwnerId,
		APIToken:       apiToken,
		// device info
		ID:           bson.NewObjectID(), // controller _id
		DeviceUUID:   airConditionerUUID,
		Mac:          airConditionerMac,
		Model:        airConditionerModel,
		Manufacturer: airConditionerManufacturer,
		// feature info
		FeatureUUID: setpointFeatureUUID,
		FeatureName: "setpoint",
		Status:      models.Status{},
		// dates
		CreatedAt:  time.Time{},
		ModifiedAt: time.Time{},
	}
	var modeAirConditioner = models.Controller{
		// profile info
		ProfileOwnerID: profileOwnerId,
		APIToken:       apiToken,
		// device info
		ID:           bson.NewObjectID(), // controller _id
		DeviceUUID:   airConditionerUUID,
		Mac:          airConditionerMac,
		Model:        airConditionerModel,
		Manufacturer: airConditionerManufacturer,
		// feature info
		FeatureUUID: modeFeatureUUID,
		FeatureName: "mode",
		Status:      models.Status{},
		// dates
		CreatedAt:  time.Time{},
		ModifiedAt: time.Time{},
	}
	var fanSpeedAirConditioner = models.Controller{
		// profile info
		ProfileOwnerID: profileOwnerId,
		APIToken:       apiToken,
		// device info
		ID:           bson.NewObjectID(), // controller _id
		DeviceUUID:   airConditionerUUID,
		Mac:          airConditionerMac,
		Model:        airConditionerModel,
		Manufacturer: airConditionerManufacturer,
		// feature info
		FeatureUUID: fanSpeedFeatureUUID,
		FeatureName: "fanSpeed",
		Status:      models.Status{},
		// dates
		CreatedAt:  time.Time{},
		ModifiedAt: time.Time{},
	}

	var setpointThermostat = models.Controller{
		// profile info
		ProfileOwnerID: profileOwnerId,
		APIToken:       apiToken,
		// device info
		ID:           bson.NewObjectID(), // controller _id
		DeviceUUID:   thermostatUUID,
		Mac:          thermostatMac,
		Model:        thermostatModel,
		Manufacturer: thermostatManufacturer,
		// feature info
		FeatureUUID: setpointFeatureUUID,
		FeatureName: "setpoint",
		Status:      models.Status{},
		// dates
		CreatedAt:  time.Time{},
		ModifiedAt: time.Time{},
	}
	var toleranceThermostat = models.Controller{
		// profile info
		ProfileOwnerID: profileOwnerId,
		APIToken:       apiToken,
		// device info
		ID:           bson.NewObjectID(), // controller _id
		DeviceUUID:   thermostatUUID,
		Mac:          thermostatMac,
		Model:        thermostatModel,
		Manufacturer: thermostatManufacturer,
		// feature info
		FeatureUUID: toleranceFeatureUUID,
		FeatureName: "tolerance",
		Status:      models.Status{},
		// dates
		CreatedAt:  time.Time{},
		ModifiedAt: time.Time{},
	}

	checkFeature := func(
		client *api.DeviceHandler,
		status models.Status,
		deviceUUID,
		mac,
		model,
		manufacturer,
		expectedFeatureUUID,
		expectedFeatureName string,
		featureId bson.ObjectID,
	) {
		controller, err := testutils.FindOneById[models.Controller](ctx, controllersCollection, featureId)
		Expect(err).ShouldNot(HaveOccurred())
		// check profile info
		apiTokenHash, err := utils.HashAPIToken(apiToken)
		Expect(err).ToNot(HaveOccurred())
		Expect(controller.APITokenHash).To(Equal(apiTokenHash))
		decryptedToken, err := utils.DecryptAPIToken(controller.APITokenEncrypted)
		Expect(err).ShouldNot(HaveOccurred())
		Expect(decryptedToken).To(Equal(apiToken))
		Expect(controller.ProfileOwnerID).To(Equal(profileOwnerId))
		// check device info
		Expect(controller.ID).To(Equal(featureId))
		Expect(controller.DeviceUUID).To(Equal(deviceUUID))
		Expect(controller.Mac).To(Equal(mac))
		Expect(controller.Model).To(Equal(model))
		Expect(controller.Manufacturer).To(Equal(manufacturer))
		// check feature info
		Expect(controller.FeatureUUID).To(Equal(expectedFeatureUUID))
		Expect(controller.FeatureName).To(Equal(expectedFeatureName))
		Expect(controller.Status.Value).To(Equal(status.Value))

		responseGet, err := client.GetValue(ctx, &devicepb.GetValueRequest{
			// profile info
			ApiToken: apiToken,
			// device info
			DeviceUuid: deviceUUID,
			Mac:        mac,
			// feature info
			FeatureUuid: controller.FeatureUUID,
			FeatureName: controller.FeatureName,
		})
		Expect(err).ShouldNot(HaveOccurred())
		Expect(responseGet.GetValue()).To(Equal(status.Value))

		controller, err = testutils.FindOneById[models.Controller](ctx, controllersCollection, featureId)
		Expect(err).ShouldNot(HaveOccurred())
		Expect(controller.Status.Value).To(Equal(status.Value))
	}

	BeforeEach(func() {
		logger = initialization.InitLogger()
		Expect(initialization.InitEnv(logger)).To(Succeed())
		client = db.InitDb(logger)
		ctx = context.Background()
		controllersCollection = db.GetCollections(client).Controllers
		controllers := db.NewControllerStore(controllersCollection)
		commandStore := db.NewCommandStore(controllersCollection)
		Expect(commandStore.EnsureIndexes(ctx)).To(Succeed())
		publish = func(context.Context, string, []byte) error { return nil }
		commandService = controllercommands.New(logger, controllers, commandStore, func(ctx context.Context, uuid string, payload []byte) error {
			return publish(ctx, uuid, payload)
		}, 15*time.Second)
		deviceHandler = api.NewDeviceHandler(logger, controllers, commandService)
	})

	AfterEach(func() {
		testutils.DropCollection(ctx, controllersCollection)
		testutils.DropCollection(ctx, controllersCollection.Database().Collection("controller_commands"))

		Expect(client.Disconnect(ctx)).To(Succeed())
		logger.Sync()
	})

	acknowledge := func(deviceUUID, id string, values ...map[string]any) {
		result, err := json.Marshal(map[string]any{"status": "confirmed", "message": "Settings applied", "appliedValues": values})
		Expect(err).NotTo(HaveOccurred())
		timestamp := time.Now().Unix()
		mac := hmac.New(sha256.New, []byte(apiToken))
		fmt.Fprintf(mac, "controller-ack\n%s\n%s\n%d\n%s", deviceUUID, id, timestamp, result)
		reply, err := json.Marshal(map[string]any{
			"deviceUuid": deviceUUID,
			"commandId":  id,
			"timestamp":  timestamp,
			"result":     json.RawMessage(result),
			"signature":  hex.EncodeToString(mac.Sum(nil)),
		})
		Expect(err).NotTo(HaveOccurred())
		commandService.HandleAcknowledgment("devices/"+deviceUUID+"/acks/"+id, reply)
	}

	Context("calling devices grpc api", func() {
		DescribeTable("publishes and persists registered LG modes", func(value float32) {
			controller := modeAirConditioner
			controller.ID = bson.NewObjectID()
			controller.DeviceUUID = uuid.NewString()
			controller.FeatureUUID = uuid.NewString()
			controller.Model = "ac-lg"
			Expect(testutils.InsertOne(ctx, controllersCollection, controller)).To(Succeed())
			publishes := 0
			publish = func(context.Context, string, []byte) error { publishes++; return nil }
			response, err := deviceHandler.SetValues(ctx, &devicepb.SetValuesRequest{
				ApiToken:      apiToken,
				DeviceUuid:    controller.DeviceUUID,
				Mac:           controller.Mac,
				FeatureValues: []*devicepb.SetValueRequest{{FeatureUuid: controller.FeatureUUID, FeatureName: "mode", Value: value}},
			})
			Expect(err).ToNot(HaveOccurred())
			Expect(response.GetStatus()).To(Equal("202"))
			acknowledge(controller.DeviceUUID, response.Command.CommandId, map[string]any{"featureUuid": controller.FeatureUUID, "value": value})
			Expect(publishes).To(Equal(1))
			stored, err := testutils.FindOneById[models.Controller](ctx, controllersCollection, controller.ID)
			Expect(err).ToNot(HaveOccurred())
			Expect(stored.Status.Value).To(Equal(value))
		}, Entry("Auto", float32(3)), Entry("Heat", float32(4)))

		It("should setValues of an existing air-conditioner and get those values via getValues", func() {
			err := testutils.InsertOne(ctx, controllersCollection, onAirConditioner)
			Expect(err).ShouldNot(HaveOccurred())
			err = testutils.InsertOne(ctx, controllersCollection, setpointAirConditioner)
			Expect(err).ShouldNot(HaveOccurred())
			err = testutils.InsertOne(ctx, controllersCollection, modeAirConditioner)
			Expect(err).ShouldNot(HaveOccurred())
			err = testutils.InsertOne(ctx, controllersCollection, fanSpeedAirConditioner)
			Expect(err).ShouldNot(HaveOccurred())

			onStatus := models.Status{
				Value: 1,
			}
			setpointStatus := models.Status{
				Value: 10.23,
			}
			modeStatus := models.Status{
				Value: 1,
			}
			fanSpeedStatus := models.Status{
				Value: 2,
			}

			client := deviceHandler
			responseSet, err := client.SetValues(ctx, &devicepb.SetValuesRequest{
				// profile info
				ApiToken: apiToken,
				// device info
				DeviceUuid: airConditionerUUID,
				Mac:        airConditionerMac,
				// feature info
				FeatureValues: []*devicepb.SetValueRequest{
					{
						FeatureUuid: onAirConditioner.FeatureUUID,
						FeatureName: onAirConditioner.FeatureName,
						Value:       onStatus.Value,
					}, {
						FeatureUuid: setpointAirConditioner.FeatureUUID,
						FeatureName: setpointAirConditioner.FeatureName,
						Value:       setpointStatus.Value,
					}, {
						FeatureUuid: modeAirConditioner.FeatureUUID,
						FeatureName: modeAirConditioner.FeatureName,
						Value:       modeStatus.Value,
					}, {
						FeatureUuid: fanSpeedAirConditioner.FeatureUUID,
						FeatureName: fanSpeedAirConditioner.FeatureName,
						Value:       fanSpeedStatus.Value,
					},
				},
			})
			Expect(err).ShouldNot(HaveOccurred())
			Expect(responseSet.GetStatus()).To(Equal("202"))
			acknowledge(airConditionerUUID, responseSet.Command.CommandId,
				map[string]any{"featureUuid": onAirConditioner.FeatureUUID, "value": onStatus.Value},
				map[string]any{"featureUuid": setpointAirConditioner.FeatureUUID, "value": setpointStatus.Value},
				map[string]any{"featureUuid": modeAirConditioner.FeatureUUID, "value": modeStatus.Value},
				map[string]any{"featureUuid": fanSpeedAirConditioner.FeatureUUID, "value": fanSpeedStatus.Value},
			)

			// check air conditioner features
			checkFeature(client, onStatus, airConditionerUUID, airConditionerMac, airConditionerModel, airConditionerManufacturer, onAirConditioner.FeatureUUID, onAirConditioner.FeatureName, onAirConditioner.ID)
			checkFeature(client, setpointStatus, airConditionerUUID, airConditionerMac, airConditionerModel, airConditionerManufacturer, setpointAirConditioner.FeatureUUID, setpointAirConditioner.FeatureName, setpointAirConditioner.ID)
			checkFeature(client, modeStatus, airConditionerUUID, airConditionerMac, airConditionerModel, airConditionerManufacturer, modeAirConditioner.FeatureUUID, modeAirConditioner.FeatureName, modeAirConditioner.ID)
			checkFeature(client, fanSpeedStatus, airConditionerUUID, airConditionerMac, airConditionerModel, airConditionerManufacturer, fanSpeedAirConditioner.FeatureUUID, fanSpeedAirConditioner.FeatureName, fanSpeedAirConditioner.ID)
		})

		It("should update only the addressed controller when names match", func() {
			other := setpointAirConditioner
			other.ID = bson.NewObjectID()
			other.FeatureUUID = uuid.NewString()
			other.Status.Value = 18
			Expect(testutils.InsertOne(ctx, controllersCollection, setpointAirConditioner)).To(Succeed())
			Expect(testutils.InsertOne(ctx, controllersCollection, other)).To(Succeed())

			controllerAPI := deviceHandler
			submitted, err := controllerAPI.SetValues(ctx, &devicepb.SetValuesRequest{
				ApiToken:   apiToken,
				DeviceUuid: airConditionerUUID,
				Mac:        airConditionerMac,
				FeatureValues: []*devicepb.SetValueRequest{{
					FeatureUuid: setpointAirConditioner.FeatureUUID,
					FeatureName: other.FeatureName,
					Value:       22,
				}},
			})
			Expect(err).NotTo(HaveOccurred())
			acknowledge(airConditionerUUID, submitted.Command.CommandId,
				map[string]any{"featureUuid": setpointAirConditioner.FeatureUUID, "value": 22})

			stored, err := testutils.FindOneByKeyValue[models.Controller](ctx, controllersCollection, "featureUuid", setpointAirConditioner.FeatureUUID)
			Expect(err).NotTo(HaveOccurred())
			Expect(stored.Status.Value).To(Equal(float32(22)))
			sibling, err := testutils.FindOneByKeyValue[models.Controller](ctx, controllersCollection, "featureUuid", other.FeatureUUID)
			Expect(err).NotTo(HaveOccurred())
			Expect(sibling.Status.Value).To(Equal(float32(18)))
		})

		It("should setValues of an existing thermostat and get those values via getValues", func() {
			err := testutils.InsertOne(ctx, controllersCollection, setpointThermostat)
			Expect(err).ShouldNot(HaveOccurred())
			err = testutils.InsertOne(ctx, controllersCollection, toleranceThermostat)
			Expect(err).ShouldNot(HaveOccurred())

			setpointStatus := models.Status{
				Value: 10.23,
			}
			toleranceStatus := models.Status{
				Value: 2.1,
			}

			client := deviceHandler
			responseSet, err := client.SetValues(ctx, &devicepb.SetValuesRequest{
				// profile info
				ApiToken: apiToken,
				// device info
				DeviceUuid: thermostatUUID,
				Mac:        thermostatMac,
				// feature info
				FeatureValues: []*devicepb.SetValueRequest{
					{
						FeatureUuid: setpointThermostat.FeatureUUID,
						FeatureName: setpointThermostat.FeatureName,
						Value:       setpointStatus.Value,
					}, {
						FeatureUuid: toleranceThermostat.FeatureUUID,
						FeatureName: toleranceThermostat.FeatureName,
						Value:       toleranceStatus.Value,
					},
				},
			})
			Expect(err).ShouldNot(HaveOccurred())
			Expect(responseSet.GetStatus()).To(Equal("202"))
			acknowledge(thermostatUUID, responseSet.Command.CommandId,
				map[string]any{"featureUuid": setpointThermostat.FeatureUUID, "value": setpointStatus.Value},
				map[string]any{"featureUuid": toleranceThermostat.FeatureUUID, "value": toleranceStatus.Value},
			)

			// check thermostat features
			checkFeature(client, setpointStatus, thermostatUUID, thermostatMac, thermostatModel, thermostatManufacturer, setpointThermostat.FeatureUUID, setpointThermostat.FeatureName, setpointThermostat.ID)
			checkFeature(client, toleranceStatus, thermostatUUID, thermostatMac, thermostatModel, thermostatManufacturer, toleranceThermostat.FeatureUUID, toleranceThermostat.FeatureName, toleranceThermostat.ID)
		})

		It("reserves only one command for simultaneous submissions", func() {
			Expect(testutils.InsertOne(ctx, controllersCollection, onAirConditioner)).To(Succeed())
			request := &devicepb.SetValuesRequest{
				ApiToken: apiToken, DeviceUuid: airConditionerUUID, Mac: airConditionerMac,
				FeatureValues: []*devicepb.SetValueRequest{{
					FeatureUuid: onAirConditioner.FeatureUUID,
					FeatureName: onAirConditioner.FeatureName,
					Value:       1,
				}},
			}
			type submission struct {
				reply *devicepb.SetValueResponse
				err   error
			}
			start := make(chan struct{})
			outcomes := make(chan submission, 2)
			for range 2 {
				go func() {
					<-start
					reply, err := deviceHandler.SetValues(ctx, request)
					outcomes <- submission{reply: reply, err: err}
				}()
			}
			close(start)
			first, second := <-outcomes, <-outcomes
			Expect(first.err).NotTo(HaveOccurred())
			Expect(second.err).NotTo(HaveOccurred())
			Expect([]string{first.reply.GetStatus(), second.reply.GetStatus()}).To(ConsistOf("202", "409"))
			Expect(first.reply.GetCommand().GetCommandId()).To(Equal(second.reply.GetCommand().GetCommandId()))
		})

		It("releases an expired device command and ignores its late acknowledgment", func() {
			Expect(testutils.InsertOne(ctx, controllersCollection, onAirConditioner)).To(Succeed())
			commands := deviceHandler
			request := &devicepb.SetValuesRequest{
				ApiToken: apiToken, DeviceUuid: airConditionerUUID, Mac: airConditionerMac,
				FeatureValues: []*devicepb.SetValueRequest{{
					FeatureUuid: onAirConditioner.FeatureUUID,
					FeatureName: onAirConditioner.FeatureName,
					Value:       1,
				}},
			}
			first, err := commands.SetValues(ctx, request)
			Expect(err).NotTo(HaveOccurred())
			Expect(first.Command.Status).To(Equal("pending"))
			conflict, err := commands.SetValues(ctx, request)
			Expect(err).NotTo(HaveOccurred())
			Expect(conflict.Status).To(Equal("409"))
			Expect(conflict.Command.CommandId).To(Equal(first.Command.CommandId))
			_, err = controllersCollection.Database().Collection("controller_commands").UpdateByID(ctx,
				first.Command.CommandId, bson.M{"$set": bson.M{"expiresAt": time.Now().Add(-time.Second)}})
			Expect(err).NotTo(HaveOccurred())
			second, err := commands.SetValues(ctx, request)
			Expect(err).NotTo(HaveOccurred())
			Expect(second.Status).To(Equal("202"))
			values := map[string]any{"featureUuid": onAirConditioner.FeatureUUID, "value": 1}
			acknowledge(airConditionerUUID, first.Command.CommandId, values)
			old, err := commands.GetCommand(ctx, &devicepb.GetCommandRequest{
				DeviceUuid: airConditionerUUID,
				CommandId:  first.Command.CommandId,
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(old.Status).To(Equal("timed_out"))
			stored, err := testutils.FindOneById[models.Controller](ctx, controllersCollection, onAirConditioner.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(stored.Status.Value).To(Equal(onAirConditioner.Status.Value))
			acknowledge(airConditionerUUID, second.Command.CommandId, values)
			acknowledge(airConditionerUUID, second.Command.CommandId, values)
			current, err := commands.GetCommand(ctx, &devicepb.GetCommandRequest{
				DeviceUuid: airConditionerUUID,
				CommandId:  second.Command.CommandId,
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(current.Status).To(Equal("confirmed"))
			Expect(current.AppliedValues[0].Value).To(Equal(float32(1)))
		})

		When("getValues", func() {
			It("should return an error, because controller doesn't exist on db", func() {
				missingMacDevice := "99:99:99:99:99:99"
				client := deviceHandler
				_, err := client.GetValue(ctx, &devicepb.GetValueRequest{
					// profile info
					ApiToken: apiToken,
					// device info
					DeviceUuid: airConditionerUUID,
					Mac:        missingMacDevice,
					// feature info
					FeatureUuid: onFeatureUUID,
					FeatureName: "on",
				})
				Expect(err).Should(HaveOccurred())
				Expect(err.Error()).Should(ContainSubstring("cannot find controller"))
			})
		})

		When("setValues", func() {
			It("should return an error, because controller doesn't exist on db", func() {
				status := models.Status{
					Value: 20,
				}
				missingMacDevice := "99:99:99:99:99:99"
				client := deviceHandler
				_, err := client.SetValues(ctx, &devicepb.SetValuesRequest{
					// profile info
					ApiToken: apiToken,
					// device info
					DeviceUuid: airConditionerUUID,
					Mac:        missingMacDevice,
					// feature info
					FeatureValues: []*devicepb.SetValueRequest{
						{
							FeatureUuid: onFeatureUUID,
							FeatureName: "on",
							Value:       status.Value,
						},
					},
				})
				Expect(err).Should(HaveOccurred())
				Expect(err.Error()).Should(ContainSubstring("cannot find controller"))
			})

			It("should not update controller status when MQTT publish fails", func() {
				initialTimestamp := time.Now().Add(-time.Hour).Truncate(time.Millisecond)
				initialStatus := models.Status{
					Value:      7,
					CreatedAt:  initialTimestamp,
					ModifiedAt: initialTimestamp,
				}
				controller := onAirConditioner
				controller.Status = initialStatus
				err := testutils.InsertOne(ctx, controllersCollection, controller)
				Expect(err).ShouldNot(HaveOccurred())

				publish = func(context.Context, string, []byte) error { return errors.New("mqtt unavailable") }

				client := deviceHandler
				response, err := client.SetValues(ctx, &devicepb.SetValuesRequest{
					// profile info
					ApiToken: apiToken,
					// device info
					DeviceUuid: airConditionerUUID,
					Mac:        airConditionerMac,
					// feature info
					FeatureValues: []*devicepb.SetValueRequest{
						{
							FeatureUuid: onAirConditioner.FeatureUUID,
							FeatureName: onAirConditioner.FeatureName,
							Value:       1,
						},
					},
				})
				Expect(err).NotTo(HaveOccurred())
				Expect(response.Command.Status).To(Equal("send_failed"))

				storedController, err := testutils.FindOneById[models.Controller](ctx, controllersCollection, onAirConditioner.ID)
				Expect(err).ShouldNot(HaveOccurred())
				Expect(storedController.Status.Value).To(Equal(initialStatus.Value))
				Expect(storedController.Status.CreatedAt.Equal(initialStatus.CreatedAt)).To(BeTrue())
				Expect(storedController.Status.ModifiedAt.Equal(initialStatus.ModifiedAt)).To(BeTrue())
			})

			It("rolls back the whole status batch when a controller disappears after publish", func() {
				Expect(testutils.InsertOne(ctx, controllersCollection, onAirConditioner)).To(Succeed())
				Expect(testutils.InsertOne(ctx, controllersCollection, setpointAirConditioner)).To(Succeed())
				var deleteErr error
				publishes := 0
				publish = func(context.Context, string, []byte) error {
					publishes++
					_, deleteErr = controllersCollection.DeleteOne(ctx, bson.M{"_id": setpointAirConditioner.ID})
					return nil
				}
				response, err := deviceHandler.SetValues(ctx, &devicepb.SetValuesRequest{
					ApiToken: apiToken, DeviceUuid: airConditionerUUID, Mac: airConditionerMac,
					FeatureValues: []*devicepb.SetValueRequest{
						{FeatureUuid: onAirConditioner.FeatureUUID, FeatureName: onAirConditioner.FeatureName, Value: 1},
						{FeatureUuid: setpointAirConditioner.FeatureUUID, FeatureName: setpointAirConditioner.FeatureName, Value: 22},
					},
				})
				Expect(deleteErr).ToNot(HaveOccurred())
				Expect(err).NotTo(HaveOccurred())
				acknowledge(airConditionerUUID, response.Command.CommandId,
					map[string]any{"featureUuid": onAirConditioner.FeatureUUID, "value": 1},
					map[string]any{"featureUuid": setpointAirConditioner.FeatureUUID, "value": 22})
				Expect(publishes).To(Equal(1))
				stored, err := testutils.FindOneById[models.Controller](ctx, controllersCollection, onAirConditioner.ID)
				Expect(err).ToNot(HaveOccurred())
				Expect(stored.Status.Value).To(Equal(onAirConditioner.Status.Value))
			})

			It("stops before status updates when the request is cancelled during publish", func() {
				Expect(testutils.InsertOne(ctx, controllersCollection, onAirConditioner)).To(Succeed())
				requestCtx, cancel := context.WithCancel(ctx)
				defer cancel()
				publish = func(context.Context, string, []byte) error { cancel(); return nil }
				response, err := deviceHandler.SetValues(requestCtx, &devicepb.SetValuesRequest{
					ApiToken: apiToken, DeviceUuid: airConditionerUUID, Mac: airConditionerMac,
					FeatureValues: []*devicepb.SetValueRequest{{FeatureUuid: onAirConditioner.FeatureUUID, FeatureName: onAirConditioner.FeatureName, Value: 1}},
				})
				Expect(err).NotTo(HaveOccurred())
				Expect(response.Command.Status).To(Equal("pending"))
				stored, err := testutils.FindOneById[models.Controller](ctx, controllersCollection, onAirConditioner.ID)
				Expect(err).ToNot(HaveOccurred())
				Expect(stored.Status.Value).To(Equal(onAirConditioner.Status.Value))
			})
		})

		When("deleteValue", func() {
			It("should delete a controller by device and feature UUID", func() {
				err := testutils.InsertOne(ctx, controllersCollection, onAirConditioner)
				Expect(err).ShouldNot(HaveOccurred())
				err = testutils.InsertOne(ctx, controllersCollection, setpointAirConditioner)
				Expect(err).ShouldNot(HaveOccurred())

				client := deviceHandler
				response, err := client.DeleteValue(ctx, &devicepb.DeleteValueRequest{
					DeviceUuid:  airConditionerUUID,
					FeatureUuid: onAirConditioner.FeatureUUID,
				})
				Expect(err).ShouldNot(HaveOccurred())
				Expect(response.GetStatus()).To(Equal("200"))
				Expect(response.GetMessage()).To(Equal("Deleted"))

				_, err = testutils.FindOneById[models.Controller](ctx, controllersCollection, onAirConditioner.ID)
				Expect(err).Should(HaveOccurred())
				storedController, err := testutils.FindOneById[models.Controller](ctx, controllersCollection, setpointAirConditioner.ID)
				Expect(err).ShouldNot(HaveOccurred())
				Expect(storedController.FeatureUUID).To(Equal(setpointAirConditioner.FeatureUUID))
			})

			It("should return success when controller is already missing", func() {
				client := deviceHandler
				response, err := client.DeleteValue(ctx, &devicepb.DeleteValueRequest{
					DeviceUuid:  airConditionerUUID,
					FeatureUuid: onAirConditioner.FeatureUUID,
				})
				Expect(err).ShouldNot(HaveOccurred())
				Expect(response.GetStatus()).To(Equal("200"))
				Expect(response.GetMessage()).To(Equal("Deleted"))
			})
		})
	})
})
