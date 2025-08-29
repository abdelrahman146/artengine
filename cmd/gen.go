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
	"time"

	"github.com/spf13/cobra"
)

// Variables to hold the flag values
var (
	outputSizeStr      string
	tileSize           int
	border             int
	bgColorHex         string
	borderColorHex     string
	imageSizeStr       string
	imagePositionStr   string
	bgPositionStr      string
	bgFit              bool
	tileGap            int
	tileGapColorHex    string
	message            string
	messageColorHex    string
	messagePositionStr string
	messageSize        float64
	messageLineHeight  float64
	messageCharSpacing float64
	outputFormat       string
)

// genCmd represents the gen command
var genCmd = &cobra.Command{
	Use:   "gen [input_image] [output_dir]",
	Short: "A tool to create abstract pixelated art from an image.",
	Long: `Pixelart converts any source image into a stylized, tiled abstraction.
It provides controls for sizing, positioning, and background color to frame the artwork.`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		inputPath := args[0]
		outputDir := args[1]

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

		// Validate and normalize output format
		fmtLower := strings.ToLower(strings.TrimSpace(outputFormat))
		if fmtLower == "jpeg" {
			fmtLower = "jpg"
		}
		if fmtLower != "png" && fmtLower != "jpg" {
			return fmt.Errorf("invalid --output-format: %s; allowed: png, jpg", outputFormat)
		}
		outputFormat = fmtLower

		// Ensure output directory exists
		if err := os.MkdirAll(outputDir, 0o755); err != nil {
			return fmt.Errorf("could not create output directory: %w", err)
		}

		// Prepare output filename from input base name and timestamp
		base := filepath.Base(inputPath)
		baseName := strings.TrimSuffix(base, filepath.Ext(base))
		ts := time.Now().Format("20060102_150405")
		generatedFileName := fmt.Sprintf("pixelart_%s-%s.%s", baseName, ts, outputFormat)
		outputPath := filepath.Join(outputDir, generatedFileName)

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

		// Determine image box (placement area) based on --image-size and --image-position
		imageBoxW, imageBoxH, err := parseImageSize(imageSizeStr, int(effectiveOutputWidth), int(effectiveOutputHeight))
		if err != nil {
			return err
		}
		imgPosTilesX, imgPosTilesY, err := parseTilePosition(imagePositionStr)
		if err != nil {
			return fmt.Errorf("invalid image position: %w", err)
		}
		imageBoxLeft := marginInPixels + (imgPosTilesX * tileSize)
		imageBoxTop := marginInPixels + (imgPosTilesY * tileSize)
		// Clamp image box to stay within content area
		maxBoxW := int(effectiveOutputWidth) - (imgPosTilesX * tileSize)
		maxBoxH := int(effectiveOutputHeight) - (imgPosTilesY * tileSize)
		if imageBoxW > maxBoxW {
			imageBoxW = maxBoxW
		}
		if imageBoxH > maxBoxH {
			imageBoxH = maxBoxH
		}

		// Scale source image within image box using --bg-fit (true=contain, false=cover)
		sourceRatio := sourceWidthF / sourceHeightF
		boxRatio := float64(imageBoxW) / float64(imageBoxH)
		var scaledWidth, scaledHeight float64
		if bgFit { // contain
			if sourceRatio > boxRatio {
				scaledWidth = float64(imageBoxW)
				scaledHeight = scaledWidth / sourceRatio
			} else {
				scaledHeight = float64(imageBoxH)
				scaledWidth = scaledHeight * sourceRatio
			}
		} else { // cover
			if sourceRatio > boxRatio {
				scaledHeight = float64(imageBoxH)
				scaledWidth = scaledHeight * sourceRatio
			} else {
				scaledWidth = float64(imageBoxW)
				scaledHeight = scaledWidth / sourceRatio
			}
		}

		// Position of the scaled image inside the image box, using --bg-position
		alignX, alignY, err := parseBgPosition(bgPositionStr)
		if err != nil {
			return fmt.Errorf("invalid bg-position: %w", err)
		}
		// Calculate the top-left corner of the scaled image within the imageBox.
		// The formula (imageBoxW - scaledWidth) * alignX correctly positions the image.
		// For "cover" (bgFit=false), (imageBoxW - scaledWidth) will be negative, correctly shifting the oversized image.
		// For "contain" (bgFit=true), (imageBoxW - scaledWidth) will be positive, correctly positioning within the letterbox area.
		imgLeft := float64(imageBoxLeft) + (float64(imageBoxW)-scaledWidth)*alignX
		imgTop := float64(imageBoxTop) + (float64(imageBoxH)-scaledHeight)*alignY

		// --- 4. Create the Canvas and Draw ---
		outputImage := image.NewRGBA(image.Rect(0, 0, outputWidth, outputHeight))
		draw.Draw(outputImage, outputImage.Bounds(), &image.Uniform{C: backgroundColor}, image.Point{}, draw.Src)

		// --- 5. The Tiling Loop (content only; border drawn later) ---
		scaleX := sourceWidthF / scaledWidth
		scaleY := sourceHeightF / scaledHeight

		contentLeft, contentTop := marginInPixels, marginInPixels
		contentRight, contentBottom := outputWidth-marginInPixels, outputHeight-marginInPixels
		// Draw tiles up to the edge; allow overflow into the border.
		// The border (drawn last) will cover any overflow so there is no gap.
		for y := contentTop; y < contentBottom; y += tileSize {
			for x := contentLeft; x < contentRight; x += tileSize {
				// For content tiles, optionally fill gap background first
				if tileGap > 0 && tileGapColor != color.Transparent {
					cellRect := image.Rect(x, y, x+tileSize, y+tileSize)
					draw.Draw(outputImage, cellRect, &image.Uniform{C: tileGapColor}, image.Point{}, draw.Src)
				}

				// Map canvas tile area into source image via the scaled image within the image box
				sourceStartX := (float64(x) - imgLeft) * scaleX
				sourceStartY := (float64(y) - imgTop) * scaleY
				sourceEndX := (float64(x+tileSize) - imgLeft) * scaleX
				sourceEndY := (float64(y+tileSize) - imgTop) * scaleY

				avgColor := calculateAverageColor(sourceImage, int(sourceStartX), int(sourceStartY), int(sourceEndX), int(sourceEndY))
				var finalTileColor color.Color
				if avgColor != color.Transparent {
					finalTileColor = avgColor
				} else {
					finalTileColor = backgroundColor // Use background color for areas outside the placed image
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

			fontWidth := 5.0
			fontHeight := 5.0

			fontPixelWidth := messageSize * float64(tileSize)
			fontPixelHeight := messageSize * float64(tileSize)
			charSpacingPixels := messageCharSpacing * float64(tileSize)
			lineHeightPixels := messageLineHeight * float64(tileSize)

			cursorY := float64(startTileY * tileSize)
			for _, line := range lines {
				cursorX := float64(startTileX * tileSize)
				for _, char := range strings.ToLower(line) {
					if bitmap, ok := Font5x5[char]; ok {
						for row, rowData := range bitmap {
							for col, pixel := range rowData {
								if pixel == '1' {
									px := cursorX + (float64(col) * fontPixelWidth)
									py := cursorY + (float64(row) * fontPixelHeight)
									rect := image.Rect(int(px), int(py), int(px+fontPixelWidth), int(py+fontPixelHeight))
									draw.Draw(outputImage, rect, &image.Uniform{C: messageColor}, image.Point{}, draw.Src)
								}
							}
						}
					}
					cursorX += (fontWidth * fontPixelWidth) + charSpacingPixels
				}
				cursorY += (fontHeight * fontPixelHeight) + lineHeightPixels
			}
		}

		// --- 7. Draw Border LAST so nothing can bleed over it ---
		if border > 0 {
			drawBorderBands(outputImage, border*tileSize, borderColor)
		}
		// --- 8. Save the final image ---
		outFile, err := os.Create(outputPath)
		if err != nil {
			return fmt.Errorf("could not create output file: %w", err)
		}
		defer outFile.Close()

		switch outputFormat {
		case "jpg":
			if err := jpeg.Encode(outFile, outputImage, nil); err != nil {
				return fmt.Errorf("could not encode jpg image: %w", err)
			}
		case "png":
			if err := png.Encode(outFile, outputImage); err != nil {
				return fmt.Errorf("could not encode png image: %w", err)
			}
		default:
			return fmt.Errorf("unsupported output format: %s", outputFormat)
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
	genCmd.Flags().StringVar(&imageSizeStr, "image-size", "fullxfull", "Image box size inside the canvas content area. Accepts WxH or 'full' in either dimension, e.g., 'full', 'fullx480', '800xfull'.")
	genCmd.Flags().StringVar(&imagePositionStr, "image-position", "0x0", "Top-left position of the image box in tiles within the content area (e.g., 5x3).")
	genCmd.Flags().BoolVar(&bgFit, "bg-fit", false, "If true, fit the whole image within --image-size (contain). If false, use cover behavior.")
	genCmd.Flags().StringVar(&bgPositionStr, "bg-position", "center", "Position of the background image inside its box. Uses CSS-like values like 'center', 'left top', '50% 50%', or even '30% -20%'.")
	genCmd.Flags().StringVar(&message, "message", "", "Message to display on the image.")
	genCmd.Flags().StringVar(&messageColorHex, "message-color", "#ffffff", "Color of the message tiles.")
	genCmd.Flags().StringVar(&messagePositionStr, "message-position", "0x0", "Position of the message in tiles (e.g., 10x20).")
	genCmd.Flags().Float64Var(&messageSize, "message-size", 1.0, "Scale factor for the message font, relative to tile size.")
	genCmd.Flags().Float64Var(&messageLineHeight, "message-line-height", 1.0, "Line height for the message in tiles.")
	genCmd.Flags().Float64Var(&messageCharSpacing, "message-char-space", 1.0, "Spacing between characters in tiles.")
	genCmd.Flags().StringVar(&outputFormat, "output-format", "png", "Output image format: png or jpg.")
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

// parseImageSize parses --image-size which can be like WxH or use 'full' for either dimension.
// 'full' means full content (canvas minus border) dimension.
func parseImageSize(s string, effectiveW, effectiveH int) (int, int, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "full" || s == "fullxfull" {
		return effectiveW, effectiveH, nil
	}
	parts := strings.Split(s, "x")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("invalid image-size format: expected WxH or 'full', got %s", s)
	}
	var w, h int
	var err error
	if parts[0] == "full" {
		w = effectiveW
	} else {
		w, err = strconv.Atoi(parts[0])
		if err != nil {
			return 0, 0, fmt.Errorf("invalid width in image-size: %s", parts[0])
		}
	}
	if parts[1] == "full" {
		h = effectiveH
	} else {
		h, err = strconv.Atoi(parts[1])
		if err != nil {
			return 0, 0, fmt.Errorf("invalid height in image-size: %s", parts[1])
		}
	}
	if w <= 0 || h <= 0 {
		return 0, 0, fmt.Errorf("image-size dimensions must be positive, got %dx%d", w, h)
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
		// A single value can be a keyword or a percentage.
		// "left", "right", "center" are horizontal.
		// "top", "bottom" are vertical.
		// A percentage is horizontal by default.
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
	if errX != nil {
		return 0, 0, fmt.Errorf("invalid X position: %w", errX)
	}
	alignY, errY := parsePart(parts[1])
	if errY != nil {
		return 0, 0, fmt.Errorf("invalid Y position: %w", errY)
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

func drawBorderBands(img *image.RGBA, borderPx int, c color.Color) {
	if borderPx <= 0 {
		return
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()

	// Top
	draw.Draw(img, image.Rect(0, 0, w, borderPx), &image.Uniform{C: c}, image.Point{}, draw.Src)
	// Bottom
	draw.Draw(img, image.Rect(0, h-borderPx, w, h), &image.Uniform{C: c}, image.Point{}, draw.Src)
	// Left
	draw.Draw(img, image.Rect(0, 0, borderPx, h), &image.Uniform{C: c}, image.Point{}, draw.Src)
	// Right
	draw.Draw(img, image.Rect(w-borderPx, 0, w, h), &image.Uniform{C: c}, image.Point{}, draw.Src)
}
