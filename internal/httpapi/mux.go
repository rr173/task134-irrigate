// Package httpapi wires the service into an HTTP mux. It uses the Go 1.22+
// enhanced ServeMux so each route carries its method and path pattern, and
// each handler returns a typed JSON error on failure.
package httpapi

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"task134-irrigate/internal/model"
	"task134-irrigate/internal/service"
	"task134-irrigate/internal/webfs"
)

// New returns a mux serving the API and the embedded frontend.
func New(svc *service.Service) http.Handler {
	mux := http.NewServeMux()
	h := &handlers{svc: svc}

	// Frontend.
	mux.Handle("GET /", http.FileServer(http.FS(webfs.FS())))

	// Reservoirs.
	mux.HandleFunc("POST /reservoirs", h.createReservoir)
	mux.HandleFunc("GET /reservoirs", h.listReservoirs)
	mux.HandleFunc("GET /reservoirs/{id}", h.getReservoir)
	mux.HandleFunc("PATCH /reservoirs/{id}/inflow", h.setReservoirInflow)

	// Reaches.
	mux.HandleFunc("POST /reaches", h.addReach)
	mux.HandleFunc("GET /reaches", h.listReaches)

	// Gates.
	mux.HandleFunc("POST /gates", h.addGate)
	mux.HandleFunc("GET /gates", h.listGates)
	mux.HandleFunc("GET /gates/{id}", h.getGate)
	mux.HandleFunc("GET /gates/{id}/schedules", h.gateSchedules)

	// Turnouts.
	mux.HandleFunc("POST /turnouts", h.addTurnout)
	mux.HandleFunc("GET /turnouts", h.listTurnouts)

	// Water rights.
	mux.HandleFunc("POST /water-rights", h.registerWaterRight)
	mux.HandleFunc("GET /water-rights", h.listWaterRights)
	mux.HandleFunc("GET /water-rights/{id}", h.getWaterRight)

	// Delivery requests.
	mux.HandleFunc("POST /delivery-requests", h.submitRequest)
	mux.HandleFunc("GET /delivery-requests", h.listRequests)
	mux.HandleFunc("GET /delivery-requests/{id}", h.getRequest)
	mux.HandleFunc("POST /delivery-requests/{id}/confirm", h.confirmDelivery)
	mux.HandleFunc("POST /delivery-requests/{id}/cancel", h.cancelRequest)

	// Curtailment.
	mux.HandleFunc("POST /curtailment/run", h.runCurtailment)

	// Clock.
	mux.HandleFunc("GET /clock", h.getClock)
	mux.HandleFunc("POST /clock", h.setClock)
	mux.HandleFunc("POST /clock/advance", h.advanceClock)

	// Reconcile.
	mux.HandleFunc("POST /reconcile", h.reconcile)

	// Reports.
	mux.HandleFunc("GET /reports/mass-balance", h.massBalance)
	mux.HandleFunc("GET /reports/deliveries", h.deliveries)
	mux.HandleFunc("GET /reports/reach-flows", h.reachFlows)

	// Events.
	mux.HandleFunc("GET /events", h.events)

	// Health.
	mux.HandleFunc("GET /health", h.health)

	return logRequests(mux)
}

type handlers struct {
	svc *service.Service
}

// writeJSON encodes v as JSON with a 200 status.
func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("encode: %v", err)
	}
}

// readJSON decodes the request body into v.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		writeErr(w, model.NewAPIError("bad_json", "invalid JSON body: "+err.Error(), 400))
		return false
	}
	return true
}

// writeErr maps an error to an HTTP status and JSON body. Unknown errors
// become 500.
func writeErr(w http.ResponseWriter, err error) {
	var ae *model.APIError
	if errors.As(err, &ae) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(ae.Status)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": ae.Message, "code": ae.Code})
		return
	}
	if errors.Is(err, model.ErrNotFound) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(404)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "not found", "code": "not_found"})
		return
	}
	log.Printf("internal error: %v", err)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(500)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": "internal error", "code": "internal"})
}

// logRequests is a minimal access log middleware.
func logRequests(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r)
	})
}
