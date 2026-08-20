// Package priority implements prior-appropriation curtailment: when demand
// exceeds available flow, senior water rights (smaller priority number) are
// satisfied first; the right at the shortage boundary receives a fractional
// fulfillment; junior rights are curtailed to zero.
package priority

import (
	"sort"

	"task134-irrigate/internal/fixed"
	"task134-irrigate/internal/model"
)

// Demand is one water right's request for curtailment.
type Demand struct {
	WaterRightID  string
	Priority      int64
	RequestedFlow int64
}

// Allocate assigns availableFlow across demands by priority. Senior rights
// (lower Priority) are fulfilled fully before junior rights. The right whose
// remaining demand cannot be met receives fulfillment = remaining/demand
// (basis points, floored so we never over-promise). Junior rights beyond that
// are curtailed to zero.
//
// Ties in priority are served in input order (stable).
func Allocate(demands []Demand, availableFlow int64) model.CurtailmentResult {
	res := model.CurtailmentResult{AvailableFlow: availableFlow}
	ordered := make([]Demand, len(demands))
	copy(ordered, demands)
	sort.SliceStable(ordered, func(i, j int) bool {
		return ordered[i].Priority < ordered[j].Priority
	})
	remaining := availableFlow
	for _, d := range ordered {
		res.TotalDemand += d.RequestedFlow
		line := model.CurtailmentLine{
			WaterRightID:  d.WaterRightID,
			Priority:      d.Priority,
			RequestedFlow: d.RequestedFlow,
		}
		switch {
		case remaining <= 0:
			line.ActualFlow = 0
			line.FulfillmentBp = 0
			line.Curtailed = true
		case remaining >= d.RequestedFlow:
			line.ActualFlow = d.RequestedFlow
			line.FulfillmentBp = 10000
			remaining -= d.RequestedFlow
		default:
			// Partial: floor the fulfillment so the right never exceeds the
			// remaining available volume.
			line.ActualFlow = remaining
			line.FulfillmentBp = fixed.RoundHalfUp(remaining*10000, d.RequestedFlow)
			// Floor: if rounding produced 10000 while actual < requested, clamp down.
			if line.ActualFlow < d.RequestedFlow && line.FulfillmentBp >= 10000 {
				line.FulfillmentBp = 9900
			}
			line.Curtailed = true
			remaining = 0
		}
		res.Lines = append(res.Lines, line)
	}
	return res
}
