package metrics

import (
	"container/list"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"time"

	prom "github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type Collector struct {
	registry         *prom.Registry
	httpRequests     *prom.CounterVec
	httpDuration     *prom.HistogramVec
	engineRouteTotal *prom.CounterVec
	engineRouteRetry *prom.CounterVec
	engineConflict   *prom.CounterVec
	authEventTotal   *prom.CounterVec
	enginesReady     prom.Gauge
	liveSwitchTotal  *prom.CounterVec
	liveEffective    *prom.GaugeVec
	dependencies     *prom.GaugeVec
	mediaActive      *prom.GaugeVec
	mediaFirstByte   *prom.HistogramVec
	mediaTransfers   *prom.CounterVec
	mediaBytes       *prom.CounterVec
	liveCleanup      *prom.CounterVec
	liveCleanupAge   prom.Gauge
	liveMu           sync.Mutex
	liveRecent       list.List
	liveSeen         map[liveCameraKey]*list.Element
}

const (
	maxObservedLiveCameras = 512
	liveObservationTTL     = 5 * time.Minute
)

type liveCameraKey struct{ camera, dvr string }

type liveObservation struct {
	key liveCameraKey
	at  time.Time
}

func NewCollector() *Collector {
	registry := prom.NewRegistry()
	registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)

	httpRequests := prom.NewCounterVec(
		prom.CounterOpts{
			Name: "vms_gateway_http_requests_total",
			Help: "Total HTTP requests tratados pelo vms-gateway.",
		},
		[]string{"route", "method", "status"},
	)
	httpDuration := prom.NewHistogramVec(
		prom.HistogramOpts{
			Name:    "vms_gateway_http_request_duration_seconds",
			Help:    "Duracao das requests HTTP tratadas pelo vms-gateway.",
			Buckets: prom.DefBuckets,
		},
		[]string{"route", "method"},
	)
	engineRouteTotal := prom.NewCounterVec(
		prom.CounterOpts{
			Name: "vms_gateway_engine_route_total",
			Help: "Total de operacoes roteadas para o engine pelo vms-gateway.",
		},
		[]string{"operation", "result"},
	)
	engineRouteRetry := prom.NewCounterVec(
		prom.CounterOpts{
			Name: "vms_gateway_engine_route_retry_total",
			Help: "Total de retries de roteamento apos conflitos de ownership.",
		},
		[]string{"operation"},
	)
	engineConflict := prom.NewCounterVec(
		prom.CounterOpts{
			Name: "vms_gateway_engine_ownership_conflict_total",
			Help: "Total de conflitos de ownership observados pelo roteamento do gateway.",
		},
		[]string{"operation"},
	)
	authEventTotal := prom.NewCounterVec(
		prom.CounterOpts{
			Name: "vms_gateway_auth_events_total",
			Help: "Total de eventos de autenticacao observados pelo gateway.",
		},
		[]string{"event", "result"},
	)
	enginesReady := prom.NewGauge(
		prom.GaugeOpts{
			Name: "vms_gateway_engines_ready",
			Help: "Quantidade atual de engine targets prontos vistos pelo gateway.",
		},
	)
	liveSwitchTotal := prom.NewCounterVec(
		prom.CounterOpts{
			Name: "vms_live_stream_switch_total",
			Help: "Total de avaliacoes de troca de stream live entre main/sub.",
		},
		[]string{"reason", "from", "to", "status"},
	)
	liveEffective := prom.NewGaugeVec(
		prom.GaugeOpts{
			Name: "vms_live_stream_effective_type",
			Help: "Stream efetivo observado recentemente pelo gateway para sessoes live.",
		},
		[]string{"camera_id", "dvr_id", "type"},
	)
	dependencies := prom.NewGaugeVec(prom.GaugeOpts{
		Name: "vms_gateway_dependency_ready",
		Help: "Disponibilidade observada na última verificação de dependência.",
	}, []string{"dependency"})
	mediaActive := prom.NewGaugeVec(prom.GaugeOpts{
		Name: "vms_gateway_media_active",
		Help: "Transferências de mídia admitidas em andamento.",
	}, []string{"kind"})
	mediaFirstByte := prom.NewHistogramVec(prom.HistogramOpts{
		Name: "vms_gateway_media_first_byte_seconds",
		Help: "Tempo da admissão de mídia até o início da resposta.",
	}, []string{"kind"})
	mediaTransfers := prom.NewCounterVec(prom.CounterOpts{
		Name: "vms_gateway_media_transfers_total",
		Help: "Transferências de mídia terminadas ou recusadas por resultado.",
	}, []string{"kind", "outcome"})
	mediaBytes := prom.NewCounterVec(prom.CounterOpts{
		Name: "vms_gateway_media_bytes_total",
		Help: "Bytes escritos pelo gateway em transferências de mídia.",
	}, []string{"kind"})
	liveCleanup := prom.NewCounterVec(prom.CounterOpts{
		Name: "vms_gateway_live_cleanup_total",
		Help: "Resultados observados durante a limpeza de sessões vencidas.",
	}, []string{"result"})
	liveCleanupAge := prom.NewGauge(prom.GaugeOpts{
		Name: "vms_gateway_live_cleanup_oldest_observed_seconds",
		Help: "Idade da sessão vencida mais antiga observada no último lote.",
	})

	registry.MustRegister(httpRequests, httpDuration, engineRouteTotal, engineRouteRetry, engineConflict, authEventTotal, enginesReady, liveSwitchTotal, liveEffective,
		dependencies, mediaActive, mediaFirstByte, mediaTransfers, mediaBytes, liveCleanup, liveCleanupAge)

	return &Collector{
		registry:         registry,
		httpRequests:     httpRequests,
		httpDuration:     httpDuration,
		engineRouteTotal: engineRouteTotal,
		engineRouteRetry: engineRouteRetry,
		engineConflict:   engineConflict,
		authEventTotal:   authEventTotal,
		enginesReady:     enginesReady,
		liveSwitchTotal:  liveSwitchTotal,
		liveEffective:    liveEffective,
		dependencies:     dependencies,
		mediaActive:      mediaActive,
		mediaFirstByte:   mediaFirstByte,
		mediaTransfers:   mediaTransfers,
		mediaBytes:       mediaBytes,
		liveCleanup:      liveCleanup,
		liveCleanupAge:   liveCleanupAge,
		liveSeen:         make(map[liveCameraKey]*list.Element),
	}
}

func (c *Collector) Observe(route, method string, status int, dur time.Duration) {
	if c == nil {
		return
	}
	route = normalize(route)
	method = normalize(method)

	c.httpRequests.WithLabelValues(route, method, strconv.Itoa(status)).Inc()
	c.httpDuration.WithLabelValues(route, method).Observe(dur.Seconds())
}

func (c *Collector) ObserveEngineRoute(operation, result string) {
	if c == nil {
		return
	}
	c.engineRouteTotal.WithLabelValues(normalize(operation), normalize(result)).Inc()
}

func (c *Collector) ObserveEngineRouteRetry(operation string) {
	if c == nil {
		return
	}
	c.engineRouteRetry.WithLabelValues(normalize(operation)).Inc()
}

func (c *Collector) ObserveEngineOwnershipConflict(operation string) {
	if c == nil {
		return
	}
	c.engineConflict.WithLabelValues(normalize(operation)).Inc()
}

func (c *Collector) ObserveAuthEvent(event, result string) {
	if c == nil {
		return
	}
	c.authEventTotal.WithLabelValues(normalize(event), normalize(result)).Inc()
}

func (c *Collector) SetEnginesReady(count int) {
	if c == nil {
		return
	}
	if count < 0 {
		count = 0
	}

	c.enginesReady.Set(float64(count))
}

func (c *Collector) ObserveLiveStreamSwitch(reason, fromStreamType, toStreamType, status string) {
	if c == nil {
		return
	}
	c.liveSwitchTotal.WithLabelValues(
		normalize(reason),
		normalize(fromStreamType),
		normalize(toStreamType),
		normalize(status),
	).Inc()
}

func (c *Collector) SetLiveStreamEffectiveType(cameraID, dvrID uint64, streamType string) {
	if c == nil {
		return
	}
	cameraLabel := strconv.FormatUint(cameraID, 10)
	dvrLabel := strconv.FormatUint(dvrID, 10)
	key := liveCameraKey{camera: cameraLabel, dvr: dvrLabel}
	now := time.Now()
	c.liveMu.Lock()
	defer c.liveMu.Unlock()
	c.pruneLiveLocked(now)
	observation := liveObservation{key: key, at: now}
	if existing := c.liveSeen[key]; existing != nil {
		existing.Value = observation
		c.liveRecent.MoveToFront(existing)
	} else {
		if c.liveRecent.Len() >= maxObservedLiveCameras {
			c.removeLiveLocked(c.liveRecent.Back())
		}
		c.liveSeen[key] = c.liveRecent.PushFront(observation)
	}
	streamType = normalize(streamType)
	for _, candidate := range []string{"main", "sub"} {
		value := 0.0
		if streamType == candidate {
			value = 1
		}
		c.liveEffective.WithLabelValues(cameraLabel, dvrLabel, candidate).Set(value)
	}
}

func (c *Collector) pruneLiveLocked(now time.Time) {
	for entry := c.liveRecent.Back(); entry != nil; entry = c.liveRecent.Back() {
		if now.Sub(entry.Value.(liveObservation).at) < liveObservationTTL {
			return
		}
		c.removeLiveLocked(entry)
	}
}

func (c *Collector) removeLiveLocked(entry *list.Element) {
	key := entry.Value.(liveObservation).key
	c.liveEffective.DeleteLabelValues(key.camera, key.dvr, "main")
	c.liveEffective.DeleteLabelValues(key.camera, key.dvr, "sub")
	delete(c.liveSeen, key)
	c.liveRecent.Remove(entry)
}

func (c *Collector) SetDependencyReady(name string, ready bool) {
	value := 0.0
	if ready {
		value = 1
	}
	c.dependencies.WithLabelValues(name).Set(value)
}

// RegisterObservation reports the current dependency snapshot when it is scraped.
func (c *Collector) RegisterObservation(name string, status func() (bool, time.Duration)) {
	if c == nil {
		return
	}
	labels := prom.Labels{"dependency": name}
	c.registry.MustRegister(
		prom.NewGaugeFunc(prom.GaugeOpts{
			Name: "vms_gateway_dependency_observation_healthy", Help: "Saúde da observação da dependência.",
			ConstLabels: labels,
		}, func() float64 {
			healthy, _ := status()
			if healthy {
				return 1
			}
			return 0
		}),
		prom.NewGaugeFunc(prom.GaugeOpts{
			Name: "vms_gateway_dependency_observation_age_seconds", Help: "Idade da última observação bem-sucedida da dependência.",
			ConstLabels: labels,
		}, func() float64 {
			_, age := status()
			return age.Seconds()
		}),
	)
}

func (c *Collector) RegisterDiscoverySync(synced func() bool) {
	if c == nil {
		return
	}
	c.registry.MustRegister(prom.NewGaugeFunc(prom.GaugeOpts{
		Name: "vms_gateway_engine_discovery_synced", Help: "Indica que o inventário inicial de endpoints foi sincronizado.",
	}, func() float64 {
		if synced() {
			return 1
		}
		return 0
	}))
}

func (c *Collector) MediaTransferActive(kind string, delta int) {
	c.mediaActive.WithLabelValues(kind).Add(float64(delta))
}

func (c *Collector) MediaTransferFirstByte(kind string, elapsed time.Duration) {
	c.mediaFirstByte.WithLabelValues(kind).Observe(elapsed.Seconds())
}

func (c *Collector) MediaTransferDone(kind, outcome string, bytes int64) {
	c.mediaTransfers.WithLabelValues(kind, outcome).Inc()
	c.mediaBytes.WithLabelValues(kind).Add(float64(bytes))
}

func (c *Collector) LiveCleanupResult(result string, count uint32) {
	c.liveCleanup.WithLabelValues(result).Add(float64(count))
}

func (c *Collector) LiveCleanupOldest(age time.Duration) {
	c.liveCleanupAge.Set(age.Seconds())
}

func (c *Collector) Handler() http.Handler {
	if c == nil {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})
	}
	scrape := promhttp.HandlerFor(c.registry, promhttp.HandlerOpts{})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.liveMu.Lock()
		c.pruneLiveLocked(time.Now())
		c.liveMu.Unlock()
		scrape.ServeHTTP(w, r)
	})
}

func (c *Collector) PrometheusText() string {
	if c == nil {
		return ""
	}

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	c.Handler().ServeHTTP(rr, req)
	return rr.Body.String()
}

func normalize(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "unknown"
	}
	return value
}
