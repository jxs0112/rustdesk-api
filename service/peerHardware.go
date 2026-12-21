package service

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/model"
)

// Hardware probe output (hardware-inventory.ps1, schema 1). Only the
// fields flattened into peer_hardware are typed here; the full document
// is stored verbatim in raw_json.
type hardwareProbe struct {
	CollectedAt string `json:"collected_at"`
	Os          struct {
		Build       string  `json:"build"`
		UptimeHours float64 `json:"uptime_hours"`
	} `json:"os"`
	Motherboard struct {
		Manufacturer string `json:"manufacturer"`
		Product      string `json:"product"`
	} `json:"motherboard"`
	Bios struct {
		Version string `json:"version"`
	} `json:"bios"`
	RamSticks []struct {
		Slot          string `json:"slot"`
		CapacityBytes int64  `json:"capacity_bytes"`
		SpeedMhz      int    `json:"speed_mhz"`
		Part          string `json:"part"`
	} `json:"ram_sticks"`
	Gpus []struct {
		Name          string `json:"name"`
		VramBytes     int64  `json:"vram_bytes"`
		DriverVersion string `json:"driver_version"`
		Resolution    string `json:"resolution"`
		RefreshHz     *int   `json:"refresh_hz"`
	} `json:"gpus"`
	Disks []struct {
		Model     string `json:"model"`
		SizeBytes int64  `json:"size_bytes"`
	} `json:"disks"`
	Volumes []struct {
		Drive     string `json:"drive"`
		SizeBytes int64  `json:"size_bytes"`
		FreeBytes int64  `json:"free_bytes"`
	} `json:"volumes"`
	Nics []struct {
		Name      string `json:"name"`
		Mac       string `json:"mac"`
		Connected bool   `json:"connected"`
	} `json:"nics"`
}

func isVirtualGpu(name string) bool {
	n := strings.ToLower(name)
	for _, k := range []string{"virtual", "todesk", "microsoft basic", "remote display", "idd", "spacedesk", "parsec"} {
		if strings.Contains(n, k) {
			return true
		}
	}
	return false
}

func gbString(b int64) string {
	if b <= 0 {
		return ""
	}
	gb := float64(b) / (1 << 30)
	if gb >= 100 {
		return fmt.Sprintf("%.0fGB", gb)
	}
	return fmt.Sprintf("%.1fGB", gb)
}

// FlattenHardware derives the list columns from a probe document.
func FlattenHardware(h *model.PeerHardware, raw []byte) error {
	var p hardwareProbe
	if err := json.Unmarshal(raw, &p); err != nil {
		return err
	}
	h.RawJson = string(raw)
	if t, err := time.Parse(time.RFC3339, p.CollectedAt); err == nil {
		h.CollectedAt = t.Unix()
	}
	h.OsBuild = p.Os.Build
	h.UptimeHours = p.Os.UptimeHours
	h.Motherboard = strings.TrimSpace(p.Motherboard.Product)
	if h.Motherboard == "" {
		h.Motherboard = strings.TrimSpace(p.Motherboard.Manufacturer)
	}
	h.BiosVersion = p.Bios.Version

	// Main GPU: most VRAM among physical adapters.
	best := -1
	for i, g := range p.Gpus {
		if isVirtualGpu(g.Name) {
			continue
		}
		if best < 0 || g.VramBytes > p.Gpus[best].VramBytes {
			best = i
		}
	}
	if best < 0 && len(p.Gpus) > 0 {
		best = 0
	}
	if best >= 0 {
		g := p.Gpus[best]
		h.GpuName = g.Name
		h.GpuVramBytes = g.VramBytes
		h.GpuDriver = g.DriverVersion
		if g.Resolution != "" {
			h.DisplayMode = g.Resolution
			if g.RefreshHz != nil && *g.RefreshHz > 0 {
				h.DisplayMode += fmt.Sprintf("@%d", *g.RefreshHz)
			}
		}
	}
	if h.DisplayMode == "" {
		for _, g := range p.Gpus {
			if g.Resolution != "" && !isVirtualGpu(g.Name) {
				h.DisplayMode = g.Resolution
				if g.RefreshHz != nil && *g.RefreshHz > 0 {
					h.DisplayMode += fmt.Sprintf("@%d", *g.RefreshHz)
				}
				break
			}
		}
	}

	if len(p.Disks) > 0 {
		h.DiskSummary = strings.TrimSpace(p.Disks[0].Model)
		if len(p.Disks) > 1 {
			h.DiskSummary += fmt.Sprintf(" +%d", len(p.Disks)-1)
		}
	}
	h.DiskFreeMinBytes = 0
	for _, v := range p.Volumes {
		if v.SizeBytes <= 0 {
			continue
		}
		if h.DiskFreeMinBytes == 0 || v.FreeBytes < h.DiskFreeMinBytes {
			h.DiskFreeMinBytes = v.FreeBytes
		}
		if strings.EqualFold(v.Drive, "C:") {
			h.CFreeBytes = v.FreeBytes
		}
	}

	if len(p.RamSticks) > 0 {
		first := p.RamSticks[0]
		same := true
		var total int64
		for _, s := range p.RamSticks {
			total += s.CapacityBytes
			if s.CapacityBytes != first.CapacityBytes || s.SpeedMhz != first.SpeedMhz {
				same = false
			}
		}
		kind := ""
		for _, k := range []string{"DDR5", "DDR4", "DDR3"} {
			if strings.Contains(strings.ToUpper(first.Slot+" "+first.Part), k) {
				kind = k
				break
			}
		}
		if same {
			h.RamSummary = fmt.Sprintf("%sGBx%d", trimFloat(float64(first.CapacityBytes)/(1<<30)), len(p.RamSticks))
		} else {
			h.RamSummary = gbString(total)
		}
		if kind != "" && first.SpeedMhz > 0 {
			h.RamSummary += fmt.Sprintf(" %s-%d", kind, first.SpeedMhz)
		} else if first.SpeedMhz > 0 {
			h.RamSummary += fmt.Sprintf(" %dMHz", first.SpeedMhz)
		}
	}

	// MAC of the connected physical NIC, else the first one.
	for _, n := range p.Nics {
		if n.Connected && n.Mac != "" && !strings.Contains(strings.ToLower(n.Name), "bluetooth") {
			h.Mac = n.Mac
			break
		}
	}
	if h.Mac == "" && len(p.Nics) > 0 {
		h.Mac = p.Nics[0].Mac
	}
	return nil
}

func trimFloat(f float64) string {
	if f == math.Trunc(f) {
		return fmt.Sprintf("%.0f", f)
	}
	return fmt.Sprintf("%.1f", f)
}

// HardwareView renders a stored snapshot as the human-readable object the
// console shows in peer rows.
func HardwareView(h *model.PeerHardware) *model.PeerHardwareView {
	if h == nil || h.Id == 0 {
		return nil
	}
	v := &model.PeerHardwareView{
		Gpu: h.GpuName, GpuDriver: h.GpuDriver, Disk: h.DiskSummary,
		Display: h.DisplayMode, Motherboard: h.Motherboard, Ram: h.RamSummary,
		Mac: h.Mac, Status: h.Status, Stale: h.Stale,
	}
	if h.GpuVramBytes > 0 {
		v.GpuVram = gbString(h.GpuVramBytes)
	}
	if h.CFreeBytes > 0 {
		v.DiskFree = "C: " + gbString(h.CFreeBytes)
	} else if h.DiskFreeMinBytes > 0 {
		v.DiskFree = gbString(h.DiskFreeMinBytes)
	}
	if h.UptimeHours > 0 {
		v.Uptime = fmt.Sprintf("%.1fh", h.UptimeHours)
	}
	if h.CollectedAt > 0 {
		v.CollectedAt = time.Unix(h.CollectedAt, 0).Local().Format("2006-01-02 15:04")
	}
	return v
}

func (ps *PeerService) HardwareByPeerId(peerId string) *model.PeerHardware {
	h := &model.PeerHardware{}
	DB.Where("peer_id = ?", peerId).First(h)
	return h
}

// UpsertHardware stores one snapshot per device id. A failed probe keeps
// the previous hardware data and only records the failure, so a machine
// that was offline for a round does not lose its last known hardware.
func (ps *PeerService) UpsertHardware(in *model.PeerHardware) error {
	ex := ps.HardwareByPeerId(in.PeerId)
	if ex.Id == 0 {
		return DB.Create(in).Error
	}
	if in.Status != "ok" {
		// CollectedAt stays at the last successful probe: it timestamps
		// the hardware data being shown, not the failed attempt.
		ex.Status = in.Status
		ex.Error = in.Error
		return DB.Save(ex).Error
	}
	in.Id = ex.Id
	in.CreatedAt = ex.CreatedAt
	return DB.Save(in).Error
}

// AttachHardware fills row.hardware for a page of peers in one query.
// raw_json is not selected here; the detail endpoint serves it.
func (ps *PeerService) AttachHardware(peers []*model.Peer) {
	if len(peers) == 0 {
		return
	}
	ids := make([]string, 0, len(peers))
	seen := map[string]bool{}
	for _, p := range peers {
		if p.Id != "" && !seen[p.Id] {
			seen[p.Id] = true
			ids = append(ids, p.Id)
		}
	}
	if len(ids) == 0 {
		return
	}
	var rows []*model.PeerHardware
	DB.Omit("raw_json").Where("peer_id in (?)", ids).Find(&rows)
	byId := map[string]*model.PeerHardware{}
	for _, r := range rows {
		byId[r.PeerId] = r
	}
	for _, p := range peers {
		if h, ok := byId[p.Id]; ok {
			h.Stale = h.PeerUuid != "" && p.Uuid != "" && h.PeerUuid != p.Uuid
			p.Hardware = HardwareView(h)
		}
	}
}
