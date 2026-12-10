package endpointslice

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	discoveryv1 "k8s.io/api/discovery/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/fields"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/cache"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/macielcr7/vms-gateway/internal/application/service/routing"
)

const defaultClusterDomain = "cluster.local"

type Discovery struct {
	informer    cache.SharedIndexInformer
	clusterName string
	namespace   string
	serviceName string
	portName    string

	rebuildMu      sync.Mutex
	mu             sync.RWMutex
	snapshot       *routing.EngineSnapshot
	initialSynced  bool
	healthy        bool
	lastObservedAt time.Time
	lastFailureAt  time.Time
	lastError      string
	now            func() time.Time
}

type DiscoveryStatus struct {
	InitialSynced  bool
	Healthy        bool
	LastObservedAt time.Time
	Age            time.Duration
	LastError      string
}

func New(ctx context.Context, namespace, serviceName, portName string, resync time.Duration) (*Discovery, error) {
	cfg, err := buildRestConfig()
	if err != nil {
		return nil, err
	}
	clientset, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, fmt.Errorf("build kubernetes client: %w", err)
	}
	return NewWithClient(ctx, clientset, namespace, serviceName, portName, resync), nil
}

func NewWithClient(ctx context.Context, clientset kubernetes.Interface, namespace, serviceName, portName string, resync time.Duration) *Discovery {
	if namespace == "" {
		namespace = "default"
	}
	if portName == "" {
		portName = "grpc"
	}
	tweak := func(opts *metav1.ListOptions) {
		opts.LabelSelector = labels.Set{
			discoveryv1.LabelServiceName: serviceName,
		}.AsSelector().String()
		opts.FieldSelector = fields.Everything().String()
	}
	factory := informers.NewSharedInformerFactoryWithOptions(
		clientset,
		resync,
		informers.WithNamespace(namespace),
		informers.WithTweakListOptions(tweak),
	)
	informer := factory.Discovery().V1().EndpointSlices().Informer()

	d := &Discovery{
		informer:    informer,
		clusterName: clusterDomain(),
		namespace:   namespace,
		serviceName: serviceName,
		portName:    portName,
		now:         time.Now,
	}
	if err := informer.SetWatchErrorHandler(func(_ *cache.Reflector, err error) {
		d.markWatchFailure(err)
	}); err != nil {
		d.markWatchFailure(err)
	}
	informer.AddEventHandler(cache.ResourceEventHandlerFuncs{
		AddFunc: func(any) {
			d.rebuildTargets()
			d.markWatchObservation()
		},
		UpdateFunc: func(oldObj, newObj any) {
			d.rebuildTargets()
			oldSlice, oldOK := oldObj.(*discoveryv1.EndpointSlice)
			newSlice, newOK := newObj.(*discoveryv1.EndpointSlice)
			if !oldOK || !newOK || oldSlice.ResourceVersion != newSlice.ResourceVersion {
				d.markWatchObservation()
			}
		},
		DeleteFunc: func(any) {
			d.rebuildTargets()
			d.markWatchObservation()
		},
	})

	go informer.Run(ctx.Done())
	go func() {
		if cache.WaitForCacheSync(ctx.Done(), informer.HasSynced) {
			d.rebuildTargets()
			d.markInitialSync()
		} else if err := ctx.Err(); err != nil {
			d.markWatchFailure(err)
		}
	}()

	return d
}

func (d *Discovery) ListReady(ctx context.Context) ([]routing.EngineTarget, error) {
	snapshot, err := d.ReadySnapshot(ctx)
	if err != nil {
		return nil, err
	}
	return snapshot.Targets(), nil
}

func (d *Discovery) ReadySnapshot(context.Context) (*routing.EngineSnapshot, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if !d.initialSynced {
		return nil, fmt.Errorf("engine endpoint discovery has not completed its initial sync")
	}
	return d.snapshot, nil
}

func (d *Discovery) Status() DiscoveryStatus {
	d.mu.RLock()
	defer d.mu.RUnlock()
	status := DiscoveryStatus{
		InitialSynced:  d.initialSynced,
		Healthy:        d.healthy,
		LastObservedAt: d.lastObservedAt,
		LastError:      d.lastError,
	}
	if !status.LastObservedAt.IsZero() {
		now := time.Now
		if d.now != nil {
			now = d.now
		}
		status.Age = now().Sub(status.LastObservedAt)
		if status.Age < 0 {
			status.Age = 0
		}
	}
	return status
}

func (d *Discovery) markInitialSync() {
	now := d.currentTime()
	d.mu.Lock()
	d.initialSynced = true
	d.healthy = true
	d.lastObservedAt = now
	d.lastError = ""
	d.lastFailureAt = time.Time{}
	d.mu.Unlock()
}

func (d *Discovery) markWatchObservation() {
	now := d.currentTime()
	d.mu.Lock()
	d.lastObservedAt = now
	if d.initialSynced && !now.Before(d.lastFailureAt) {
		d.healthy = true
		d.lastError = ""
		d.lastFailureAt = time.Time{}
	}
	d.mu.Unlock()
}

func (d *Discovery) markWatchFailure(err error) {
	if err == nil {
		return
	}
	now := d.currentTime()
	d.mu.Lock()
	d.healthy = false
	d.lastFailureAt = now
	d.lastError = err.Error()
	d.mu.Unlock()
}

func (d *Discovery) currentTime() time.Time {
	if d.now != nil {
		return d.now()
	}
	return time.Now()
}

func (d *Discovery) rebuildTargets() {
	d.rebuildMu.Lock()
	defer d.rebuildMu.Unlock()

	items := d.informer.GetStore().List()
	targets := make([]routing.EngineTarget, 0)
	seen := make(map[string]struct{})

	for _, item := range items {
		slice, ok := item.(*discoveryv1.EndpointSlice)
		if !ok || slice == nil {
			continue
		}
		targets = append(targets, extractTargets(slice, d.namespace, d.serviceName, d.portName, d.clusterName, seen)...)
	}

	sort.Slice(targets, func(i, j int) bool {
		return targets[i].EngineID < targets[j].EngineID
	})

	d.mu.Lock()
	if d.snapshot == nil || !d.snapshot.Matches(targets) {
		d.snapshot = routing.NewEngineSnapshot(targets)
	}
	d.mu.Unlock()
}

func extractTargets(slice *discoveryv1.EndpointSlice, namespace, serviceName, portName, clusterName string, seen map[string]struct{}) []routing.EngineTarget {
	port, ok := extractPort(slice.Ports, portName)
	if !ok || port == 0 {
		return nil
	}

	out := make([]routing.EngineTarget, 0)
	for _, endpoint := range slice.Endpoints {
		if endpoint.Conditions.Ready != nil && !*endpoint.Conditions.Ready {
			continue
		}
		if len(endpoint.Addresses) == 0 {
			continue
		}

		engineID, podName := endpointIdentity(endpoint)
		if engineID == "" {
			engineID = endpoint.Addresses[0]
		}
		if _, exists := seen[engineID]; exists {
			continue
		}

		addr := endpointAddress(endpoint, namespace, serviceName, clusterName, port)
		if addr == "" {
			continue
		}

		target := routing.EngineTarget{
			EngineID: engineID,
			Addr:     addr,
			PodName:  podName,
		}
		if endpoint.Zone != nil {
			target.Zone = strings.TrimSpace(*endpoint.Zone)
		}

		seen[engineID] = struct{}{}
		out = append(out, target)
	}

	return out
}

func extractPort(ports []discoveryv1.EndpointPort, portName string) (int32, bool) {
	for _, port := range ports {
		if port.Port == nil {
			continue
		}
		if port.Name != nil && *port.Name == portName {
			return *port.Port, true
		}
	}
	for _, port := range ports {
		if port.Port != nil {
			return *port.Port, true
		}
	}
	return 0, false
}

func endpointIdentity(endpoint discoveryv1.Endpoint) (engineID, podName string) {
	if endpoint.Hostname != nil && strings.TrimSpace(*endpoint.Hostname) != "" {
		name := strings.TrimSpace(*endpoint.Hostname)
		return name, name
	}
	if endpoint.TargetRef != nil && strings.TrimSpace(endpoint.TargetRef.Name) != "" {
		name := strings.TrimSpace(endpoint.TargetRef.Name)
		return name, name
	}
	return "", ""
}

func endpointAddress(endpoint discoveryv1.Endpoint, namespace, serviceName, clusterName string, port int32) string {
	if endpoint.Hostname != nil && strings.TrimSpace(*endpoint.Hostname) != "" {
		return fmt.Sprintf("%s.%s.%s.svc.%s:%d", strings.TrimSpace(*endpoint.Hostname), serviceName, namespace, clusterName, port)
	}
	if endpoint.TargetRef != nil && strings.TrimSpace(endpoint.TargetRef.Name) != "" {
		return fmt.Sprintf("%s.%s.%s.svc.%s:%d", strings.TrimSpace(endpoint.TargetRef.Name), serviceName, namespace, clusterName, port)
	}
	if len(endpoint.Addresses) == 0 {
		return ""
	}
	return fmt.Sprintf("%s:%d", endpoint.Addresses[0], port)
}

func buildRestConfig() (*rest.Config, error) {
	if cfg, err := rest.InClusterConfig(); err == nil {
		return cfg, nil
	}
	kubeconfig := strings.TrimSpace(os.Getenv("KUBECONFIG"))
	if kubeconfig == "" {
		return nil, fmt.Errorf("kubernetes config not available")
	}
	cfg, err := clientcmd.BuildConfigFromFlags("", kubeconfig)
	if err != nil {
		return nil, fmt.Errorf("build kubeconfig: %w", err)
	}
	return cfg, nil
}

func clusterDomain() string {
	value := strings.TrimSpace(os.Getenv("CLUSTER_DOMAIN"))
	if value == "" {
		return defaultClusterDomain
	}
	return value
}

var _ routing.EngineDirectory = (*Discovery)(nil)
