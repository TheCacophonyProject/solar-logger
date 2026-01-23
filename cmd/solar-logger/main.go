package main

import (
	"fmt"
	"os"
	"time"

	"github.com/TheCacophonyProject/go-utils/logging"
	"github.com/TheCacophonyProject/solar-logger/bq25798"
	"github.com/TheCacophonyProject/solar-logger/bq76920"
	arg "github.com/alexflint/go-arg"
	"periph.io/x/conn/v3/i2c/i2creg"
	"periph.io/x/host/v3"
)

type Args struct {
	LogFolder   string `arg:"--log-folder" help:"Folder to write the logs to"`
	Balance     bool   `arg:"--balance" help:"Balance cells"`
	MPPT        bool   `arg:"--mppt" help:"Enable MPPT"`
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

	if args.Balance {
		// Run balancing routine
		log.Println("Initializing BQ76920")
		bq76920, err := bq76920.New(bus1, log, 0x08, true, 3)
		if err != nil {
			return err
		}
		log.Println("Running balance routine")
		err = bq76920.RunBalanceRoutine()
		if err != nil {
			return err
		}
	}

	if args.MPPT {
		log.Println("Initializing BQ25798")
		bq25798 := bq25798.New(bus1, log)
		log.Println("Enable MPPT")
		bq25798.EnableMPPT()
		time.Sleep(time.Second)
		log.Println("Setting VOC rate to 30s")
		bq25798.SetVOCRateTo30s()

		// Running loop to enable the MPPT and retry source power.
		if err := bq25798.MPPTLoop(); err != nil {
			return err
		}
	}

	if args.PowerLogger {
		return logger(args, bus1)
	}

	return nil
}
