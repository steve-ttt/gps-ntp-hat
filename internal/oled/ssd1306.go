package oled

import (
	"fmt"
	"io"
	"os"
	"syscall"
)

const i2cSlave = 0x0703 // I2C_SLAVE ioctl from <linux/i2c-dev.h>

// Dev is an SSD1306 128x32 on an I2C bus. W receives one Write per I2C
// transaction (an *os.File for /dev/i2c-N with the slave address set).
type Dev struct {
	W io.Writer
}

// Open opens an i2c-dev bus (e.g. /dev/i2c-1) and selects addr (7-bit, e.g. 0x3C).
func Open(bus string, addr uint16) (*Dev, *os.File, error) {
	f, err := os.OpenFile(bus, os.O_RDWR, 0)
	if err != nil {
		return nil, nil, err
	}
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), i2cSlave, uintptr(addr)); errno != 0 {
		f.Close()
		return nil, nil, fmt.Errorf("I2C_SLAVE 0x%02x on %s: %w", addr, bus, errno)
	}
	return &Dev{W: f}, f, nil
}

// InitSeq is the HS91L02W2C01 vendor init (datasheet "OLED_Init", §4.2),
// with these deliberate differences:
//   - contrast 0x8F (the datasheet flow chart value; its sample code uses 0xFF),
//   - COM pins 0xDA,0x02: the SSD1306 datasheet fixes bit 1 to 1; the vendor
//     writes 0x00, which only differs in that fixed bit,
//   - 0xA4 (display follows RAM) is sent explicitly, as in the flow chart.
//
// Charge pump is 0x8D,0x14 (enable) as in the vendor code; the flow chart's
// 0x10 would disable it, and the module has no external VCC.
// Segment remap/COM scan bytes are patched by Init for rotation.
var InitSeq = []byte{
	0xAE,       // display off
	0xD5, 0x80, // clock divide / osc
	0xA8, 0x1F, // multiplex 1/32
	0xD3, 0x00, // display offset 0
	0x40,       // start line 0
	0x8D, 0x14, // charge pump on
	0xA1,       // segment remap (col 127 -> SEG0)
	0xC8,       // COM scan remapped
	0xDA, 0x02, // COM pins: sequential, no L/R remap
	0x81, 0x8F, // contrast
	0xD9, 0x1F, // pre-charge
	0xDB, 0x40, // VCOMH
	0xA4, // display follows RAM
	0xA6, // normal (not inverted)
}

const (
	idxSegRemap = 10
	idxComScan  = 11
)

func (d *Dev) cmd(b ...byte) error {
	_, err := d.W.Write(append([]byte{0x00}, b...))
	return err
}

// Init configures the panel, clears RAM and turns the display on.
// rotate180 flips the picture (use if the module is mounted upside down).
func (d *Dev) Init(rotate180 bool) error {
	seq := append([]byte(nil), InitSeq...)
	if rotate180 {
		seq[idxSegRemap] = 0xA0
		seq[idxComScan] = 0xC0
	}
	if err := d.cmd(seq...); err != nil {
		return err
	}
	var blank FB
	if err := d.Show(&blank); err != nil {
		return err
	}
	return d.cmd(0xAF)
}

// Show writes the whole framebuffer using page addressing, one I2C
// transaction per page (1 control byte + 128 data bytes).
func (d *Dev) Show(f *FB) error {
	for p := 0; p < Pages; p++ {
		if err := d.cmd(0xB0|byte(p), 0x00, 0x10); err != nil {
			return err
		}
		buf := make([]byte, 1+Width)
		buf[0] = 0x40
		copy(buf[1:], f[p*Width:(p+1)*Width])
		if _, err := d.W.Write(buf); err != nil {
			return err
		}
	}
	return nil
}

// Off puts the panel to sleep (0xAE).
func (d *Dev) Off() error { return d.cmd(0xAE) }
