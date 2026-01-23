package bq25798

import (
	"time"

	"github.com/TheCacophonyProject/go-utils/logging"
	"github.com/TheCacophonyProject/solar-logger/i2chelper"
	"periph.io/x/conn/v3/i2c"
)

type BQ25798 struct {
	i2c i2chelper.I2CHelper
	log *logging.Logger
}

// TODO:
/*
	Make recovery from low light faster than 7 minutes 9.3.4.2 Poor Source Qualification
	~Enable MPPT. REG: 0x15~
	~Set VOC Rate to 30s. REG: 0x15~
	~Force source retry. REG: 0x0F~

	Disable watchdog.

	Read input voltage.
	Read input current.
	Read battery voltage.
	Read battery current.

	Set charge current limit. REG 0x03
	Set input current limit. REG 0x06
	Set input voltage limit. REG 0x05

*/

func New(bus i2c.Bus, log *logging.Logger) *BQ25798 {
	return &BQ25798{
		i2c: *i2chelper.New(bus, 0x6B, log),
		log: log,
	}
}

func (bq *BQ25798) MPPTLoop() error {
	for {
		bq.log.Println("Force source retry")
		bq.ForceSourceRetry()

		// Set MPPT to true if it is not already.
		if err := bq.updateMPPT(true); err != nil {
			return err
		}

		time.Sleep(10 * time.Second)
	}
}

// updateMPPT will set MPPT to be enabled or not. Logging if it changed from what it was already.
func (bq *BQ25798) updateMPPT(enable bool) error {
	mpptEnabled, err := bq.i2c.GetBit(0x15, 0)
	if err != nil {
		return err
	}
	if mpptEnabled != enable {
		bq.log.Printf("Setting MPPT to %v", enable)
		err = bq.i2c.SetBit(0x15, 0, enable)
		if err != nil {
			return err
		}
	}
	return nil
}

func (bq *BQ25798) EnableMPPT() error {
	// 9.5.1.18 REG15_MPPT_Control Register
	return bq.i2c.SetBit(0x15, 0, true)
}

func (bq *BQ25798) SetVOCRateTo30s() error {
	// 9.5.1.18 REG15_MPPT_Control Register
	// Set bit 1 and 2 to 0x0.
	return bq.i2c.SetBits(0x15, 0x0, 1, 2)
}

func (bq *BQ25798) ForceSourceRetry() error {
	// From 9.3.4.2 Poor Source Qualification:
	// the host may set EN_HIZ = 0 to force an immediate retry of the poor source qualification.
	return bq.i2c.SetBit(0x0F, 2, false)
}
