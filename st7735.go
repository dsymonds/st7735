/*
Package st7735 provides a simplified interface to the ST7735 colour TFT LCD display,
as seen in the Pimoroni Automation Hat Mini.
*/
package st7735

import (
	"image"
	"image/color"
	"time"

	rpio "github.com/peergum/go-rpio/v5"
)

// Data sheet: https://www.displayfuture.com/Display/datasheet/controller/ST7735.pdf
//
// Also, crib from:
//	https://pinout.xyz/pinout/automation_hat_mini
//	https://github.com/pimoroni/automation-hat/blob/main/examples/hat-mini/output.py
//	https://github.com/pimoroni/st7735-python.

/*
Display is an interface to an ST7735 colour TFT LCD display.

To function as seen in the Pimoroni Automation Hat Mini, construct like:

	Display{
		DC: rpio.Pin(9),
	}

and set `Inverted: true` if the Pi and hat are going to be "upside down".
*/
type Display struct {
	DC rpio.Pin // D/C (data and command) pin

	// Normally the layout is mapped such that the TFT is in landscape orientation (160x80)
	// aligned with the Pimoroni Automation Hat Mini PCB. If that's going to be installed
	// "upside down" (with the Pi power at the top), set this to true so the TFT is flipped.
	Inverted bool
}

const (
	width, height = 160, 80
)

func (d Display) Init() error {
	d.DC.Mode(rpio.Output)

	d.command(0x01) // SWRESET (10.1.2)
	time.Sleep(150 * time.Millisecond)
	d.command(0x11) // SLPOUT (10.1.11)
	time.Sleep(500 * time.Millisecond)

	d.command(0xB1, 0x01, 0x2C, 0x2D)                   // FRMCTR1 (10.2.1)
	d.command(0xB2, 0x01, 0x2C, 0x2D)                   // FRMCTR2 (10.2.2)
	d.command(0xB3, 0x01, 0x2C, 0x2D, 0x01, 0x2C, 0x2D) // FRMCTR3 (10.2.3)
	d.command(0xB4, 0x07)                               // INVCTR (10.2.4): frame inversion in all modes
	d.command(0x21)                                     // INVON (10.1.15): invert display
	d.command(0x3A, 0x05)                               // COLMOD (10.1.29): 16-bit colour

	// Put frame direction the same as the PCB layout. This is rotated (the ST7735 is naturally in portrait orientation).
	// See 9.10.3; we set MV=1 and MY=1 to get "X-Y Exchange" and "Y-Mirror",
	// unless it is inverted, where we set MV=1 and MX=1 for "X-Y Exchange" and "X-Mirror".
	// Also set RGB=1 to get write RGB order (docs call this BGR, but it is red in the high five bits).
	var param byte = 0x80 | 0x20 | 0x08 // MY + MV + BGR
	if d.Inverted {
		param = 0x40 | 0x20 | 0x08 // MX + MV + BGR
	}
	d.command(0x36, param) // MADCTL (10.1.26)

	// TODO: ST7735_GMCTRP1, ST7735_GMCTRN1 if we need to set gamma curves? defaults are probably fine

	d.command(0x13) // NORON: normal display on
	time.Sleep(10 * time.Millisecond)
	d.command(0x29) // DISPON: display on
	time.Sleep(100 * time.Millisecond)

	return nil
}

func (d Display) command(x byte, data ...byte) {
	d.DC.Write(rpio.Low)
	rpio.SpiTransmit(x)

	if len(data) > 0 {
		d.DC.Write(rpio.High)
		rpio.SpiTransmit(data...)
	}
}

func (d Display) data(data ...byte) {
	d.DC.Write(rpio.High)
	rpio.SpiTransmit(data...)
}

func (d Display) setWindow(x0, y0, x1, y1 int) { // provide (0, 0, width-1, height-1) for the entire display
	x0 += 1
	x1 += 1
	y0 += 26
	y1 += 26

	d.command(0x2A, 0, byte(x0), 0, byte(x1)) // CASET (10.1.19): xstart/xend
	d.command(0x2B, 0, byte(y0), 0, byte(y1)) // RASET (10.1.20): ystart/yend
	d.command(0x2C)                           // RAMWR (10.1.21): memory write
}

func (d Display) WriteImage(im Image) {
	d.setWindow(0, 0, width-1, height-1)

	rowBuf := make([]byte, width*2)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			c := im.pix[x+y*width]
			rowBuf[x*2] = byte(c >> 8)
			rowBuf[x*2+1] = byte(c & 0xFF)
		}
		d.data(rowBuf...)
	}
}

// Image is an image.Image for the display.
type Image struct {
	pix []Color
}

func NewImage() Image {
	return Image{
		pix: make([]Color, width*height),
	}
}

var _ image.Image = Image{}

func (im Image) ColorModel() color.Model { return colorModel{} }
func (Image) Bounds() image.Rectangle    { return image.Rect(0, 0, width-1, height-1) }

func (im Image) At(x, y int) color.Color {
	// TODO: need to handle out-of-bounds args?
	return im.pix[x+y*width]
}

func (im Image) Set(x, y int, c color.Color) {
	col, ok := c.(Color)
	if !ok {
		col = colorto565(c)
	}
	im.pix[x+y*width] = col
}

type Color uint16 // 565 RGB

var _ color.Color = Color(0)

func (c Color) RGBA() (r, g, b, a uint32) {
	// RGB 565 -> RGB 888
	u32 := uint32(c)
	r, g, b = (u32>>11)&0x1F, (u32>>5)&0x3F, u32&0x1F
	return (r*527 + 23) >> 6, (g*259 + 33) >> 6, (b*527 + 23) >> 6, 0
}

func colorto565(c color.Color) Color {
	// RGB 888 -> RGB 565
	r, g, b, _ := c.RGBA()
	return Color(((r & 0xF8) << 8) | ((g & 0xFC) << 3) | (b >> 3))
}

type colorModel struct{}

func (colorModel) Convert(c color.Color) color.Color { return colorto565(c) }
