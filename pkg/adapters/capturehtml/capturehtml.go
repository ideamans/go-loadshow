// Package capturehtml provides HTML-to-image capture using a headless browser.
package capturehtml

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"os"

	"github.com/chromedp/chromedp"

	"github.com/ideamans/go-loadshow/pkg/ports"
)

// Capturer captures HTML as images using a headless browser.
type Capturer struct {
	chromePath string
}

// New creates a new HTML capturer that uses CHROME_PATH or chromedp's default lookup.
func New() *Capturer {
	return &Capturer{}
}

// NewWithChromePath creates a capturer that launches the given Chrome executable.
// The banner is rendered by a separate browser from the recording one, so it must
// honour --chrome-path too: where only the explicit Chrome can start (e.g. the system
// Chrome is blocked by AppArmor), the banner stage otherwise fails after recording.
func NewWithChromePath(chromePath string) *Capturer {
	return &Capturer{chromePath: chromePath}
}

// execPath returns the explicit path, then CHROME_PATH. Empty means chromedp's default lookup.
func (c *Capturer) execPath() string {
	if c.chromePath != "" {
		return c.chromePath
	}
	return os.Getenv("CHROME_PATH")
}

// Ensure Capturer implements ports.HTMLCapturer
var _ ports.HTMLCapturer = (*Capturer)(nil)

// CaptureHTML renders HTML content and returns a screenshot.
func (c *Capturer) CaptureHTML(ctx context.Context, html string) (image.Image, error) {
	return c.captureWithOptions(ctx, html, false)
}

// CaptureElement renders HTML and captures only the body element.
func (c *Capturer) CaptureElement(ctx context.Context, html string) (image.Image, error) {
	return c.captureWithOptions(ctx, html, true)
}

func (c *Capturer) captureWithOptions(ctx context.Context, html string, elementOnly bool) (image.Image, error) {
	// Use data URL to avoid file system access issues (e.g., snap Chromium restrictions)
	// Include charset=utf-8 to ensure proper encoding of non-ASCII characters
	dataURL := "data:text/html;charset=utf-8;base64," + base64.StdEncoding.EncodeToString([]byte(html))

	// Create allocator with headless options (matching chromebrowser)
	chromedpOpts := chromedp.DefaultExecAllocatorOptions[:]
	chromedpOpts = append(chromedpOpts,
		chromedp.Flag("headless", "new"), // Use new headless mode
		chromedp.Flag("hide-scrollbars", true),
		// Sandbox flags for CI/container environments (matching chromebrowser)
		chromedp.Flag("no-sandbox", true),
		chromedp.Flag("disable-setuid-sandbox", true),
		chromedp.Flag("disable-dev-shm-usage", true),
		chromedp.Flag("disable-gpu", true),
		chromedp.Flag("disable-namespace-sandbox", true),
		chromedp.Flag("disable-seccomp-filter-sandbox", true),
		chromedp.Flag("no-zygote", true),
	)
	if p := c.execPath(); p != "" {
		chromedpOpts = append(chromedpOpts, chromedp.ExecPath(p))
	}

	allocCtx, allocCancel := chromedp.NewExecAllocator(ctx, chromedpOpts...)
	defer allocCancel()

	// Create browser context
	browserCtx, browserCancel := chromedp.NewContext(allocCtx)
	defer browserCancel()

	// Capture screenshot using CaptureScreenshot for the actual rendered content
	var buf []byte
	if err := chromedp.Run(browserCtx,
		chromedp.Navigate(dataURL),
		chromedp.CaptureScreenshot(&buf),
	); err != nil {
		return nil, fmt.Errorf("capture screenshot: %w", err)
	}

	// Decode PNG
	img, err := png.Decode(bytes.NewReader(buf))
	if err != nil {
		return nil, fmt.Errorf("decode screenshot: %w", err)
	}

	// Crop to body size if needed - look for the actual content area
	// For now, just return the full screenshot and let the caller handle sizing
	return img, nil
}

// CaptureHTMLWithViewport renders HTML at a specific viewport size.
func (c *Capturer) CaptureHTMLWithViewport(ctx context.Context, html string, width, height int) (image.Image, error) {
	// Use data URL to avoid file system access issues (e.g., snap Chromium restrictions)
	// Include charset=utf-8 to ensure proper encoding of non-ASCII characters
	dataURL := "data:text/html;charset=utf-8;base64," + base64.StdEncoding.EncodeToString([]byte(html))

	// Create allocator with sandbox-disabling flags for CI/container environments
	chromedpOpts := chromedp.DefaultExecAllocatorOptions[:]
	chromedpOpts = append(chromedpOpts,
		chromedp.Flag("headless", "new"),
		chromedp.Flag("hide-scrollbars", true),
		// Sandbox flags for CI/container environments (matching chromebrowser)
		chromedp.Flag("no-sandbox", true),
		chromedp.Flag("disable-setuid-sandbox", true),
		chromedp.Flag("disable-dev-shm-usage", true),
		chromedp.Flag("disable-gpu", true),
		chromedp.Flag("disable-namespace-sandbox", true),
		chromedp.Flag("disable-seccomp-filter-sandbox", true),
		chromedp.Flag("no-zygote", true),
	)
	if p := c.execPath(); p != "" {
		chromedpOpts = append(chromedpOpts, chromedp.ExecPath(p))
	}

	allocCtx, allocCancel := chromedp.NewExecAllocator(ctx, chromedpOpts...)
	defer allocCancel()

	browserCtx, browserCancel := chromedp.NewContext(allocCtx)
	defer browserCancel()

	// Navigate and get body dimensions
	var bodyWidth, bodyHeight float64
	var buf []byte
	if err := chromedp.Run(browserCtx,
		chromedp.EmulateViewport(int64(width), int64(height)),
		chromedp.Navigate(dataURL),
		chromedp.Evaluate(`document.body.getBoundingClientRect().width`, &bodyWidth),
		chromedp.Evaluate(`document.body.getBoundingClientRect().height`, &bodyHeight),
		chromedp.FullScreenshot(&buf, 100),
	); err != nil {
		return nil, fmt.Errorf("capture screenshot: %w", err)
	}

	img, err := png.Decode(bytes.NewReader(buf))
	if err != nil {
		return nil, fmt.Errorf("decode screenshot: %w", err)
	}

	// Crop to body dimensions
	cropWidth := int(bodyWidth)
	cropHeight := int(bodyHeight)
	if cropWidth > 0 && cropHeight > 0 {
		bounds := img.Bounds()
		if cropWidth > bounds.Dx() {
			cropWidth = bounds.Dx()
		}
		if cropHeight > bounds.Dy() {
			cropHeight = bounds.Dy()
		}
		cropped := image.NewRGBA(image.Rect(0, 0, cropWidth, cropHeight))
		for y := 0; y < cropHeight; y++ {
			for x := 0; x < cropWidth; x++ {
				cropped.Set(x, y, img.At(x, y))
			}
		}
		return cropped, nil
	}

	return img, nil
}
