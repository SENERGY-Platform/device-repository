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

package configuration

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"reflect"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	struct_logger "github.com/SENERGY-Platform/go-service-base/struct-logger"
	"github.com/SENERGY-Platform/mgw-cloud-proxy/cert-manager/lib/client"
)

// OtelEndpointOff as otel_endpoint switches tracing off, e.g. on a gateway without a collector
const OtelEndpointOff = "off"

type Config struct {
	ServerPort                             string `json:"server_port"`
	EnableSwaggerUi                        bool   `json:"enable_swagger_ui"`
	KafkaUrl                               string `json:"kafka_url"`
	DeviceTopic                            string `json:"device_topic"`
	DeviceTypeTopic                        string `json:"device_type_topic"`
	DeviceGroupTopic                       string `json:"device_group_topic"`
	HubTopic                               string `json:"hub_topic"`
	ProtocolTopic                          string `json:"protocol_topic"`
	ConceptTopic                           string `json:"concept_topic"`
	CharacteristicTopic                    string `json:"characteristic_topic"`
	AspectTopic                            string `json:"aspect_topic"`
	AspectClassTopic                       string `json:"aspect_class_topic"`
	FunctionTopic                          string `json:"function_topic"`
	DeviceClassTopic                       string `json:"device_class_topic"`
	LocationTopic                          string `json:"location_topic"`
	GraphTopic                             string `json:"graph_topic"`
	ThingTopic                             string `json:"thing_topic"`
	PermissionsV2Url                       string `json:"permissions_v2_url"`
	OtelEndpoint                           string `json:"otel_endpoint"` //OTLP gRPC collector for traces; empty: default of gin-middleware/otelx; OtelEndpointOff: no tracing
	MongoUrl                               string `json:"mongo_url"`     //full connection string with scheme; credentials belong in MongoUser/MongoPassword
	MongoUser                              string `json:"mongo_user"`    //empty: no authentication
	MongoPassword                          string `json:"mongo_password" config:"secret"`
	MongoAuthSource                        string `json:"mongo_auth_source"`
	MongoDatabase                          string `json:"mongo_database"`
	MongoRightsCollection                  string `json:"mongo_rights_collection"`
	MongoDeviceCollection                  string `json:"mongo_device_collection"`
	MongoDeviceTypeCollection              string `json:"mongo_device_type_collection"`
	MongoDeviceGroupCollection             string `json:"mongo_device_group_collection"`
	MongoProtocolCollection                string `json:"mongo_protocol_collection"`
	MongoHubCollection                     string `json:"mongo_hub_collection"`
	MongoAspectCollection                  string `json:"mongo_aspect_collection"`
	MongoAspectClassCollection             string `json:"mongo_aspect_class_collection"`
	MongoCharacteristicCollection          string `json:"mongo_characteristic_collection"`
	MongoConceptCollection                 string `json:"mongo_concept_collection"`
	MongoDeviceClassCollection             string `json:"mongo_device_class_collection"`
	MongoFunctionCollection                string `json:"mongo_function_collection"`
	MongoLocationCollection                string `json:"mongo_location_collection"`
	MongoDefaultDeviceAttributesCollection string `json:"mongo_default_device_attributes_collection"`
	MongoLastUpdateTimestampsCollection    string `json:"mongo_last_update_timestamps_collection"`
	MongoMigrationStateCollection          string `json:"mongo_migration_state_collection"`
	MongoMigrationLockCollection           string `json:"mongo_migration_lock_collection"`
	MongoGraphCollection                   string `json:"mongo_graph_collection"`
	MongoThingCollection                   string `json:"mongo_thing_collection"`
	Debug                                  bool   `json:"debug"`
	HttpClientTimeout                      string `json:"http_client_timeout"`

	DeviceServiceGroupSelectionAllowNotFound     bool `json:"device_service_group_selection_allow_not_found"`
	AllowNoneLeafAspectNodesInDeviceTypesDefault bool `json:"allow_none_leaf_aspect_nodes_in_device_types_default"`
	//structures with the placeholder "*" as sub content variable name; other platform components read it as a literal field name
	AllowStructureWildcardInDeviceTypesDefault bool `json:"allow_structure_wildcard_in_device_types_default"`
	AspectClassIdRequired                      bool `json:"aspect_class_id_required"`

	InitialGroupRights       map[string]map[string]string `json:"initial_group_rights"`
	RunStartupMigrations     bool                         `json:"run_startup_migrations"`
	SkipDeviceGroupMigration bool                         `json:"skip_device_group_migration"`
	InitPermissionsTopics    bool                         `json:"init_permissions_topics"`

	LocalIdUniqueForOwner               bool `json:"local_id_unique_for_owner"`
	SkipDeviceGroupGenerationFromDevice bool `json:"skip_device_group_generation_from_device"`

	PreventEmptyCriteriaListsAllBehavior bool `json:"prevent_empty_criteria_lists_all_behavior"`

	SyncInterval     string `json:"sync_interval"`
	SyncLockDuration string `json:"sync_lock_duration"`

	//MigrationLockTimeout bounds how long an instance waits for the instance that currently
	//runs the startup migrations. Exceeding it fails the start, so that kubernetes retries.
	MigrationLockTimeout string `json:"migration_lock_timeout"`

	DisableStrictValidationForTesting bool `json:"disable_strict_validation_for_testing"` //only for tests; disables validations and id generations

	StructLoggerLogLevel   string `json:"struct_logger_log_level"`
	StructLoggerLogHandler string `json:"struct_logger_log_handler"`

	ApiDocsProviderBaseUrl string `json:"api_docs_provider_base_url"`

	InitTopics bool `json:"init_topics"`

	LogLevel string       `json:"log_level"`
	logger   *slog.Logger `json:"-"`

	EnablePermResourceSyncOnStartup bool `json:"enable_perm_resource_sync_on_startup"`

	AsMgwMirror                 bool   `json:"as_mgw_mirror"`
	MgwMirrorUserId             string `json:"mgw_mirror_user_id"`   //may be set by using MgwMirrorUserId
	MgwCertManagerUrl           string `json:"mgw_cert_manager_url"` //used to get MgwMirrorUserId if not set
	MgwMirrorSourceUrl          string `json:"mgw_mirror_source_url"`
	MgwMirrorUpdateInterval     string `json:"mgw_mirror_update_interval"`
	MgwMirrorMissPullTimeout    string `json:"mgw_mirror_miss_pull_timeout"`     //max wait for the pull a 404 on a mirror GET triggers, defaults to 10s
	MgwMirrorMissPullBackoff    string `json:"mgw_mirror_miss_pull_backoff"`     //wait before the same GET may pull again after its pull found nothing, defaults to 10s
	MgwMirrorMissPullMaxBackoff string `json:"mgw_mirror_miss_pull_max_backoff"` //the backoff doubles per miss up to this value, defaults to 5m
	MgwMirrorHealthMaxAge       string `json:"mgw_mirror_health_max_age"`        //a collection not synced for longer makes /health fail, defaults to 30m but at least 3 update intervals
}

// loads config from json in location and used environment variables (e.g ZookeeperUrl --> ZOOKEEPER_URL)
func Load(location string) (config Config, err error) {
	file, err := os.Open(location)
	if err != nil {
		log.Println("error on config load: ", err)
		return config, err
	}
	config = Config{
		MongoUrl:        "mongodb://localhost:27017",
		MongoAuthSource: "admin",
		MongoDatabase:   "device_repository",
	}
	decoder := json.NewDecoder(file)
	err = decoder.Decode(&config)
	if err != nil {
		log.Println("invalid config json: ", err)
		return config, err
	}
	handleEnvironmentVars(&config)
	setDefaultHttpClient(config)
	config.GetLogger()

	if config.MgwCertManagerUrl != "" && config.MgwCertManagerUrl != "-" {
		_, err = config.GetMgwMirrorUserId()
		if err != nil {
			return config, err
		}
	}

	return config, nil
}

func isSecret(field reflect.StructField) bool {
	return strings.Contains(field.Tag.Get("config"), "secret")
}

// plainConfig has none of Config's methods, so formatting it does not recurse.
type plainConfig Config

// masked returns a copy in which every non-empty field tagged config:"secret" is replaced.
func (this Config) masked() plainConfig {
	v := reflect.ValueOf(&this).Elem()
	for i := 0; i < v.NumField(); i++ {
		if isSecret(v.Type().Field(i)) && v.Field(i).Kind() == reflect.String && v.Field(i).String() != "" {
			v.Field(i).SetString("***")
		}
	}
	return plainConfig(this)
}

func (this Config) MarshalJSON() ([]byte, error) {
	return json.Marshal(this.masked())
}

func (this Config) String() string {
	return fmt.Sprintf("%+v", this.masked())
}

func (this Config) GoString() string {
	return fmt.Sprintf("%#v", this.masked())
}

var camel = regexp.MustCompile("(^[^A-Z]*|[A-Z]*)([A-Z][^A-Z]+|$)")

func fieldNameToEnvName(s string) string {
	var a []string
	for _, sub := range camel.FindAllStringSubmatch(s, -1) {
		if sub[1] != "" {
			a = append(a, sub[1])
		}
		if sub[2] != "" {
			a = append(a, sub[2])
		}
	}
	return strings.ToUpper(strings.Join(a, "_"))
}

// preparations for docker
func handleEnvironmentVars(config *Config) {
	configValue := reflect.Indirect(reflect.ValueOf(config))
	configType := configValue.Type()
	for index := 0; index < configType.NumField(); index++ {
		fieldName := configType.Field(index).Name
		envName := fieldNameToEnvName(fieldName)
		envValue := os.Getenv(envName)
		if envValue != "" {
			if isSecret(configType.Field(index)) {
				fmt.Println("use environment variable: ", envName, " = ", "***")
			} else {
				fmt.Println("use environment variable: ", envName, " = ", envValue)
			}
			if configValue.FieldByName(fieldName).Kind() == reflect.Int64 {
				i, _ := strconv.ParseInt(envValue, 10, 64)
				configValue.FieldByName(fieldName).SetInt(i)
			}
			if configValue.FieldByName(fieldName).Kind() == reflect.String {
				configValue.FieldByName(fieldName).SetString(envValue)
			}
			if configValue.FieldByName(fieldName).Kind() == reflect.Bool {
				b, _ := strconv.ParseBool(envValue)
				configValue.FieldByName(fieldName).SetBool(b)
			}
			if configValue.FieldByName(fieldName).Kind() == reflect.Float64 {
				f, _ := strconv.ParseFloat(envValue, 64)
				configValue.FieldByName(fieldName).SetFloat(f)
			}
			if configValue.FieldByName(fieldName).Kind() == reflect.Slice {
				val := []string{}
				for _, element := range strings.Split(envValue, ",") {
					val = append(val, strings.TrimSpace(element))
				}
				configValue.FieldByName(fieldName).Set(reflect.ValueOf(val))
			}
			if configValue.FieldByName(fieldName).Kind() == reflect.Map {
				value := map[string]string{}
				for _, element := range strings.Split(envValue, ",") {
					keyVal := strings.Split(element, ":")
					key := strings.TrimSpace(keyVal[0])
					val := strings.TrimSpace(keyVal[1])
					value[key] = val
				}
				configValue.FieldByName(fieldName).Set(reflect.ValueOf(value))
			}
		}
	}
}

func setDefaultHttpClient(config Config) {
	var err error
	http.DefaultClient.Timeout, err = time.ParseDuration(config.HttpClientTimeout)
	if err != nil {
		log.Println("WARNING: invalid http timeout --> no timeouts\n", err)
	}
}

func (this *Config) RestLogger() {
	this.logger = nil
	this.GetLogger()
}

func (this *Config) GetLogger() *slog.Logger {
	if this.logger == nil {
		if this.Debug {
			this.LogLevel = "debug"
		}
		info, ok := debug.ReadBuildInfo()
		project := ""
		org := ""
		if ok {
			if parts := strings.Split(info.Main.Path, "/"); len(parts) > 2 {
				project = strings.Join(parts[2:], "/")
				org = strings.Join(parts[:2], "/")
			}
		}
		this.logger = struct_logger.New(
			struct_logger.Config{
				Handler:    struct_logger.JsonHandlerSelector,
				Level:      this.LogLevel,
				TimeFormat: time.RFC3339Nano,
				TimeUtc:    true,
				AddMeta:    true,
			},
			os.Stdout,
			org,
			project,
		)
		slog.SetDefault(this.logger)
		slog.SetLogLoggerLevel(slog.LevelInfo)
	}
	return this.logger
}

func (this *Config) GetMgwMirrorUserId() (string, error) {
	if this.MgwMirrorUserId != "" && this.MgwMirrorUserId != "-" {
		return this.MgwMirrorUserId, nil
	}
	if this.MgwCertManagerUrl == "" || this.MgwCertManagerUrl == "-" {
		return "", fmt.Errorf("mgw_cert_manager_url not set")
	}
	network, err := client.New(http.DefaultClient, this.MgwCertManagerUrl).NetworkInfo(context.Background(), false, "")
	if err != nil {
		return "", fmt.Errorf("error while getting network info: %w", err)
	}
	this.MgwMirrorUserId = network.UserID
	return this.MgwMirrorUserId, nil
}
