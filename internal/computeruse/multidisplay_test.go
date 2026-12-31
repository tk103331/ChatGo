package computeruse

import (
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"runtime"
	"strings"
	"testing"
)

func TestMultiDisplayNormalizeAndResolve(t *testing.T) {
	raw := []Display{
		{ID: 200, Name: "DELL Left", Main: false, Rect: Rect{X: -1920, Y: 0, W: 1920, H: 1080}},
		{ID: 100, Name: "Built-in Retina", Main: true, Rect: Rect{X: 0, Y: 0, W: 1728, H: 1117}},
		{ID: 300, Name: "LG Right", Main: false, Rect: Rect{X: 1728, Y: -200, W: 2560, H: 1440}},
	}
	ds := NormalizeDisplays(raw)
	if len(ds) != 3 {
		t.Fatalf("len=%d, want 3", len(ds))
	}
	if !ds[0].Main || ds[0].Index != 1 || ds[0].ID != 100 {
		t.Fatalf("main display not normalized first: %+v", ds[0])
	}
	if ds[1].Index != 2 || ds[2].Index != 3 {
		t.Fatalf("secondary indices wrong: %+v", ds)
	}

	u, ok := UnionRect(ds)
	if !ok {
		t.Fatal("UnionRect failed")
	}
	if u != (Rect{X: -1920, Y: -200, W: 1920 + 1728 + 2560, H: 1440}) {
		t.Fatalf("UnionRect = %+v", u)
	}

	cursorOnLeft := [2]float64{-500, 500}
	activeOnRight := Rect{X: 1900, Y: 100, W: 800, H: 600}

	cases := []struct {
		sel     string
		wantIdx int
		wantAll bool
	}{
		{"", 1, false},
		{"main", 1, false},
		{"1", 1, false},
		{"2", 2, false},
		{"#3", 3, false},
		{"300", 3, false},
		{"lg", 3, false},
		{"left", 2, false},
		{"right", 3, false},
		{"top", 3, false},
		{"cursor", 2, false},
		{"active", 3, false},
		{"all", 0, true},
	}
	for _, tc := range cases {
		d, all, err := ResolveDisplay(ds, tc.sel, &cursorOnLeft, &activeOnRight)
		if err != nil {
			t.Fatalf("ResolveDisplay(%q) error: %v", tc.sel, err)
		}
		if all != tc.wantAll {
			t.Fatalf("ResolveDisplay(%q) all=%v, want %v", tc.sel, all, tc.wantAll)
		}
		if !all && d.Index != tc.wantIdx {
			t.Fatalf("ResolveDisplay(%q) index=%d, want %d (display=%+v)", tc.sel, d.Index, tc.wantIdx, d)
		}
	}

	if _, _, err := ResolveDisplay(ds, "9", nil, nil); err == nil {
		t.Fatal("expected error for unknown display index")
	}
	if _, _, err := ResolveDisplay(ds, "nonexistent", nil, nil); err == nil {
		t.Fatal("expected error for unknown display name")
	}
}

func TestNegativeCoordMappingAndToolFormatting(t *testing.T) {
	// Secondary monitor located to the left of main display (negative X).
	f := Frame{
		Width:        1280,
		Height:       720,
		Display:      Rect{X: -1920, Y: 0, W: 1920, H: 1080},
		DisplayIndex: 2,
		DisplayName:  "Left Monitor",
	}
	gx, gy, err := f.MapModelPoint(500, 500, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(gx-(-960)) > 0.01 || math.Abs(gy-540) > 0.01 {
		t.Fatalf("mapped = (%.2f, %.2f), want (-960, 540)", gx, gy)
	}
	if got := cliclickPoint(-960, 540); got != "=-960,540" {
		t.Fatalf("cliclickPoint(-960, 540) = %q, want =-960,540", got)
	}
	if got := cliclickPoint(100, 200); got != "100,200" {
		t.Fatalf("cliclickPoint(100, 200) = %q, want 100,200", got)
	}
	if got := strings.Join(xdotoolMouseMoveArgs(-10, 20, "click", "1"), " "); got != "mousemove -- -10 20 click 1" {
		t.Fatalf("xdotoolMouseMoveArgs = %q", got)
	}
	if desc := f.Describe(1000); !strings.Contains(desc, "屏幕 #2") || !strings.Contains(desc, "-1920,0") {
		t.Fatalf("Frame.Describe = %q", desc)
	}
}

func TestParseXrandrAndWindowsDisplays(t *testing.T) {
	xrandrOut := `Screen 0: minimum 320 x 200, current 4480 x 1440, maximum 16384 x 16384
HDMI-1 connected 1920x1080+2560+180 (normal left inverted right x axis y axis) 527mm x 296mm
DP-1 connected primary 2560x1440+0+0 (normal left inverted right x axis y axis) 597mm x 336mm
DP-2 disconnected (normal left inverted right x axis y axis)
`
	xds := parseXrandrDisplays(xrandrOut)
	if len(xds) != 2 {
		t.Fatalf("xrandr len=%d, want 2 (%+v)", len(xds), xds)
	}
	if xds[0].Name != "DP-1" || !xds[0].Main || xds[0].W != 2560 {
		t.Fatalf("xrandr main=%+v", xds[0])
	}
	if xds[1].Name != "HDMI-1" || xds[1].X != 2560 || xds[1].Y != 180 {
		t.Fatalf("xrandr secondary=%+v", xds[1])
	}

	winOut := "False\t\\\\.\\DISPLAY2\t-1920\t0\t1920\t1080\r\nTrue\t\\\\.\\DISPLAY1\t0\t0\t2560\t1440\r\n"
	wds := parseWindowsDisplays(winOut)
	if len(wds) != 2 {
		t.Fatalf("windows len=%d, want 2", len(wds))
	}
	if !wds[0].Main || wds[0].Name != `\\.\DISPLAY1` || wds[1].X != -1920 {
		t.Fatalf("windows displays=%+v", wds)
	}
}

func TestStitchDisplaysMixedDPIAndCropRect(t *testing.T) {
	// Left display 1x (red), right main display 2x Retina (blue).
	dLeft := Display{Index: 2, Name: "Left", Rect: Rect{X: -1000, Y: 0, W: 1000, H: 500}}
	dMain := Display{Index: 1, Main: true, Name: "Main", Rect: Rect{X: 0, Y: 0, W: 1000, H: 500}}
	ds := NormalizeDisplays([]Display{dMain, dLeft})
	union, ok := UnionRect(ds)
	if !ok {
		t.Fatal("union failed")
	}

	imgLeft := solidRGBA(1000, 500, color.RGBA{220, 20, 20, 255})
	imgMain := solidRGBA(2000, 1000, color.RGBA{20, 40, 220, 255})
	stitched, err := StitchDisplays([]DisplayCapture{
		{Display: ds[0], Image: imgMain},
		{Display: ds[1], Image: imgLeft},
	}, union, 1000)
	if err != nil {
		t.Fatal(err)
	}
	b := stitched.Bounds()
	if b.Dx() != 1000 || b.Dy() != 250 {
		t.Fatalf("stitched size = %dx%d, want 1000x250", b.Dx(), b.Dy())
	}
	// Left half should be red, right half should be blue.
	rL, _, bL, _ := stitched.At(250, 125).RGBA()
	rR, _, bR, _ := stitched.At(750, 125).RGBA()
	if rL>>8 < 200 || bL>>8 > 40 {
		t.Fatalf("left pixel = (%d,%d), want red", rL>>8, bL>>8)
	}
	if bR>>8 < 200 || rR>>8 > 40 {
		t.Fatalf("right pixel = (%d,%d), want blue", rR>>8, bR>>8)
	}

	// Verify Frame mapping on the stitched image maps back to exact global coords.
	f := Frame{Width: b.Dx(), Height: b.Dy(), Display: union, AllDisplays: true}
	gx, gy, err := f.MapModelPoint(250, 125, 0)
	if err != nil || math.Abs(gx-(-500)) > 1 || math.Abs(gy-250) > 1 {
		t.Fatalf("stitched left center = (%.1f, %.1f), err=%v, want (-500, 250)", gx, gy, err)
	}

	// Verify CropRect extracts only the right display cleanly.
	cropped, err := CropRect(stitched, union, ds[0].Rect)
	if err != nil {
		t.Fatal(err)
	}
	if cropped.Bounds().Dx() != 500 || cropped.Bounds().Dy() != 250 {
		t.Fatalf("cropped size = %dx%d, want 500x250", cropped.Bounds().Dx(), cropped.Bounds().Dy())
	}
	_, _, bC, _ := cropped.At(250, 125).RGBA()
	if bC>>8 < 200 {
		t.Fatalf("cropped center blue=%d, want >=200", bC>>8)
	}
}

func TestScreenshotForDisplayAndBatchCrossDisplayAndMaxSteps(t *testing.T) {
	ds := []Display{
		{ID: 10, Main: true, Name: "Main", Rect: Rect{X: 0, Y: 0, W: 1600, H: 900}},
		{ID: 20, Main: false, Name: "Ext", Rect: Rect{X: 1600, Y: 0, W: 2000, H: 1000}},
	}
	var cmds [][]string
	svc := &Service{
		MaxBatchSteps: 2,
		MaxPerMinute:  100,
		DisplaysFn:    func() []Display { return ds },
		Run: func(ctx context.Context, name string, args ...string) (string, error) {
			cmds = append(cmds, append([]string{name}, args...))
			if name == "screencapture" || name == "powershell" || name == "gnome-screenshot" || name == "scrot" || name == "import" {
				outPath := args[len(args)-1]
				if name == "powershell" {
					// Extract path inside Save('...')
					if idx := strings.LastIndex(outPath, "Save('"); idx >= 0 {
						rest := outPath[idx+len("Save('"):]
						if end := strings.Index(rest, "'"); end >= 0 {
							outPath = rest[:end]
						}
					}
				}
				f, err := os.Create(outPath)
				if err != nil {
					return "", err
				}
				_ = png.Encode(f, solidRGBA(200, 100, color.RGBA{30, 120, 210, 255}))
				_ = f.Close()
			}
			return "", nil
		},
	}

	// Capture secondary display.
	res, err := svc.ScreenshotForDisplay(context.Background(), t.TempDir(), "2")
	if err != nil {
		t.Fatalf("ScreenshotForDisplay(2) failed: %v", err)
	}
	if res.DisplayInfo == nil || res.DisplayInfo.Index != 2 || res.Display.X != 1600 {
		t.Fatalf("res = %+v", res)
	}
	if runtime.GOOS == "darwin" {
		joined := strings.Join(cmds[len(cmds)-1], " ")
		if !strings.Contains(joined, "-D 2") {
			t.Fatalf("expected darwin screencapture -D 2, got %q", joined)
		}
	}

	// Capture all displays stitched.
	resAll, err := svc.ScreenshotForDisplay(context.Background(), t.TempDir(), "all")
	if err != nil {
		t.Fatalf("ScreenshotForDisplay(all) failed: %v", err)
	}
	if !resAll.AllDisplays || resAll.Display.W != 3600 {
		t.Fatalf("resAll = %+v", resAll)
	}

	// Enforce configurable MaxBatchSteps (set to 2 above).
	x, y := 500.0, 500.0
	if _, err := svc.ExecuteBatch(context.Background(), []BatchAction{
		{Do: "click", X: &x, Y: &y},
		{Do: "click", X: &x, Y: &y},
		{Do: "click", X: &x, Y: &y},
	}, Frame{}, 1000); err == nil || !strings.Contains(err.Error(), "最多 2 步") {
		t.Fatalf("expected MaxBatchSteps=2 error, got %v", err)
	}

	// Batch with per-step display override maps step 1 onto display 1 and step 2 onto display 2.
	cmds = nil
	var acts []BatchAction
	if err := json.Unmarshal([]byte(`[
		{"do":"click","display":1,"x":500,"y":500},
		{"do":"click","display":2,"x":500,"y":500}
	]`), &acts); err != nil {
		t.Fatal(err)
	}
	bRes, err := svc.ExecuteBatch(context.Background(), acts, Frame{}, 1000)
	if err != nil || bRes.Completed != 2 {
		t.Fatalf("cross-display batch failed: res=%+v err=%v", bRes, err)
	}
	// Step 1 center of 1600x900@(0,0) = (800, 450); step 2 center of 2000x1000@(1600,0) = (2600, 500).
	if !strings.Contains(bRes.Steps[0].Detail, "(800, 450)") || !strings.Contains(bRes.Steps[1].Detail, "(2600, 500)") {
		t.Fatalf("unexpected mapped details: %+v", bRes.Steps)
	}
}

func solidRGBA(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}
