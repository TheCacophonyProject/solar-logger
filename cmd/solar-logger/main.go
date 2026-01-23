package main

import (
	"fmt"
	"os"
	"time"

	"github.com/TheCacophonyProject/go-utils/logging"
	arg "github.com/alexflint/go-arg"
	"periph.io/x/conn/v3/i2c/i2creg"
	"periph.io/x/host/v3"
)

type Args struct {
	LogFolder   string `arg:"--log-folder" help:"Folder to write the logs to"`
	PowerLogger bool   `arg:"--power-logger" help:"Enable power logger"`
	logging.LogArgs
}

var defaultArgs = Args{
	LogFolder: "/var/lib/solar-logger",
}

var version = "<not set>"
var log = logging.NewLogger("info")

func (Args) Version() string {
	return version
}

func procArgs() Args {
	args := defaultArgs
	_ = arg.MustParse(&args)
	return args
}

func main() {
	if err := runMain(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

const (
	samplePeriod  = 100 * time.Millisecond // Period that the INA219 is sampled
	loggingPeriod = 10 * time.Second       // Period that the data is logged
)

func runMain() error {
	args := procArgs()
	log = logging.NewLogger(args.LogLevel)
	log.Printf("Running version: %s", version)

	// Initialize periph.io for the I2C bus
	if _, err := host.Init(); err != nil {
		log.Fatal(err)
	}

	// Open I2C bus
	bus1, err := i2creg.Open("/dev/i2c-1")
	if err != nil {
		return fmt.Errorf("failed to open I2C bus: %v", err)
	}
	defer bus1.Close()

	if args.PowerLogger {
		return logger(args, bus1)
	}

	return nil
}
