package main

import (
	"fmt"
	"os"

	"github.com/TheCacophonyProject/go-utils/logging"
	arg "github.com/alexflint/go-arg"
	"periph.io/x/conn/v3/i2c/i2creg"
	"periph.io/x/host/v3"
)

type Args struct {
	Config      string `arg:"--config" help:"Path to config file" default:"/etc/solar-logger/config.yaml"`
	PowerLogger bool   `arg:"--power-logger" help:"Enable power logger"`
	logging.LogArgs
}

var version = "<not set>"
var log = logging.NewLogger("info")

func (Args) Version() string {
	return version
}

func procArgs() Args {
	var args Args
	_ = arg.MustParse(&args)
	return args
}

func main() {
	if err := runMain(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

func runMain() error {
	args := procArgs()
	log = logging.NewLogger(args.LogLevel)
	log.Printf("Running version: %s", version)

	cfg, err := loadConfig(args.Config)
	if err != nil {
		return err
	}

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
		return logger(cfg, bus1)
	}

	return nil
}
