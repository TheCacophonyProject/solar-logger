package main

import (
	"fmt"

	"periph.io/x/conn/v3/i2c"
)

/*
	Limit battery current to 400mA
	i2cset -y 1 0x6b 0x02 0x0020 w

	Limit input current to 400mA
	i2cset -y 1 0x6b 0x06 0x0020 w

	Enable MPPT
	i2cset -y 1 0x6b 0x1a 0x21
*/

type BQ25756 struct {
	bus     i2c.Bus
	address uint16
}

func NewBQ25756(bus i2c.Bus) *BQ25756 {
	return &BQ25756{
		bus:     bus,
		address: 0x6B,
	}
}

func (bq *BQ25756) SetChargeLimit(chargeCurrent uint16) error {
	mAInBits := uint16(chargeCurrent / 50)
	mAInBits = mAInBits << 2
	err := bq.writeWord(0x02, mAInBits)
	if err != nil {
		return fmt.Errorf("failed to set charge limit: %w", err)
	}
	return err
}

func (bq *BQ25756) SetInputLimit(inputCurrent uint16) error {
	mAInBits := uint16(inputCurrent / 50)
	mAInBits = mAInBits << 2
	err := bq.writeWord(0x06, mAInBits)
	if err != nil {
		return fmt.Errorf("failed to set input limit: %w", err)
	}
	return err
}

func (bq *BQ25756) EnableMPPT() error {
	err := bq.SetBit(0x1A, 0, true)
	if err != nil {
		return fmt.Errorf("failed to enable MPPT: %w", err)
	}
	return err
}

func (bq *BQ25756) writeWord(reg byte, val uint16) error {
	bytes := []byte{byte(val >> 8), byte(val & 0xFF)}
	log.Println(bytes)
	return bq.write(reg, bytes)
}

func (bq *BQ25756) SetBit(reg byte, bit uint8, value bool) error {
	regVal, err := bq.readReg(reg)
	if err != nil {
		return err
	}
	if value {
		regVal |= 1 << bit
	} else {
		regVal &= ^(1 << bit)
	}
	return bq.writeReg(reg, regVal)
}

func (bq *BQ25756) readReg(reg byte) (byte, error) {
	bytes, err := bq.read(reg, 1)
	return bytes[0], err
}

func (bq *BQ25756) writeReg(reg, val byte) error {
	return bq.write(reg, []byte{val})
}

func (bq *BQ25756) write(reg byte, bytes []byte) error {
	txData := []byte{reg}
	txData = append(txData, bytes...)
	rxData := []byte{}
	err := bq.bus.Tx(bq.address, txData, rxData)
	if err != nil {
		return fmt.Errorf("BQ25756 i2c write error: %w", err)
	}
	return nil
}

func (bq *BQ25756) read(reg byte, len uint8) ([]byte, error) {
	rxData := make([]byte, len)
	err := bq.bus.Tx(bq.address, []byte{reg}, rxData)
	if err != nil {
		return nil, fmt.Errorf("BQ25756 i2c read error: %w", err)
	}
	return rxData, nil
}
