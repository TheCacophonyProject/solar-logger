package bq76920

import (
	"fmt"
	"math"
	"time"

	"github.com/TheCacophonyProject/go-utils/logging"
	"github.com/TheCacophonyProject/solar-logger/i2chelper"
	"periph.io/x/conn/v3/i2c"
)

type BQ76920 struct {
	bus           *i2chelper.I2CHelper
	log           *logging.Logger
	crc           bool
	cellCount     int
	adcGain       float32
	adcOffset     float32
	cellToBalance int
}

// Make a new BQ76920
// Check section 5 of the datasheet to check what address it has and if it has CRC.5.
func New(bus i2c.Bus, log *logging.Logger, address uint16, crc bool, cellCount int) (*BQ76920, error) {
	if cellCount < 3 || cellCount > 5 {
		fmt.Println("Cell count should be between 3 and 5")
	}
	bq := &BQ76920{
		bus: i2chelper.New(
			bus,
			address,
			log,
		),
		crc:           crc,
		log:           log,
		cellCount:     cellCount,
		cellToBalance: -1,
	}
	err := bq.getGainAndOffset()
	if err != nil {
		return nil, err
	}
	return bq, nil
}

func (bq *BQ76920) RunBalanceRoutine() error {
	err := bq.CheckCellCount()
	if err != nil {
		return err
	}
	bq.GetStatus()
	for {
		err := bq.BalanceUpdate()
		if err != nil {
			return err
		}
		time.Sleep(5 * time.Second)
	}
}

// TODO
/*
	~Read cell voltage.~
	~Check voltages against cell count. Making sure that they use the correct cells, section 9.1.8 of datasheet.~
	~Get array of cell voltages.~
	~Set cell to be balanced.~
	~Stop balancing.~
	~Balance cells if need be.~
	Add OV cell protection. (OV_TRIP)
	Add UV cell protection. (UV_TRIP)
*/

func (bq *BQ76920) GetCellCount() int {
	return bq.cellCount
}

// CheckCellCount will see if the cell count it correct (a cell is determined by the voltage being above 1V)
// Also check that the cells are connected as described in section 9.1.8 of the datasheet.
func (bq *BQ76920) CheckCellCount() error {
	allCellVoltages, err := bq.getAllCellVoltages()
	if err != nil {
		return err
	}

	cellPresent := make([]bool, len(allCellVoltages))
	for cell := range allCellVoltages {
		if allCellVoltages[cell] > 1.0 {
			cellPresent[cell] = true
		}
	}

	var expectedCellPresent []bool

	switch bq.cellCount {
	case 3:
		expectedCellPresent = []bool{true, true, false, false, true}
	case 4:
		expectedCellPresent = []bool{true, true, true, false, true}
	case 5:
		expectedCellPresent = []bool{true, true, true, true, true}
	default:
		return fmt.Errorf("invalid cell count: %d", bq.cellCount)
	}

	for cell := range expectedCellPresent {
		if expectedCellPresent[cell] != cellPresent[cell] {
			if cellPresent[cell] {
				return fmt.Errorf("a cell was found at cell %d, but it should not have been", cell+1)
			} else {
				return fmt.Errorf("a cell was not found at cell %d, but it should have been", cell+1)
			}
		}
	}

	return nil
}

func (bq *BQ76920) BalanceUpdate() error {
	// Get cell voltages.
	cells, err := bq.GetCellVoltages()
	if err != nil {
		bq.log.Error("Error getting cell voltages. Will stop cell balancing", err)
		cellErr := bq.StopCellBalancing()
		if cellErr != nil {
			bq.log.Error("Error stopping cell balancing", cellErr)
		}
		return err
	}
	bq.log.Debug("Cells", cells)

	// Get the max cell voltage and the min cell voltage.
	maxVoltageCell := Cell{
		id: 0,
		v:  0,
	}
	minVoltage := Cell{
		id: 0,
		v:  math.MaxFloat32,
	}
	for _, cell := range cells {
		if cell.v > maxVoltageCell.v {
			maxVoltageCell = cell
		}
		if cell.v < minVoltage.v {
			minVoltage = cell
		}
	}
	bq.log.Debug("Max voltage cell", maxVoltageCell)
	bq.log.Debug("Min voltage cell", minVoltage)

	// Get the difference between the max voltage cell and the min voltage cell.
	difference := maxVoltageCell.v - minVoltage.v
	bq.log.Debug("Difference ", difference)

	// If the difference in greater than 0.005V, then start draining the higher voltage one.
	if difference > 0.020 {
		bq.log.Debug("Draining cell", maxVoltageCell.id)
		return bq.SetCellToBalance(maxVoltageCell.id)
	}

	bq.log.Debug("No cells need balancing, stopping all balancing.")
	return bq.StopCellBalancing()
}

func (bq *BQ76920) writeToReg(reg byte, val byte) error {
	// Need a custom write function to handle the CRC.
	bytes := []byte{0x10, reg, val}
	crc := CalculateCRC(bytes)
	bytes = append(bytes, crc)
	// CRC
	rx := make([]byte, 0)
	return bq.bus.Tx(bytes[1:], rx)
}

func (bq *BQ76920) readReg(reg byte) (byte, error) {
	// Need a custom write function to handle the CRC.
	result, err := bq.readBlock(reg, 1)
	return result[0], err
}

func (bq *BQ76920) readBlock(reg byte, length int) ([]byte, error) {
	// Need a custom read function to handle the CRC.
	txBytes := []byte{reg}
	rxBytes := make([]byte, length*2) // Need twice the reads to get the CRC bytes also.
	if err := bq.bus.Tx(txBytes, rxBytes); err != nil {
		return nil, err
	}

	for i := range length {
		crcBytes := []byte{rxBytes[i*2]}
		if i == 0 { // Special case for first byte as the CRC also includes the read address.
			crcBytes = []byte{0x11, rxBytes[i*2]}
		}
		calculatedCRC := CalculateCRC(crcBytes)
		receivedCRC := rxBytes[i*2+1]
		if calculatedCRC != receivedCRC {
			return nil, fmt.Errorf("CRC mismatch: received 0x%X, calculated 0x%X", receivedCRC, calculatedCRC)
		}
	}

	result := make([]byte, length)

	for i := range length {
		result[i] = rxBytes[i*2]
	}

	return result, nil
}

func CalculateCRC(data []byte) byte {
	// From section 8.3.1.4
	// The CRC polynomial is x8 + x2 + x + 1, and the initial value is 0.
	var crc byte = 0x00
	for _, b := range data {
		crc ^= b
		for range 8 {
			if crc&0x80 != 0 {
				crc = (crc << 1) ^ 0x07
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

// updateCellToBalance will update the CELLBAL register to balance one (or none) of the cells.
// If bq.cellToBalance == 0, then no cell is being balanced.
// Cells are labeled as 1, to 5.
func (bq *BQ76920) updateCellToBalance() error {
	CELLBAL1 := byte(0x01)
	regVal := byte(0x00) // Disable updating any cells
	if bq.cellToBalance != 0 {
		regVal = 0x01 << (bq.cellToBalance - 1)
	}
	bq.log.Debug("CELLBAL1 ", regVal)
	return bq.writeToReg(CELLBAL1, regVal)
}

func (bq *BQ76920) SetCellToBalance(cell int) error {
	if bq.cellToBalance != cell {
		bq.log.Info("Setting cell to balance to ", cell)
	}
	bq.cellToBalance = cell
	return bq.updateCellToBalance()
}

func (bq *BQ76920) StopCellBalancing() error {
	if bq.cellToBalance != 0 {
		bq.log.Info("Stopping cell balancing")
	}
	bq.cellToBalance = 0
	return bq.updateCellToBalance()
}

type Cell struct {
	id int
	v  float32
}

func (bq *BQ76920) getGainAndOffset() error {
	// ADCGAIN
	// ADCOFFSET
	/*
			// get ADC offset and gain
		    adcOffset = (signed int) readRegister(ADCOFFSET);  // convert from 2's complement
		    adcGain = 365 + (((readRegister(ADCGAIN1) & B00001100) << 1) | ((readRegister(ADCGAIN2) & B11100000) >> 5)); // uV/LSB
	*/
	ACDOFFSET_REG := byte(0x51)
	adcOffsetByte, err := bq.bus.ReadReg(ACDOFFSET_REG)
	if err != nil {
		return err
	}
	// 2s compliment
	bq.adcOffset = float32(int(adcOffsetByte)) / 1_000 // Value is given in mV, we convert to V

	ADCGAIN1_REG := byte(0x50)
	ADCGAIN2_REG := byte(0x52)

	adcGain1Byte, err := bq.bus.ReadReg(ADCGAIN1_REG)
	if err != nil {
		return err
	}
	adcGain2Byte, err := bq.bus.ReadReg(ADCGAIN2_REG)
	if err != nil {
		return err
	}
	bq.adcGain = float32(365+int((adcGain2Byte>>5)|((adcGain1Byte&0b00001100)<<1))) / 1_000_000.0 // Value is given in (μV/LSB), we convert to V/LSB

	return nil
}

func (bq *BQ76920) GetCellVoltages() ([]Cell, error) {
	allVoltages, _ := bq.getAllCellVoltages()

	switch bq.cellCount {
	case 3:
		return []Cell{{1, allVoltages[0]}, {2, allVoltages[1]}, {5, allVoltages[4]}}, nil
	case 4:
		return []Cell{{1, allVoltages[0]}, {2, allVoltages[1]}, {3, allVoltages[2]}, {5, allVoltages[4]}}, nil
	case 5:
		return []Cell{{1, allVoltages[0]}, {2, allVoltages[1]}, {3, allVoltages[2]}, {4, allVoltages[3]}, {5, allVoltages[4]}}, nil
	default:
		return nil, fmt.Errorf("invalid cell count: %d", bq.cellCount)
	}
}

func (bq *BQ76920) getAllCellVoltages() ([]float32, error) {
	cells := 5
	readLen := cells * 2 // 5 cells, 2 bytes each, crc for each byte
	data, err := bq.readBlock(0x0C, readLen)
	if err != nil {
		return nil, err
	}

	voltages := make([]float32, cells)
	for i := range cells {
		msb := data[i*2] & 0b00111111
		lsb := data[i*2+1]
		adcRaw := uint16(msb)<<8 | uint16(lsb)
		//bq.log.Printf("%X", adcRaw)
		voltages[i] = float32(adcRaw)*float32(bq.adcGain) + float32(bq.adcOffset)
	}
	//bq.log.Println(voltages)
	//bq.log.Println(bq.adcGain)
	//bq.log.Println(bq.adcOffset)
	return voltages, nil
}

func (bq *BQ76920) GetStatus() {
	STATUS_REG := byte(0x00)
	statusVal, err := bq.readReg(STATUS_REG)
	if err != nil {
		bq.log.Errorf("Error reading status register: %v", err)
		return
	}

	// Fresh coulomb count is ready.
	ccReady := statusVal&0b10000000 == 0b10000000

	// Internal chip fault indicator
	deviceXReady := statusVal&0b00100000 == 0b00100000

	// External pull up on the alert pin indicator
	ovrdAlert := statusVal&0b00010000 == 0b00010000

	// Under voltage indicator
	uv := statusVal&0b00001000 == 0b00001000

	// Over voltage indicator
	ov := statusVal&0b00000100 == 0b00000100

	// Short circuit in discharge indicator
	scd := statusVal&0b00000010 == 0b00000010

	// Over current in discharge indicator.
	ocd := statusVal&0b00000001 == 0b00000001

	bq.log.Printf("CC ready: %t", ccReady)
	bq.log.Printf("Device X ready: %t", deviceXReady)
	bq.log.Printf("OVRD alert: %t", ovrdAlert)
	bq.log.Printf("UV: %t", uv)
	bq.log.Printf("OV: %t", ov)
	bq.log.Printf("SCD: %t", scd)
	bq.log.Printf("OCD: %t", ocd)
}
