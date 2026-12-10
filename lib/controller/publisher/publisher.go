/*
 * Copyright 2019 InfAI (CC SES)
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *    http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package publisher

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/SENERGY-Platform/device-repository/v3/lib/configuration"
	"github.com/segmentio/kafka-go"
)

type Publisher struct {
	config          configuration.Config
	devicetypes     *kafka.Writer
	devicegroups    *kafka.Writer
	protocols       *kafka.Writer
	devices         *kafka.Writer
	hubs            *kafka.Writer
	concepts        *kafka.Writer
	characteristics *kafka.Writer
	aspects         *kafka.Writer
	aspectclasses   *kafka.Writer
	functions       *kafka.Writer
	deviceclasses   *kafka.Writer
	locations       *kafka.Writer
	graphs          *kafka.Writer
	things          *kafka.Writer
}

func New(conf configuration.Config, ctx context.Context) (*Publisher, error) {
	if conf.InitTopics {
		conf.GetLogger().Info("ensure kafka topics")
		err := InitTopic(
			conf.KafkaUrl,
			conf.DeviceTypeTopic,
			conf.DeviceGroupTopic,
			conf.ProtocolTopic,
			conf.DeviceTopic,
			conf.HubTopic,
			conf.ConceptTopic,
			conf.CharacteristicTopic,
			conf.AspectTopic,
			conf.AspectClassTopic,
			conf.FunctionTopic,
			conf.DeviceClassTopic,
			conf.LocationTopic,
			conf.GraphTopic,
			conf.ThingTopic)
		if err != nil {
			return nil, err
		}
	}
	conf.GetLogger().Info(fmt.Sprintf("produce to: %#v", []string{conf.DeviceTypeTopic, conf.ProtocolTopic, conf.DeviceTopic, conf.HubTopic, conf.ConceptTopic, conf.CharacteristicTopic, conf.LocationTopic, conf.GraphTopic, conf.ThingTopic}))
	devicetypes := getProducer(ctx, conf.KafkaUrl, conf.DeviceTypeTopic, conf.GetLogger())
	devicegroups := getProducer(ctx, conf.KafkaUrl, conf.DeviceGroupTopic, conf.GetLogger())
	devices := getProducer(ctx, conf.KafkaUrl, conf.DeviceTopic, conf.GetLogger())
	hubs := getProducer(ctx, conf.KafkaUrl, conf.HubTopic, conf.GetLogger())
	protocol := getProducer(ctx, conf.KafkaUrl, conf.ProtocolTopic, conf.GetLogger())
	concepts := getProducer(ctx, conf.KafkaUrl, conf.ConceptTopic, conf.GetLogger())
	characteristics := getProducer(ctx, conf.KafkaUrl, conf.CharacteristicTopic, conf.GetLogger())
	aspect := getProducer(ctx, conf.KafkaUrl, conf.AspectTopic, conf.GetLogger())
	aspectclass := getProducer(ctx, conf.KafkaUrl, conf.AspectClassTopic, conf.GetLogger())
	function := getProducer(ctx, conf.KafkaUrl, conf.FunctionTopic, conf.GetLogger())
	deviceclass := getProducer(ctx, conf.KafkaUrl, conf.DeviceClassTopic, conf.GetLogger())
	location := getProducer(ctx, conf.KafkaUrl, conf.LocationTopic, conf.GetLogger())
	graph := getProducer(ctx, conf.KafkaUrl, conf.GraphTopic, conf.GetLogger())
	thing := getProducer(ctx, conf.KafkaUrl, conf.ThingTopic, conf.GetLogger())
	return &Publisher{
		config:          conf,
		devicetypes:     devicetypes,
		devicegroups:    devicegroups,
		protocols:       protocol,
		devices:         devices,
		hubs:            hubs,
		concepts:        concepts,
		characteristics: characteristics,
		aspects:         aspect,
		aspectclasses:   aspectclass,
		functions:       function,
		deviceclasses:   deviceclass,
		locations:       location,
		graphs:          graph,
		things:          thing,
	}, nil
}

// writeCommands writes one message per command with a single WriteMessages call.
// Key and value of every message are the same as in the single publish methods of the resource.
func writeCommands[C any](logger *slog.Logger, writer *kafka.Writer, name string, cmds []C, id func(C) string) error {
	if len(cmds) == 0 {
		return nil
	}
	logger.Debug("publish commands", "resource", name, "count", len(cmds))
	messages := make([]kafka.Message, 0, len(cmds))
	now := time.Now()
	for _, cmd := range cmds {
		message, err := json.Marshal(cmd)
		if err != nil {
			debug.PrintStack()
			return err
		}
		messages = append(messages, kafka.Message{
			Key:   []byte(id(cmd)),
			Value: message,
			Time:  now,
		})
	}
	err := writer.WriteMessages(context.Background(), messages...)
	if err != nil {
		debug.PrintStack()
	}
	return err
}

func getProducer(ctx context.Context, broker string, topic string, logger *slog.Logger) (writer *kafka.Writer) {
	kafkaLogger := slog.NewLogLogger(logger.Handler(), slog.LevelDebug)
	kafkaLogger.SetPrefix("[KAFKA-PRODUCER] ")
	writer = &kafka.Writer{
		Addr:        kafka.TCP(broker),
		Topic:       topic,
		MaxAttempts: 10,
		Logger:      kafkaLogger,
		BatchSize:   1,
		Balancer:    &KeySeparationBalancer{SubBalancer: &kafka.Hash{}, Seperator: "/"},
		Compression: kafka.Snappy,
		// the audit log reads these messages: a write counts only after the brokers have acknowledged it
		RequiredAcks: kafka.RequireAll,
		// messages carry the previous state next to the current one, which doubles large graphs;
		// the kafka-go default of 1 MB would reject them, the topics accept about 10 MB
		BatchBytes: 10 << 20,
	}
	go func() {
		<-ctx.Done()
		err := writer.Close()
		if err != nil {
			logger.Error("ERROR: unable to close producer", "topic", topic, "error", err)
		}
	}()
	return writer
}

type KeySeparationBalancer struct {
	SubBalancer kafka.Balancer
	Seperator   string
}

func (this *KeySeparationBalancer) Balance(msg kafka.Message, partitions ...int) (partition int) {
	key := string(msg.Key)
	if this.Seperator != "" {
		keyParts := strings.Split(key, this.Seperator)
		key = keyParts[0]
	}
	msg.Key = []byte(key)
	return this.SubBalancer.Balance(msg, partitions...)
}

func InitTopic(bootstrapUrl string, topics ...string) (err error) {
	conn, err := kafka.Dial("tcp", bootstrapUrl)
	if err != nil {
		return err
	}
	defer conn.Close()

	controller, err := conn.Controller()
	if err != nil {
		return err
	}
	var controllerConn *kafka.Conn
	controllerConn, err = kafka.Dial("tcp", net.JoinHostPort(controller.Host, strconv.Itoa(controller.Port)))
	if err != nil {
		return err
	}
	defer controllerConn.Close()

	topicConfigs := []kafka.TopicConfig{}

	for _, topic := range topics {
		topicConfigs = append(topicConfigs, kafka.TopicConfig{
			Topic:             topic,
			NumPartitions:     1,
			ReplicationFactor: 1,
			ConfigEntries: []kafka.ConfigEntry{
				{
					ConfigName:  "retention.ms",
					ConfigValue: "2592000000", // 30d
				},
			},
		})
	}

	return controllerConn.CreateTopics(topicConfigs...)
}
