package storage

import "sync/atomic"

// Default is the storage the agent records its metrics in.
var Default = &Storage{}

// Storage prometheus metrics storage
type Storage struct {
	alertsCreatedCount atomic.Uint64
}

// Init initialize storage
func (storage *Storage) Init() {
	storage.alertsCreatedCount.Store(0)
}

// GetAlertsCreatedCount returns created alerts count
func (storage *Storage) GetAlertsCreatedCount() float64 {
	return float64(storage.alertsCreatedCount.Load())
}

// IncreaseAlertsCreatedCount increases created alerts count
func (storage *Storage) IncreaseAlertsCreatedCount() {
	storage.alertsCreatedCount.Add(1)
}
