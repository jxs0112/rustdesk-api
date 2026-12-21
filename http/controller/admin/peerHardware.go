package admin

import (
	"encoding/json"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
)

// Hardware inventory endpoints. Both sit behind BackendUserAuth +
// AdminPrivilege (see PeerBind): the collector submits with an admin
// api-token, and no unauthenticated write path is opened for this.

type peerHardwareForm struct {
	PeerId   string          `json:"peer_id"`
	Status   string          `json:"status"` // ok / failed / unsupported
	Error    string          `json:"error"`
	Hardware json.RawMessage `json:"hardware"`
}

// HardwareUpsert accepts one probe snapshot for a registered device.
// Body: {"peer_id":"257714731","status":"ok","hardware":{...probe json...}}
// A failed/unsupported report may omit hardware; the previous snapshot
// is kept and only the status is recorded.
func (ct *Peer) HardwareUpsert(c *gin.Context) {
	f := &peerHardwareForm{}
	if err := c.ShouldBindJSON(f); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	if f.PeerId == "" {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	if len(f.Hardware) > 256*1024 {
		response.Fail(c, 101, "hardware payload too large")
		return
	}
	peer := service.AllService.PeerService.FindById(f.PeerId)
	if peer.RowId == 0 {
		// Inventory only ever dials registered devices; an unknown id is
		// a collector bug, and storing it would let the table fill with
		// orphans that later attach to a different machine reusing the id.
		response.Fail(c, 101, response.TranslateMsg(c, "ItemNotFound"))
		return
	}
	status := f.Status
	if status == "" {
		status = "ok"
	}
	if status != "ok" && status != "failed" && status != "unsupported" {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	h := &model.PeerHardware{
		PeerId: f.PeerId, PeerUuid: peer.Uuid, Status: status, Error: f.Error,
		CollectedAt: time.Now().Unix(),
	}
	if status == "ok" {
		if len(f.Hardware) == 0 {
			response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
			return
		}
		if err := service.FlattenHardware(h, f.Hardware); err != nil {
			response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
			return
		}
		h.Error = ""
	}
	if err := service.AllService.PeerService.UpsertHardware(h); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed")+err.Error())
		return
	}
	response.Success(c, service.HardwareView(service.AllService.PeerService.HardwareByPeerId(f.PeerId)))
}

// HardwareDetail returns the full stored snapshot, raw_json included.
// GET /api/admin/peer/hardware?peer_id=257714731
func (ct *Peer) HardwareDetail(c *gin.Context) {
	peerId := c.Query("peer_id")
	if peerId == "" {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	h := service.AllService.PeerService.HardwareByPeerId(peerId)
	if h.Id == 0 {
		response.Fail(c, 101, response.TranslateMsg(c, "ItemNotFound"))
		return
	}
	if peer := service.AllService.PeerService.FindById(peerId); peer.RowId > 0 {
		h.Stale = h.PeerUuid != "" && peer.Uuid != "" && h.PeerUuid != peer.Uuid
	}
	response.Success(c, h)
}
