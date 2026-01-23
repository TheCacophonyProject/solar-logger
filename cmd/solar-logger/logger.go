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

func logger(args Args, bus1 i2c.Bus) error {

	// Create INA219 configuration options
	cfgOptsBattery := &ina219.Opts{
		Address:       0x40,
		SenseResistor: 100 * physic.MilliOhm,
		MaxCurrent:    3200 * physic.MilliAmpere,
	}

	cfgOptsIn := &ina219.Opts{
		Address:       0x44,
		SenseResistor: 100 * physic.MilliOhm,
		MaxCurrent:    3200 * physic.MilliAmpere,
	}

	cfgOptsOut := &ina219.Opts{
		Address:       0x41,
		SenseResistor: 100 * physic.MilliOhm,
		MaxCurrent:    3200 * physic.MilliAmpere,
	}
	sensorsOps := []*ina219.Opts{cfgOptsBattery, cfgOptsIn, cfgOptsOut}

	// Create INA219 sensors
	sensors := make([]*ina219.Dev, len(sensorsOps))
	for i, opts := range sensorsOps {
		dev, err := ina219.New(bus1, opts)
		if err != nil {
			return fmt.Errorf("INA219 init failed on address %X: %v", opts.Address, err)
		}
		sensors[i] = dev
	}

	type ina219Sensor struct {
		*ina219.Dev
		name           string
		currentFlipped bool
		totalV         float64
		totalA         float64
		totalP         float64
	}

	// Create INA219 sensors
	ina219Sensors := []*ina219Sensor{
		{Dev: sensors[0], name: "Battery"},
		{Dev: sensors[1], name: "In", currentFlipped: true},
		{Dev: sensors[2], name: "Out"},
	}

	// Create CSV log file
	writer, closer, err := makeLogWriter(args.LogFolder, time.Now())
	if err != nil {
		return err
	}
	defer closer()

	// // Write header if empty
	// info, _ := f.Stat()
	// if info.Size() == 0 {
	// 	csvLine := make([]string, len(ina219Sensors)*3+1)
	// 	csvLine[0] = "timestamp"
	// 	for i, sensor := range ina219Sensors {
	// 		csvLine[3*i+1] = sensor.name + "_voltage_V"
	// 		csvLine[3*i+2] = sensor.name + "_current_A"
	// 		csvLine[3*i+3] = sensor.name + "_power_W"
	// 	}
	// 	writer.Write(csvLine)
	// }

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

func makeLogWriter(folder string, dateTime time.Time) (*csv.Writer, func() error, error) {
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
