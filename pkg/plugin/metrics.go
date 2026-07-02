package plugin

import (
	"sync"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Internal plugin metrics. Exposed through the SDK's default CollectMetrics
// handler which gathers the default Prometheus registry. Labels contain only
// the datasource UID — never SQL text, credentials or personal data.

type pluginMetrics struct {
	queriesTotal   *prometheus.CounterVec
	errorsTotal    *prometheus.CounterVec
	timeoutsTotal  *prometheus.CounterVec
	slowTotal      *prometheus.CounterVec
	rowsReturned   *prometheus.CounterVec
	cacheHits      *prometheus.CounterVec
	cacheMisses    *prometheus.CounterVec
	dedupedTotal   *prometheus.CounterVec
	queryDuration  *prometheus.HistogramVec
	activeQueries  *prometheus.GaugeVec
	waitingQueries *prometheus.GaugeVec
	poolOpen       *prometheus.GaugeVec
	poolIdle       *prometheus.GaugeVec
	poolInUse      *prometheus.GaugeVec
}

var (
	metricsOnce sync.Once
	metrics     *pluginMetrics
)

func getMetrics() *pluginMetrics {
	metricsOnce.Do(func() {
		const ns = "oracle_datasource"
		labels := []string{"datasource_uid"}
		metrics = &pluginMetrics{
			queriesTotal: promauto.NewCounterVec(prometheus.CounterOpts{
				Namespace: ns, Name: "queries_total", Help: "Total queries executed.",
			}, labels),
			errorsTotal: promauto.NewCounterVec(prometheus.CounterOpts{
				Namespace: ns, Name: "query_errors_total", Help: "Total failed queries by category.",
			}, []string{"datasource_uid", "category"}),
			timeoutsTotal: promauto.NewCounterVec(prometheus.CounterOpts{
				Namespace: ns, Name: "query_timeouts_total", Help: "Total query timeouts.",
			}, labels),
			slowTotal: promauto.NewCounterVec(prometheus.CounterOpts{
				Namespace: ns, Name: "slow_queries_total", Help: "Queries slower than the slow-query threshold.",
			}, labels),
			rowsReturned: promauto.NewCounterVec(prometheus.CounterOpts{
				Namespace: ns, Name: "rows_returned_total", Help: "Total rows returned to Grafana.",
			}, labels),
			cacheHits: promauto.NewCounterVec(prometheus.CounterOpts{
				Namespace: ns, Name: "cache_hits_total", Help: "Query cache hits.",
			}, labels),
			cacheMisses: promauto.NewCounterVec(prometheus.CounterOpts{
				Namespace: ns, Name: "cache_misses_total", Help: "Query cache misses.",
			}, labels),
			dedupedTotal: promauto.NewCounterVec(prometheus.CounterOpts{
				Namespace: ns, Name: "deduplicated_queries_total", Help: "Queries merged onto an identical in-flight query.",
			}, labels),
			queryDuration: promauto.NewHistogramVec(prometheus.HistogramOpts{
				Namespace: ns, Name: "query_duration_seconds", Help: "Query duration.",
				Buckets: []float64{0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60, 120},
			}, labels),
			activeQueries: promauto.NewGaugeVec(prometheus.GaugeOpts{
				Namespace: ns, Name: "active_queries", Help: "Queries currently executing.",
			}, labels),
			waitingQueries: promauto.NewGaugeVec(prometheus.GaugeOpts{
				Namespace: ns, Name: "waiting_queries", Help: "Queries waiting for a concurrency slot.",
			}, labels),
			poolOpen: promauto.NewGaugeVec(prometheus.GaugeOpts{
				Namespace: ns, Name: "pool_open_connections", Help: "Open connections in the pool.",
			}, labels),
			poolIdle: promauto.NewGaugeVec(prometheus.GaugeOpts{
				Namespace: ns, Name: "pool_idle_connections", Help: "Idle connections in the pool.",
			}, labels),
			poolInUse: promauto.NewGaugeVec(prometheus.GaugeOpts{
				Namespace: ns, Name: "pool_in_use_connections", Help: "Connections currently in use.",
			}, labels),
		}
	})
	return metrics
}
