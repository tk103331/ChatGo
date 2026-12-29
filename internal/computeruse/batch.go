package computeruse

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// BatchAction describes one atomic step inside a batch computer-use execution.
type BatchAction struct {
	Do        string   `json:"do"`
	X         *float64 `json:"x,omitempty"`
	Y         *float64 `json:"y,omitempty"`
	X2        *float64 `json:"x2,omitempty"`
	Y2        *float64 `json:"y2,omitempty"`
	ToX       *float64 `json:"to_x,omitempty"`
	ToY       *float64 `json:"to_y,omitempty"`
	Button    string   `json:"button,omitempty"`
	Count     int      `json:"count,omitempty"`
	Modifiers []string `json:"modifiers,omitempty"`
	Direction string   `json:"direction,omitempty"`
	Delta     int      `json:"delta,omitempty"`
	Pages     *float64 `json:"pages,omitempty"`
	Text      string   `json:"text,omitempty"`
	Key       string   `json:"key,omitempty"`
	Keys      string   `json:"keys,omitempty"`
	Seconds   *float64 `json:"seconds,omitempty"`
	App       string   `json:"app,omitempty"`
}

// BatchStepResult summarizes the outcome of one action in a batch.
type BatchStepResult struct {
	Index  int    `json:"index"`
	Action string `json:"action"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
	Error  string `json:"error,omitempty"`
}

// BatchResult captures the aggregate outcome of ExecuteBatch.
type BatchResult struct {
	Completed int               `json:"completed"`
	Total     int               `json:"total"`
	StoppedBy string            `json:"stopped_by,omitempty"`
	Steps     []BatchStepResult `json:"steps"`
}

// ExecuteBatch runs actions sequentially without requiring a model round-trip
// between steps. If any step fails or is interrupted by user input, remaining
// steps are skipped so subsequent typing never lands in the wrong field.
func (s *Service) ExecuteBatch(ctx context.Context, actions []BatchAction, frame Frame, grid int) (BatchResult, error) {
	res := BatchResult{Total: len(actions), Steps: make([]BatchStepResult, 0, len(actions))}
	if len(actions) == 0 {
		return res, errors.New("actions 列表为空")
	}
	if len(actions) > 32 {
		return res, errors.New("单次批量动作最多 32 步")
	}
	mapPt := func(x, y *float64) (int, int, error) {
		if x == nil || y == nil {
			return 0, 0, errors.New("缺少 x 或 y 坐标")
		}
		gx, gy, err := frame.MapModelPoint(*x, *y, grid)
		if err != nil {
			return 0, 0, err
		}
		return int(math.Round(gx)), int(math.Round(gy)), nil
	}

	for i, a := range actions {
		do := strings.ToLower(strings.TrimSpace(a.Do))
		step := BatchStepResult{Index: i + 1, Action: do}
		var detail string
		var err error

		switch do {
		case "click", "rightclick", "doubleclick":
			x, y, mErr := mapPt(a.X, a.Y)
			if mErr != nil {
				err = mErr
				break
			}
			btn := strings.ToLower(strings.TrimSpace(a.Button))
			count := a.Count
			if do == "rightclick" {
				btn = "right"
			} else if do == "doubleclick" && count < 2 {
				count = 2
			}
			if btn == "" {
				btn = "left"
			}
			if count <= 0 {
				count = 1
			}
			if len(a.Modifiers) > 0 {
				var held []string
				for _, m := range a.Modifiers {
					if hErr := s.Hold(ctx, m); hErr != nil {
						err = hErr
						break
					}
					held = append(held, m)
				}
				if err == nil {
					err = s.clickMulti(ctx, btn, x, y, count)
				}
				for _, m := range slices.Backward(held) {
					_ = s.Release(ctx, m)
				}
			} else {
				err = s.clickMulti(ctx, btn, x, y, count)
			}
			detail = fmt.Sprintf("%s×%d (%d, %d)", btn, count, x, y)

		case "move":
			x, y, mErr := mapPt(a.X, a.Y)
			if mErr != nil {
				err = mErr
				break
			}
			err = s.Move(ctx, x, y)
			detail = fmt.Sprintf("(%d, %d)", x, y)

		case "drag":
			x1, y1, mErr := mapPt(a.X, a.Y)
			if mErr != nil {
				err = mErr
				break
			}
			tx, ty := a.ToX, a.ToY
			if tx == nil {
				tx = a.X2
			}
			if ty == nil {
				ty = a.Y2
			}
			x2, y2, mErr := mapPt(tx, ty)
			if mErr != nil {
				err = mErr
				break
			}
			err = s.Drag(ctx, x1, y1, x2, y2)
			detail = fmt.Sprintf("(%d,%d)->(%d,%d)", x1, y1, x2, y2)

		case "scroll":
			if a.X != nil && a.Y != nil {
				x, y, mErr := mapPt(a.X, a.Y)
				if mErr != nil {
					err = mErr
					break
				}
				if err = s.Move(ctx, x, y); err != nil {
					break
				}
			}
			dx, dy := 0, a.Delta
			if dir := strings.ToLower(strings.TrimSpace(a.Direction)); dir != "" {
				pages := 0.5
				if a.Pages != nil {
					pages = min(max(*a.Pages, 0.05), 10)
				}
				h := 600.0
				if frame.Valid() {
					h = frame.Display.H
				}
				px := int(math.Round(pages * h))
				switch dir {
				case "down":
					dy = px
				case "up":
					dy = -px
				case "right":
					dx = px
				case "left":
					dx = -px
				default:
					err = fmt.Errorf("不支持的滚动方向: %s", a.Direction)
				}
			}
			if err == nil {
				if dx != 0 {
					err = s.ScrollXY(ctx, dx, dy)
				} else {
					err = s.Scroll(ctx, dy)
				}
			}
			detail = fmt.Sprintf("dx=%d dy=%d", dx, dy)

		case "type":
			err = s.Type(ctx, a.Text)
			detail = fmt.Sprintf("%d chars", len([]rune(a.Text)))

		case "key":
			combo := strings.TrimSpace(a.Key)
			if combo == "" {
				combo = strings.TrimSpace(a.Keys)
			}
			if a.Seconds != nil && *a.Seconds > 0 {
				dur := time.Duration(min(max(*a.Seconds, 0.05), 10) * float64(time.Second))
				if err = s.Hold(ctx, combo); err == nil {
					err = sleepContext(ctx, dur)
					_ = s.Release(ctx, combo)
				}
				detail = fmt.Sprintf("hold %s %.2fs", combo, dur.Seconds())
			} else {
				times := min(max(a.Count, 1), 20)
				for n := 0; n < times && err == nil; n++ {
					err = s.Key(ctx, combo)
				}
				detail = fmt.Sprintf("%s×%d", combo, times)
			}

		case "hold":
			k := strings.TrimSpace(a.Key)
			if k == "" {
				k = strings.TrimSpace(a.Keys)
			}
			err = s.Hold(ctx, k)
			detail = k

		case "release":
			k := strings.TrimSpace(a.Key)
			if k == "" {
				k = strings.TrimSpace(a.Keys)
			}
			err = s.Release(ctx, k)
			detail = k

		case "wait":
			sec := 0.5
			if a.Seconds != nil {
				sec = min(max(*a.Seconds, 0.05), 10)
			}
			dur := time.Duration(sec * float64(time.Second))
			err = sleepContext(ctx, dur)
			detail = fmt.Sprintf("%.2fs", sec)

		case "activate":
			err = s.Activate(ctx, a.App)
			detail = a.App

		default:
			err = fmt.Errorf("不支持的批量动作 %q", a.Do)
		}

		if err != nil {
			step.Error = err.Error()
			res.Steps = append(res.Steps, step)
			if errors.Is(err, ErrUserTakeover) {
				res.StoppedBy = "user_takeover"
			} else {
				res.StoppedBy = "error"
			}
			return res, err
		}
		step.OK = true
		step.Detail = detail
		res.Steps = append(res.Steps, step)
		res.Completed++
	}
	return res, nil
}

func (s *Service) clickMulti(ctx context.Context, button string, x, y, count int) error {
	switch {
	case button == "right":
		return s.RightClick(ctx, x, y)
	case count == 2 && button == "left":
		return s.DoubleClick(ctx, x, y)
	case count == 1 && button == "left":
		return s.Click(ctx, x, y)
	}
	for i := 0; i < count; i++ {
		if err := s.Click(ctx, x, y); err != nil {
			return err
		}
		if i < count-1 {
			if err := sleepContext(ctx, 60*time.Millisecond); err != nil {
				return err
			}
		}
	}
	return nil
}

func sleepContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
