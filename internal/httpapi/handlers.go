package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"

	"task134-irrigate/internal/service"
)

// ---- Reservoirs ----

func (h *handlers) createReservoir(w http.ResponseWriter, r *http.Request) {
	var in service.ReservoirInput
	if !readJSON(w, r, &in) {
		return
	}
	out, err := h.svc.CreateReservoir(r.Context(), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, out)
}

func (h *handlers) listReservoirs(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListReservoirs(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, out)
}

func (h *handlers) getReservoir(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.GetReservoir(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, out)
}

func (h *handlers) setReservoirInflow(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Inflow int64 `json:"inflow"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	out, err := h.svc.SetReservoirInflow(r.Context(), r.PathValue("id"), in.Inflow)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, out)
}

// ---- Reaches ----

func (h *handlers) addReach(w http.ResponseWriter, r *http.Request) {
	var in service.ReachInput
	if !readJSON(w, r, &in) {
		return
	}
	out, err := h.svc.AddReach(r.Context(), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, out)
}

func (h *handlers) listReaches(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListReaches(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, out)
}

// ---- Gates ----

func (h *handlers) addGate(w http.ResponseWriter, r *http.Request) {
	var in service.GateInput
	if !readJSON(w, r, &in) {
		return
	}
	out, err := h.svc.AddGate(r.Context(), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, out)
}

func (h *handlers) listGates(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListGates(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, out)
}

func (h *handlers) getGate(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.GetGate(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, out)
}

func (h *handlers) gateSchedules(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.GateSchedules(r.Context(), r.PathValue("id"), "")
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, out)
}

// ---- Turnouts ----

func (h *handlers) addTurnout(w http.ResponseWriter, r *http.Request) {
	var in service.TurnoutInput
	if !readJSON(w, r, &in) {
		return
	}
	out, err := h.svc.AddTurnout(r.Context(), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, out)
}

func (h *handlers) listTurnouts(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListTurnouts(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, out)
}

// ---- Water rights ----

func (h *handlers) registerWaterRight(w http.ResponseWriter, r *http.Request) {
	var in service.WaterRightInput
	if !readJSON(w, r, &in) {
		return
	}
	out, err := h.svc.RegisterWaterRight(r.Context(), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, out)
}

func (h *handlers) listWaterRights(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListWaterRights(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, out)
}

func (h *handlers) getWaterRight(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.GetWaterRight(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, out)
}

// ---- Delivery requests ----

func (h *handlers) submitRequest(w http.ResponseWriter, r *http.Request) {
	var in service.RequestInput
	if !readJSON(w, r, &in) {
		return
	}
	out, err := h.svc.SubmitDeliveryRequest(r.Context(), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, out)
}

func (h *handlers) listRequests(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListDeliveryRequests(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, out)
}

func (h *handlers) getRequest(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.GetDeliveryRequest(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, out)
}

func (h *handlers) confirmDelivery(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ConfirmDelivery(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, out)
}

func (h *handlers) cancelRequest(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.CancelRequest(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, out)
}

// ---- Curtailment ----

func (h *handlers) runCurtailment(w http.ResponseWriter, r *http.Request) {
	var in service.CurtailInput
	if !readJSON(w, r, &in) {
		return
	}
	out, err := h.svc.RunCurtailment(r.Context(), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, out)
}

// ---- Clock ----

func (h *handlers) getClock(w http.ResponseWriter, r *http.Request) {
	t, err := h.svc.Clock(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, map[string]int64{"now": t})
}

func (h *handlers) setClock(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Now int64 `json:"now"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if err := h.svc.SetClock(r.Context(), in.Now); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, map[string]int64{"now": in.Now})
}

func (h *handlers) advanceClock(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Dt int64 `json:"dt"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	out, err := h.svc.AdvanceClock(r.Context(), in.Dt)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, out)
}

// ---- Reconcile ----

func (h *handlers) reconcile(w http.ResponseWriter, r *http.Request) {
	rep, err := h.svc.ReconcileAll(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, rep)
}

// ---- Reports ----

func (h *handlers) massBalance(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.MassBalance(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, out)
}

func (h *handlers) deliveries(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Deliveries(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, out)
}

func (h *handlers) reachFlows(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ReachFlows(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, out)
}

// ---- Events ----

func (h *handlers) events(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Events(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, out)
}

// ---- Health ----

func (h *handlers) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]string{"status": "ok"})
}

// keep strconv referenced for future query-param pagination helpers.
var _ = strconv.Atoi

// keep json referenced (writeJSON helpers use it via mux.go; this is a safety
// net for editors that strip unused imports when refactoring).
var _ = json.Marshal
