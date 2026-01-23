package i2chelper

import (
	"fmt"

	"github.com/TheCacophonyProject/go-utils/logging"
	"periph.io/x/conn/v3/i2c"
)

type I2CHelper struct {
	Bus     i2c.Bus
	address uint16
	log     *logging.Logger
}

func New(bus i2c.Bus, address uint16, log *logging.Logger) *I2CHelper {
	return &I2CHelper{
		Bus:     bus,
		address: address,
		log:     log,
	}
}

func (i *I2CHelper) WriteWord(reg byte, val uint16) error {
	bytes := []byte{byte(val >> 8), byte(val & 0xFF)}
	return i.Write(reg, bytes)
}

// SetBit will set a single bit (0-7) in a register to 1 or 0.
// The register is first read so the bit can be set without overwriting other bits.
func (i *I2CHelper) SetBit(reg byte, bit uint8, value bool) error {
	if bit > 7 {
		return fmt.Errorf("bit must be less than 8")
	}
	regVal, err := i.ReadReg(reg)
	if err != nil {
		return err
	}
	if value {
		regVal |= 1 << bit
	} else {
		regVal &= ^(1 << bit)
	}
	return i.WriteReg(reg, regVal)
}

func (i *I2CHelper) GetBit(reg byte, bit uint8) (bool, error) {
	regVal, err := i.ReadReg(reg)
	if err != nil {
		return false, err
	}
	return (regVal & (1 << bit)) != 0, nil
}

func (i *I2CHelper) SetBits(reg byte, val uint8, offset uint8, len uint8) error {
	// Get len amount of 1s to use for the mask.
	ones := (1 << len) - 1
	// Offset the mask to the correct position
	mask := ones << offset
	// Get the current register value
	regVal, err := i.ReadReg(reg)
	if err != nil {
		return err
	}
	// Clear the values that will be written to.
	regVal &= ^byte(mask)
	// Combine the current value with the new values, offsetting them to the correct position.
	regVal |= (val << offset) & byte(mask)
	// Write resulting register.
	return i.WriteReg(reg, regVal)
}

func (i *I2CHelper) ReadReg(reg byte) (byte, error) {
	bytes, err := i.Read(reg, 1)
	return bytes[0], err
}

func (i *I2CHelper) WriteReg(reg, val byte) error {
	return i.Write(reg, []byte{val})
}

func (i *I2CHelper) Tx(txData, rxData []byte) error {
	return i.Bus.Tx(i.address, txData, rxData)
}

func (i *I2CHelper) Write(reg byte, bytes []byte) error {
	txData := []byte{reg}
	txData = append(txData, bytes...)
	rxData := []byte{}
	err := i.Tx(txData, rxData)
	if err != nil {
		return fmt.Errorf("BQ25756 i2c write error: %w", err)
	}
	return nil
}

func (i *I2CHelper) Read(reg byte, len uint8) ([]byte, error) {
	rxData := make([]byte, len)
	err := i.Bus.Tx(i.address, []byte{reg}, rxData)
	if err != nil {
		return nil, fmt.Errorf("BQ25756 i2c read error: %w", err)
	}
	return rxData, nil
}
