package config

import (
	"encoding/json"
	"log"
)

type ModelMappingConfig struct {
	OneToOne   map[string]string   `json:"one_to_one"`
	OneToMany   map[string][]string `json:"one_to_many"`
}

func GetModelMapping() *ModelMappingConfig {
	var mappingConfig ModelMappingConfig
	err := json.Unmarshal([]byte(ModelMapping), &mappingConfig)
	if err != nil {
		log.Printf("failed to unmarshal model mapping: %s", err.Error())
		return nil
	}
	return &mappingConfig
}

func GetGlobalModelMapping() map[string]string {
	mappingConfig := GetModelMapping()
	if mappingConfig == nil {
		return nil
	}
	return mappingConfig.OneToOne
}

func GetModelAliasMapping() map[string][]string {
	mappingConfig := GetModelMapping()
	if mappingConfig == nil {
		return nil
	}
	return mappingConfig.OneToMany
}