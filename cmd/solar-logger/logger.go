package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"periph.io/x/conn/v3/i2c"
	"periph.io/x/conn/v3/physic"
	"periph.io/x/devices/v3/ina219"
)

func logger(cfg *Config, bus1 i2c.Bus) error {
	type ina219Sensor struct {
		*ina219.Dev
		name           string
		currentFlipped bool
		totalV         float64
		totalA         float64
		totalP         float64
	}

	// Create INA219 sensors from config
	ina219Sensors := make([]*ina219Sensor, len(cfg.Sensors))
	for i, sc := range cfg.Sensors {
		dev, err := ina219.New(bus1, sc.inaOpts())
		if err != nil {
			return fmt.Errorf("INA219 init failed on address %X: %v", sc.Address, err)
		}
		ina219Sensors[i] = &ina219Sensor{
			Dev:            dev,
			name:           sc.Name,
			currentFlipped: sc.CurrentFlipped,
		}
	}

	samplePeriod := time.Duration(cfg.SamplePeriod)
	loggingPeriod := time.Duration(cfg.LoggingPeriod)

	// Create CSV log file
	sensorNames := make([]string, len(ina219Sensors))
	for i, s := range ina219Sensors {
		sensorNames[i] = s.name
	}
	writer, closer, err := makeLogWriter(cfg.OutputFolder, time.Now(), sensorNames)
	if err != nil {
		return err
	}
	defer closer()

	// Calculate number of samples per logging period
	samplesPerLoggingPeriod := int(loggingPeriod / samplePeriod)
	log.Infof("Logging average of %d measurements every %s", samplesPerLoggingPeriod, loggingPeriod)

	logTime := time.Now()

	for {
		// Take the samples
		sampleTime := logTime
		for i := range samplesPerLoggingPeriod {

			// Read sensors.
			for _, sensor := range ina219Sensors {
				measurement, err := sensor.Sense()
				if err != nil {
					log.Errorf("Sense error for %s: %v", sensor.name, err)
					continue
				}
				volt := float64(measurement.Voltage) / float64(physic.Volt)
				current := float64(measurement.Current) / float64(physic.Volt)
				if sensor.currentFlipped {
					current = -current
				}
				sensor.totalV += volt
				sensor.totalA += current
				sensor.totalP += volt * current
			}

			// Wait until next sample time, unless it was the last one.
			if i != samplesPerLoggingPeriod-1 {
				sampleTime = sleepWait(sampleTime, samplePeriod)
			}
		}

		// Calculate average and add to record
		now := time.Now()
		record := []string{
			now.Format("2006-01-02 15:04:05"),
		}
		logOut := []string{
			now.Format("2006-01-02 15:04:05"),
		}
		for _, sensor := range ina219Sensors {
			avgV := sensor.totalV / float64(samplesPerLoggingPeriod)
			avgA := sensor.totalA / float64(samplesPerLoggingPeriod)
			avgP := sensor.totalP / float64(samplesPerLoggingPeriod)
			sensor.totalV = 0
			sensor.totalA = 0
			sensor.totalP = 0

			entry := []string{
				fmt.Sprintf("%.3f", avgV),
				fmt.Sprintf("%.3f", avgA),
				fmt.Sprintf("%.3f", avgP),
			}
			logOut = append(logOut, fmt.Sprintf("%s: %6sV, %6sA, %6sW", sensor.name, entry[0], entry[1], entry[2]))
			record = append(record, entry...)
		}
		writer.Write(record)
		writer.Flush()
		log.Info(strings.Join(logOut, ", "))

		// Wait the correct amount of time before logging again
		logTime = sleepWait(logTime, loggingPeriod)
	}

}

func makeLogWriter(folder string, dateTime time.Time, sensorNames []string) (*csv.Writer, func() error, error) {
	// Make sure the log folder exists.
	if err := os.MkdirAll(folder, 0755); err != nil {
		return nil, nil, fmt.Errorf("error creating log folder: %w", err)
	}
	// Generate the log file and writer.
	fileName := dateTime.Format("2006-01-02") + ".csv"
	logFile := filepath.Join(folder, fileName)
	f, err := os.OpenFile(logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return nil, nil, fmt.Errorf("open CSV file: %w", err)
	}
	writer := csv.NewWriter(f)

	// Write header row only when creating a new file.
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, nil, fmt.Errorf("stat CSV file: %w", err)
	}
	if info.Size() == 0 {
		header := []string{"timestamp"}
		for _, name := range sensorNames {
			header = append(header, name+"_voltage_V", name+"_current_A", name+"_power_W")
		}
		if err := writer.Write(header); err != nil {
			_ = f.Close()
			return nil, nil, fmt.Errorf("write CSV header: %w", err)
		}
		writer.Flush()
	}

	// Create a closer function, this should be called once the logging to this file is done.
	closer := func() error {
		writer.Flush()
		// Check for any writer errors.
		if err := writer.Error(); err != nil {
			_ = f.Close() // try to close the file but ignore the error as we are returning the write error.
			return err
		}
		if err := f.Sync(); err != nil {
			_ = f.Close() // try to close the file but ignore the error as we are returning the sync error.
			return err
		}
		return f.Close()
	}

	return writer, closer, nil
}

// sleepWait will sleep
func sleepWait(from time.Time, period time.Duration) time.Time {
	target := from.Add(period)
	sleepDuration := time.Until(target)
	if sleepDuration < 0 {
		log.Println("Failed to take measurement in time")
	}
	time.Sleep(sleepDuration)
	return target
}
