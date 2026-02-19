package main

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
	"periph.io/x/conn/v3/physic"
	"periph.io/x/devices/v3/ina219"
)

// duration is a time.Duration that unmarshals from a YAML string like "100ms" or "10s".
type duration time.Duration

func (d *duration) UnmarshalYAML(value *yaml.Node) error {
	dur, err := time.ParseDuration(value.Value)
	if err != nil {
		return fmt.Errorf("invalid duration %q: %w", value.Value, err)
	}
	*d = duration(dur)
	return nil
}

type SensorConfig struct {
	Name              string `yaml:"name"`
	Address           int    `yaml:"address"`
	SenseResistorMOhm int    `yaml:"sense_resistor_mohm"`
	MaxCurrentMA      int    `yaml:"max_current_ma"`
	CurrentFlipped    bool   `yaml:"current_flipped"`
}

func (s SensorConfig) inaOpts() *ina219.Opts {
	return &ina219.Opts{
		Address:       s.Address,
		SenseResistor: physic.ElectricResistance(s.SenseResistorMOhm) * physic.MilliOhm,
		MaxCurrent:    physic.ElectricCurrent(s.MaxCurrentMA) * physic.MilliAmpere,
	}
}

type Config struct {
	OutputFolder  string         `yaml:"output_folder"`
	SamplePeriod  duration       `yaml:"sample_period"`
	LoggingPeriod duration       `yaml:"logging_period"`
	Sensors       []SensorConfig `yaml:"sensors"`
}

var defaultConfig = Config{
	OutputFolder:  "/var/lib/solar-logger",
	SamplePeriod:  duration(100 * time.Millisecond),
	LoggingPeriod: duration(10 * time.Second),
	Sensors: []SensorConfig{
		{Name: "Battery", Address: 0x40, SenseResistorMOhm: 100, MaxCurrentMA: 3200},
		{Name: "In", Address: 0x44, SenseResistorMOhm: 100, MaxCurrentMA: 3200, CurrentFlipped: true},
		{Name: "Out", Address: 0x41, SenseResistorMOhm: 100, MaxCurrentMA: 3200, CurrentFlipped: true},
	},
}

func loadConfig(path string) (*Config, error) {
	config := defaultConfig
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			log.Printf("No config file at %s, using defaults", path)
			return &config, nil
		}
		return nil, fmt.Errorf("reading config file: %w", err)
	}
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("parsing config file: %w", err)
	}
	return &config, nil
}
