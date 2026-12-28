package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

func (c *Collector) GetSmart(force bool) SmartReport {
	c.mu.RLock()
	histCopy := make([]SmartHistoryPoint, len(c.smartHistory))
	copy(histCopy, c.smartHistory)
	c.mu.RUnlock()

	if runtime.GOOS != "linux" {
		rep := demoSmart()
		rep.History = histCopy
		return rep
	}

	c.mu.RLock()
	if !force && time.Now().Before(c.smartExpiry) && c.smartCache.Device != "" {
		res := c.smartCache
		res.History = histCopy
		c.mu.RUnlock()
		return res
	}
	c.mu.RUnlock()

	rep := SmartReport{
		CheckedAt: time.Now(),
		Device:    c.cfg.SmartDevice,
		History:   histCopy,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "smartctl", "-a", "-j", "-d", "sat", c.cfg.SmartDevice).Output()
	if len(out) == 0 {
		if err != nil {
			rep.Error = err.Error()
		}
		return rep
	}

	var parsed struct {
		ModelName    string `json:"model_name"`
		SerialNumber string `json:"serial_number"`
		RotationRate int    `json:"rotation_rate"`
		UserCapacity struct {
			Bytes uint64 `json:"bytes"`
		} `json:"user_capacity"`
		SmartStatus struct {
			Passed bool `json:"passed"`
		} `json:"smart_status"`
		Temperature struct {
			Current int `json:"current"`
		} `json:"temperature"`
		PowerOnTime struct {
			Hours int64 `json:"hours"`
		} `json:"power_on_time"`
		PowerCycleCount  int64 `json:"power_cycle_count"`
		AtaSmartErrorLog struct {
			Summary struct {
				Count int `json:"count"`
			} `json:"summary"`
		} `json:"ata_smart_error_log"`
		AtaSmartAttributes struct {
			Table []struct {
				ID     int    `json:"id"`
				Name   string `json:"name"`
				Value  int    `json:"value"`
				Worst  int    `json:"worst"`
				Thresh int    `json:"thresh"`
				Raw    struct {
					Value  int64  `json:"value"`
					String string `json:"string"`
				} `json:"raw"`
			} `json:"table"`
		} `json:"ata_smart_attributes"`
		AtaSmartData struct {
			SelfTest struct {
				Status struct {
					Value            int    `json:"value"`
					String           string `json:"string"`
					RemainingPercent int    `json:"remaining_percent"`
				} `json:"status"`
			} `json:"self_test"`
		} `json:"ata_smart_data"`
		AtaSmartSelfTestLog struct {
			Standard struct {
				Table []struct {
					Type struct {
						String string `json:"string"`
					} `json:"type"`
					Status struct {
						String           string `json:"string"`
						RemainingPercent int    `json:"remaining_percent"`
					} `json:"status"`
					LifetimeHours int `json:"lifetime_hours"`
				} `json:"table"`
			} `json:"standard"`
		} `json:"ata_smart_self_test_log"`
	}

	if jsonErr := json.Unmarshal(out, &parsed); jsonErr != nil {
		rep.Error = jsonErr.Error()
		return rep
	}

	rep.Model = parsed.ModelName
	rep.Serial = parsed.SerialNumber
	rep.CapacityB = parsed.UserCapacity.Bytes
	rep.RPM = parsed.RotationRate
	rep.Passed = parsed.SmartStatus.Passed
	rep.TempC = parsed.Temperature.Current
	rep.PowerOnHrs = parsed.PowerOnTime.Hours
	rep.PowerCycles = parsed.PowerCycleCount
	rep.ErrorCount = parsed.AtaSmartErrorLog.Summary.Count

	for _, a := range parsed.AtaSmartAttributes.Table {
		sev, note := classifySmartAttr(a.Name, a.Raw.Value)
		rep.Attributes = append(rep.Attributes, SmartAttribute{
			ID:        a.ID,
			Name:      a.Name,
			Value:     a.Value,
			Worst:     a.Worst,
			Threshold: a.Thresh,
			RawValue:  a.Raw.Value,
			RawString: a.Raw.String,
			Severity:  sev,
			Note:      note,
		})
	}
	for i, t := range parsed.AtaSmartSelfTestLog.Standard.Table {
		rep.SelfTests = append(rep.SelfTests, SelfTestEntry{
			Num:         i + 1,
			Description: t.Type.String,
			Status:      t.Status.String,
			Remaining:   t.Status.RemainingPercent,
			LifetimeHrs: t.LifetimeHours,
		})
	}

	stStatus := parsed.AtaSmartData.SelfTest.Status
	if stStatus.Value >= 240 && stStatus.Value <= 255 || strings.Contains(strings.ToLower(stStatus.String), "in progress") {
		rep.ActiveTest = &SmartActiveTest{
			Running:   true,
			Status:    stStatus.String,
			Remaining: stStatus.RemainingPercent,
		}
	}

	c.mu.Lock()
	c.smartCache = rep
	c.smartExpiry = time.Now().Add(60 * time.Second)
	c.mu.Unlock()
	return rep
}

func (c *Collector) StartSmartTest(kind string) error {
	if kind != "short" && kind != "long" {
		return fmt.Errorf("invalid self-test type (use 'short' or 'long')")
	}
	if runtime.GOOS != "linux" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "smartctl", "-t", kind, "-d", "sat", c.cfg.SmartDevice).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s", strings.TrimSpace(string(out)))
	}
	c.mu.Lock()
	c.smartExpiry = time.Time{}
	c.mu.Unlock()
	return nil
}

func (c *Collector) AbortSmartTest() error {
	if runtime.GOOS != "linux" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "smartctl", "-X", "-d", "sat", c.cfg.SmartDevice).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s", strings.TrimSpace(string(out)))
	}
	c.mu.Lock()
	c.smartExpiry = time.Time{}
	c.mu.Unlock()
	return nil
}

func classifySmartAttr(name string, raw int64) (string, string) {
	switch name {
	case "Reallocated_Sector_Ct", "Current_Pending_Sector", "Offline_Uncorrectable", "Reallocated_Event_Count", "Spin_Retry_Count":
		if raw > 0 {
			return "warn", "Needs attention: bad-sector indicator increased"
		}
		return "ok", "Healthy (0 errors)"
	case "Load_Cycle_Count":
		if raw > 50000 {
			return "watch", "High head park count (common on WD Blue Mobile); monitor trend"
		}
		return "ok", ""
	case "Start_Stop_Count":
		if raw > 20000 {
			return "watch", "Elevated spindle start/stop cycle count"
		}
		return "ok", ""
	case "Temperature_Celsius":
		if raw >= 48 {
			return "warn", "HDD temperature is high"
		}
		if raw >= 42 {
			return "watch", "Warm; verify airflow"
		}
		return "ok", "Safe temperature"
	default:
		return "ok", ""
	}
}
