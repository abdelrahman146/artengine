package cmd

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

// Variables to hold the flag values
var (
	outputSizeStr      string
	tileSize           int
	border             int
	bgColorHex         string
	borderColorHex     string
	bgSize             string
	bgPosition         string
	tileGap            int
	tileGapColorHex    string
	message            string
	messageColorHex    string
	messagePositionStr string
	messageSize        int
	messageLineHeight  int
)

// genCmd represents the gen command
var genCmd = &cobra.Command{
	Use:   "gen [input_image] [output_image]",
	Short: "A tool to create abstract pixelated art from an image.",
	Long: `Pixelart converts any source image into a stylized, tiled abstraction.
It provides CSS-like controls for sizing, positioning, and background color to frame the artwork.`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		inputPath := args[0]
		outputPath := args[1]

		// --- 1. Parse all inputs and flags ---
		outputWidth, outputHeight, err := parseSize(outputSizeStr)
		if err != nil {
			return err
		}

		backgroundColor, err := parseHexColor(bgColorHex)
		if err != nil {
			return err
		}

		borderColor, err := parseHexColor(borderColorHex)
		if err != nil {
			return err
		}

		tileGapColor, err := parseHexColor(tileGapColorHex)
		if err != nil {
			return err
		}

		alignX, alignY, err := parseBgPosition(bgPosition)
		if err != nil {
			return err
		}

		// --- 2. Load the source image ---
		file, err := os.Open(inputPath)
		if err != nil {
			return fmt.Errorf("could not open input file: %w", err)
		}
		defer file.Close()

		sourceImage, _, err := image.Decode(file)
		if err != nil {
			return fmt.Errorf("could not decode image: %w", err)
		}

		// --- 3. Perform Geometry Calculations ---
		sourceWidthF := float64(sourceImage.Bounds().Max.X)
		sourceHeightF := float64(sourceImage.Bounds().Max.Y)

		marginInPixels := border * tileSize

		// Apply margin to get the effective drawing area
		effectiveOutputWidth := float64(outputWidth - (2 * marginInPixels))
		effectiveOutputHeight := float64(outputHeight - (2 * marginInPixels))

		sourceRatio := sourceWidthF / sourceHeightF
		outputRatio := effectiveOutputWidth / effectiveOutputHeight

		var scaledWidth, scaledHeight float64
		if bgSize == "contain" { // Fit logic
			if sourceRatio > outputRatio {
				scaledWidth = effectiveOutputWidth
				scaledHeight = scaledWidth / sourceRatio
			} else {
				scaledHeight = effectiveOutputHeight
				scaledWidth = scaledHeight * sourceRatio
			}
		} else { // "cover" logic (default)
			if sourceRatio > outputRatio {
				scaledHeight = effectiveOutputHeight
				scaledWidth = scaledHeight * sourceRatio
			} else {
				scaledWidth = effectiveOutputWidth
				scaledHeight = scaledWidth / sourceRatio
			}
		}

		// Calculate offsets for positioning
		overflowX := scaledWidth - effectiveOutputWidth
		overflowY := scaledHeight - effectiveOutputHeight

		// The final offset includes the margin and the alignment pan
		offsetX := float64(marginInPixels) - (overflowX * alignX)
		offsetY := float64(marginInPixels) - (overflowY * alignY)

		// --- 4. Create the Canvas and Draw ---
		outputImage := image.NewRGBA(image.Rect(0, 0, outputWidth, outputHeight))
		draw.Draw(outputImage, outputImage.Bounds(), &image.Uniform{C: backgroundColor}, image.Point{}, draw.Src)

		// --- 5. The Tiling Loop ---
		scaleX := sourceWidthF / scaledWidth
		scaleY := sourceHeightF / scaledHeight

		for y := 0; y < outputHeight; y += tileSize {
			for x := 0; x < outputWidth; x += tileSize {
				// First, fill the entire tile area with the gap color
				if tileGap > 0 && tileGapColor != color.Transparent {
					cellRect := image.Rect(x, y, x+tileSize, y+tileSize)
					draw.Draw(outputImage, cellRect, &image.Uniform{C: tileGapColor}, image.Point{}, draw.Src)
				}

				var finalTileColor color.Color
				isContentTile := x >= marginInPixels && x < outputWidth-marginInPixels && y >= marginInPixels && y < outputHeight-marginInPixels

				if isContentTile {
					// Find the corresponding region in the source image
					sourceStartX := (float64(x) - offsetX) * scaleX
					sourceStartY := (float64(y) - offsetY) * scaleY
					sourceEndX := (float64(x+tileSize) - offsetX) * scaleX
					sourceEndY := (float64(y+tileSize) - offsetY) * scaleY

					avgColor := calculateAverageColor(sourceImage, int(sourceStartX), int(sourceStartY), int(sourceEndX), int(sourceEndY))
					if avgColor != color.Transparent {
						finalTileColor = avgColor
					} else {
						finalTileColor = backgroundColor // Use background color for empty content areas
					}
				} else {
					// This is a border tile
					finalTileColor = borderColor
				}
				drawTile(outputImage, x, y, tileSize, tileGap, finalTileColor)
			}
		}

		// --- 6. Draw Message ---
		if message != "" {
			messageColor, err := parseHexColor(messageColorHex)
			if err != nil {
				return fmt.Errorf("invalid message color: %w", err)
			}

			startTileX, startTileY, err := parseTilePosition(messagePositionStr)
			if err != nil {
				return fmt.Errorf("invalid message position: %w", err)
			}

			lines := strings.Split(message, "\\n")

			fontWidth := 5
			fontHeight := 5
			charSpacing := 1 // in tiles

			cursorY := startTileY
			for _, line := range lines {
				cursorX := startTileX
				for _, char := range strings.ToLower(line) {
					if bitmap, ok := Font5x5[char]; ok {
						for row, rowData := range bitmap {
							for col, pixel := range rowData {
								if pixel == '1' {
									// Draw a scaled-up "pixel" of the character
									for scaleY := 0; scaleY < messageSize; scaleY++ {
										for scaleX := 0; scaleX < messageSize; scaleX++ {
											tileX := cursorX + (col * messageSize) + scaleX
											tileY := cursorY + (row * messageSize) + scaleY

											px := tileX * tileSize
											py := tileY * tileSize

											if px < outputWidth && py < outputHeight {
												if tileGap > 0 && tileGapColor != color.Transparent {
													cellRect := image.Rect(px, py, px+tileSize, py+tileSize)
													draw.Draw(outputImage, cellRect, &image.Uniform{C: tileGapColor}, image.Point{}, draw.Src)
												}
												drawTile(outputImage, px, py, tileSize, tileGap, messageColor)
											}
										}
									}
								}
							}
						}
					}
					// Advance cursor for the next character
					cursorX += (fontWidth * messageSize) + charSpacing
				}
				// Advance cursor for the next line
				cursorY += (fontHeight * messageSize) + messageLineHeight
			}
		}

		// --- 7. Save the final image ---
		outFile, err := os.Create(outputPath)
		if err != nil {
			return fmt.Errorf("could not create output file: %w", err)
		}
		defer outFile.Close()

		switch strings.ToLower(filepath.Ext(outputPath)) {
		case ".jpeg", ".jpg":
			if err := jpeg.Encode(outFile, outputImage, nil); err != nil {
				return fmt.Errorf("could not encode jpeg image: %w", err)
			}
		case ".png":
			if err := png.Encode(outFile, outputImage); err != nil {
				return fmt.Errorf("could not encode png image: %w", err)
			}
		default:
			if err := png.Encode(outFile, outputImage); err != nil {
				return fmt.Errorf("could not encode output image: %w", err)
			}
		}

		fmt.Printf("✅ Successfully created pixel art at %s\n", outputPath)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(genCmd)
	genCmd.Flags().StringVarP(&outputSizeStr, "size", "s", "1920x1080", "Output image size in WxH format.")
	genCmd.Flags().IntVarP(&tileSize, "tile-size", "t", 32, "Size of each pixel tile in the final artwork.")
	genCmd.Flags().IntVarP(&border, "border", "b", 1, "Border around the artwork in tiles.")
	genCmd.Flags().StringVar(&bgColorHex, "bg-color", "transparent", "Background color in hex format (e.g., #RRGGBB) or 'transparent'.")
	genCmd.Flags().StringVar(&borderColorHex, "border-color", "transparent", "Color of the border tiles in hex format or 'transparent'.")
	genCmd.Flags().IntVar(&tileGap, "tile-gap", 0, "Gap between tiles in pixels.")
	genCmd.Flags().StringVar(&tileGapColorHex, "tile-gap-color", "transparent", "Color of the gap between tiles in hex format or 'transparent'.")
	genCmd.Flags().StringVar(&bgSize, "bg-size", "cover", "Background size mode: 'cover' or 'contain'.")
	genCmd.Flags().StringVar(&bgPosition, "bg-position", "center center", "Background position (e.g., 'left top', '50% 75%').")
	genCmd.Flags().StringVar(&message, "message", "", "Message to display on the image.")
	genCmd.Flags().StringVar(&messageColorHex, "message-color", "#ffffff", "Color of the message tiles.")
	genCmd.Flags().StringVar(&messagePositionStr, "message-position", "0x0", "Position of the message in tiles (e.g., 10x20).")
	genCmd.Flags().IntVar(&messageSize, "message-size", 1, "Scale factor for the message font.")
	genCmd.Flags().IntVar(&messageLineHeight, "message-line-height", 1, "Line height for the message in tiles.")
}

func parseSize(s string) (int, int, error) {
	parts := strings.Split(strings.ToLower(s), "x")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("invalid size format: expected WxH, got %s", s)
	}
	w, errW := strconv.Atoi(parts[0])
	h, errH := strconv.Atoi(parts[1])
	if errW != nil || errH != nil {
		return 0, 0, fmt.Errorf("invalid width or height value in size: %s", s)
	}
	return w, h, nil
}

func parseTilePosition(s string) (int, int, error) {
	parts := strings.Split(strings.ToLower(s), "x")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("invalid position format: expected XxY, got %s", s)
	}
	x, errX := strconv.Atoi(parts[0])
	y, errY := strconv.Atoi(parts[1])
	if errX != nil || errY != nil {
		return 0, 0, fmt.Errorf("invalid x or y value in position: %s", s)
	}
	return x, y, nil
}

func parseHexColor(s string) (color.Color, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "transparent" {
		return color.Transparent, nil
	}
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return nil, fmt.Errorf("invalid hex color format: expected 6 characters, got %d", len(s))
	}
	r, errR := strconv.ParseInt(s[0:2], 16, 0)
	g, errG := strconv.ParseInt(s[2:4], 16, 0)
	b, errB := strconv.ParseInt(s[4:6], 16, 0)
	if errR != nil || errG != nil || errB != nil {
		return nil, fmt.Errorf("invalid hex value in color string")
	}
	return color.RGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: 255}, nil
}

func parseBgPosition(s string) (float64, float64, error) {
	parts := strings.Fields(strings.ToLower(s))
	if len(parts) == 0 || len(parts) > 2 {
		return 0, 0, fmt.Errorf("invalid position format: expected 1 or 2 values, got %d", len(parts))
	}

	// Handle single-value syntax like "center" or "top"
	if len(parts) == 1 {
		switch parts[0] {
		case "left", "right", "center":
			parts = []string{parts[0], "center"} // eg. "left" becomes "left center"
		case "top", "bottom":
			parts = []string{"center", parts[0]} // eg. "top" becomes "center top"
		default: // assume it's X position, default Y to center
			parts = []string{parts[0], "50%"}
		}
	}

	parsePart := func(p string) (float64, error) {
		switch p {
		case "left", "top":
			return 0.0, nil
		case "center":
			return 0.5, nil
		case "right", "bottom":
			return 1.0, nil
		default: // Percentage
			if strings.HasSuffix(p, "%") {
				val, err := strconv.ParseFloat(strings.TrimSuffix(p, "%"), 64)
				if err != nil {
					return 0, fmt.Errorf("invalid percentage value: %s", p)
				}
				return val / 100.0, nil
			}
			return 0, fmt.Errorf("unknown position keyword: %s", p)
		}
	}

	alignX, errX := parsePart(parts[0])
	alignY, errY := parsePart(parts[1])
	if errX != nil || errY != nil {
		return 0, 0, fmt.Errorf("error parsing position: %v, %v", errX, errY)
	}
	return alignX, alignY, nil
}

// Re-usable image processing functions
func calculateAverageColor(img image.Image, startX, startY, endX, endY int) color.Color {
	var sumR, sumG, sumB, sumA uint32
	var count uint32
	bounds := img.Bounds()

	for py := startY; py < endY; py++ {
		for px := startX; px < endX; px++ {
			if px >= bounds.Min.X && px < bounds.Max.X && py >= bounds.Min.Y && py < bounds.Max.Y {
				r, g, b, a := img.At(px, py).RGBA()
				sumR += r
				sumG += g
				sumB += b
				sumA += a
				count++
			}
		}
	}
	if count == 0 {
		return color.Transparent
	}
	return color.RGBA{
		R: uint8((sumR / count) >> 8),
		G: uint8((sumG / count) >> 8),
		B: uint8((sumB / count) >> 8),
		A: uint8((sumA / count) >> 8),
	}
}

func drawTile(img *image.RGBA, x, y, size, gap int, c color.Color) {
	bounds := img.Bounds()
	// Draw a tile of size `size-gap` within the `size`x`size` cell.
	for i := 0; i < size-gap; i++ {
		for j := 0; j < size-gap; j++ {
			px, py := x+j, y+i
			if px >= bounds.Min.X && px < bounds.Max.X && py >= bounds.Min.Y && py < bounds.Max.Y {
				img.Set(px, py, c)
			}
		}
	}
}
