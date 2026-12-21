package model

// PeerHardware is one hardware inventory snapshot per device, collected
// out of band (rdcli terminal probe) because the official client sysinfo
// report carries no GPU/disk/display data. Keyed by the RustDesk device
// id rather than peers.row_id: peers can hold duplicate rows and a device
// may be deleted and re-registered, while the id is what the collector
// dials. PeerUuid records which device owned the id at collection time so
// a snapshot left behind by a previous owner can be flagged stale.
type PeerHardware struct {
	Id               uint    `json:"id" gorm:"primaryKey;"`
	PeerId           string  `json:"peer_id" gorm:"default:'';not null;uniqueIndex"`
	PeerUuid         string  `json:"peer_uuid" gorm:"default:'';not null;index"`
	GpuName          string  `json:"gpu_name" gorm:"default:'';not null;"`
	GpuVramBytes     int64   `json:"gpu_vram_bytes" gorm:"default:0;not null;"`
	GpuDriver        string  `json:"gpu_driver" gorm:"default:'';not null;"`
	DisplayMode      string  `json:"display_mode" gorm:"default:'';not null;"`
	DiskSummary      string  `json:"disk_summary" gorm:"default:'';not null;"`
	DiskFreeMinBytes int64   `json:"disk_free_min_bytes" gorm:"default:0;not null;"`
	CFreeBytes       int64   `json:"c_free_bytes" gorm:"default:0;not null;"`
	Motherboard      string  `json:"motherboard" gorm:"default:'';not null;"`
	BiosVersion      string  `json:"bios_version" gorm:"default:'';not null;"`
	RamSummary       string  `json:"ram_summary" gorm:"default:'';not null;"`
	Mac              string  `json:"mac" gorm:"default:'';not null;"`
	OsBuild          string  `json:"os_build" gorm:"default:'';not null;"`
	UptimeHours      float64 `json:"uptime_hours" gorm:"default:0;not null;"`
	// RawJson is the full probe output, kept so the detail view can render
	// everything and new fields need no migration. Omitted from list
	// responses (the list query does not select it).
	RawJson string `json:"raw_json,omitempty" gorm:"type:text;default:'';not null;"`
	// CollectedAt is the probe time, unix seconds. Display mode and free
	// space are snapshots of that moment, so the UI shows it alongside.
	CollectedAt int64  `json:"collected_at" gorm:"default:0;not null;"`
	Status      string `json:"status" gorm:"default:'';not null;"` // ok / failed / unsupported
	Error       string `json:"error" gorm:"default:'';not null;"`
	// Stale is set at read time when the device now holding PeerId has a
	// different uuid than the one inventoried.
	Stale bool `json:"stale" gorm:"-"`
	TimeModel
}

// PeerHardwareView is the human-readable hardware object embedded in peer
// list/detail rows (row.hardware). Key names match what the web console
// renders, in display order; raw byte counts stay on the hardware detail
// endpoint.
type PeerHardwareView struct {
	Gpu         string `json:"gpu,omitempty"`
	GpuVram     string `json:"gpu_vram,omitempty"`
	GpuDriver   string `json:"gpu_driver,omitempty"`
	Disk        string `json:"disk,omitempty"`
	DiskFree    string `json:"disk_free,omitempty"`
	Display     string `json:"display,omitempty"`
	Motherboard string `json:"motherboard,omitempty"`
	Ram         string `json:"ram,omitempty"`
	Mac         string `json:"mac,omitempty"`
	Uptime      string `json:"uptime,omitempty"`
	CollectedAt string `json:"collected_at,omitempty"`
	Status      string `json:"status,omitempty"`
	Stale       bool   `json:"stale,omitempty"`
}
