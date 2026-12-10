package rabbitmq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	appinterfaces "github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	dvrImportExchange    = "vms.jobs"
	dvrImportQueue       = "vms.gateway.dvr_import"
	dvrImportRoutingKey  = "dvr.import"
	dvrImportConsumerTag = "vms-gateway-dvr-import"
)

type DvrImportRuntimeConfig struct {
	URL            string
	ReconnectDelay time.Duration
	Prefetch       int
}

type DvrImportPublisher struct {
	url            string
	reconnectDelay time.Duration
	logger         *slog.Logger

	mu        sync.RWMutex
	conn      *amqp.Connection
	channel   *amqp.Channel
	lastErr   string
	publishMu sync.Mutex
}

type DvrImportProcessor interface {
	ProcessDvrImportJob(ctx context.Context, rctx requestcontext.RequestContext, message appinterfaces.DvrImportJobMessage) error
}

type DvrImportWorker struct {
	url            string
	reconnectDelay time.Duration
	prefetch       int
	logger         *slog.Logger
	processor      DvrImportProcessor

	mu      sync.RWMutex
	conn    *amqp.Connection
	lastErr string
}

func NewDvrImportPublisher(cfg DvrImportRuntimeConfig, logger *slog.Logger) *DvrImportPublisher {
	if cfg.ReconnectDelay <= 0 {
		cfg.ReconnectDelay = 2 * time.Second
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &DvrImportPublisher{
		url:            cfg.URL,
		reconnectDelay: cfg.ReconnectDelay,
		logger:         logger,
	}
}

func (p *DvrImportPublisher) Run(ctx context.Context) error {
	for {
		if ctx.Err() != nil {
			p.disconnect()
			return nil
		}

		conn, err := amqp.Dial(p.url)
		if err != nil {
			p.setDisconnected(err)
			p.logger.Warn("gateway dvr import rabbitmq connection failed", "err", err)
			if !waitForNextAttempt(ctx, p.reconnectDelay) {
				return nil
			}
			continue
		}

		if err := p.runConnected(ctx, conn); err != nil {
			p.logger.Warn("gateway dvr import rabbitmq cycle failed", "err", err)
			p.setDisconnected(err)
		}
		p.disconnect()

		if !waitForNextAttempt(ctx, p.reconnectDelay) {
			return nil
		}
	}
}

func (p *DvrImportPublisher) PublishDvrImport(ctx context.Context, message appinterfaces.DvrImportJobMessage) error {
	body, err := json.Marshal(message)
	if err != nil {
		return err
	}

	p.publishMu.Lock()
	defer p.publishMu.Unlock()

	p.mu.RLock()
	channel := p.channel
	p.mu.RUnlock()
	if channel == nil {
		return errors.New("rabbitmq channel not ready")
	}

	return channel.PublishWithContext(ctx, dvrImportExchange, dvrImportRoutingKey, false, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		Timestamp:    time.Now().UTC(),
		Body:         body,
	})
}

func (p *DvrImportPublisher) runConnected(ctx context.Context, conn *amqp.Connection) error {
	channel, err := conn.Channel()
	if err != nil {
		return err
	}
	defer func() { _ = channel.Close() }()

	if err := setupDvrImportTopology(channel); err != nil {
		return err
	}

	p.setConnected(conn, channel)
	p.logger.Info("gateway dvr import rabbitmq connected", "exchange", dvrImportExchange, "queue", dvrImportQueue)

	connCloseCh := conn.NotifyClose(make(chan *amqp.Error, 1))
	channelCloseCh := channel.NotifyClose(make(chan *amqp.Error, 1))

	select {
	case <-ctx.Done():
		return nil
	case amqpErr := <-connCloseCh:
		if amqpErr == nil {
			return errors.New("connection closed")
		}
		return amqpErr
	case amqpErr := <-channelCloseCh:
		if amqpErr == nil {
			return errors.New("channel closed")
		}
		return amqpErr
	}
}

func (p *DvrImportPublisher) setConnected(conn *amqp.Connection, channel *amqp.Channel) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.conn = conn
	p.channel = channel
	p.lastErr = ""
}

func (p *DvrImportPublisher) setDisconnected(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.conn = nil
	p.channel = nil
	if err != nil {
		p.lastErr = err.Error()
		return
	}
	p.lastErr = "disconnected"
}

func (p *DvrImportPublisher) disconnect() {
	p.mu.Lock()
	conn := p.conn
	channel := p.channel
	p.conn = nil
	p.channel = nil
	p.mu.Unlock()

	if channel != nil {
		_ = channel.Close()
	}
	if conn != nil && !conn.IsClosed() {
		_ = conn.Close()
	}
}

func NewDvrImportWorker(cfg DvrImportRuntimeConfig, processor DvrImportProcessor, logger *slog.Logger) *DvrImportWorker {
	if cfg.ReconnectDelay <= 0 {
		cfg.ReconnectDelay = 2 * time.Second
	}
	if cfg.Prefetch <= 0 {
		cfg.Prefetch = 1
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &DvrImportWorker{
		url:            cfg.URL,
		reconnectDelay: cfg.ReconnectDelay,
		prefetch:       cfg.Prefetch,
		logger:         logger,
		processor:      processor,
	}
}

func (w *DvrImportWorker) Run(ctx context.Context) error {
	for {
		if ctx.Err() != nil {
			w.disconnect()
			return nil
		}

		conn, err := amqp.Dial(w.url)
		if err != nil {
			w.setDisconnected(err)
			w.logger.Warn("gateway dvr import worker connection failed", "err", err)
			if !waitForNextAttempt(ctx, w.reconnectDelay) {
				return nil
			}
			continue
		}

		if err := w.runConnected(ctx, conn); err != nil {
			w.logger.Warn("gateway dvr import worker cycle failed", "err", err)
			w.setDisconnected(err)
		}
		w.disconnect()

		if !waitForNextAttempt(ctx, w.reconnectDelay) {
			return nil
		}
	}
}

func (w *DvrImportWorker) runConnected(ctx context.Context, conn *amqp.Connection) error {
	channel, err := conn.Channel()
	if err != nil {
		return err
	}
	defer func() { _ = channel.Close() }()

	if err := setupDvrImportTopology(channel); err != nil {
		return err
	}
	if err := channel.Qos(w.prefetch, 0, false); err != nil {
		return err
	}

	deliveries, err := channel.Consume(dvrImportQueue, dvrImportConsumerTag, false, false, false, false, nil)
	if err != nil {
		return err
	}

	w.setConnected(conn)
	w.logger.Info("gateway dvr import worker connected", "queue", dvrImportQueue, "prefetch", w.prefetch)

	connCloseCh := conn.NotifyClose(make(chan *amqp.Error, 1))
	channelCloseCh := channel.NotifyClose(make(chan *amqp.Error, 1))
	consumeDone := make(chan error, 1)

	go func() {
		consumeDone <- w.consume(ctx, deliveries)
	}()

	select {
	case <-ctx.Done():
		_ = channel.Cancel(dvrImportConsumerTag, false)
		return nil
	case err := <-consumeDone:
		return err
	case amqpErr := <-connCloseCh:
		if amqpErr == nil {
			return errors.New("connection closed")
		}
		return amqpErr
	case amqpErr := <-channelCloseCh:
		if amqpErr == nil {
			return errors.New("channel closed")
		}
		return amqpErr
	}
}

func (w *DvrImportWorker) consume(ctx context.Context, deliveries <-chan amqp.Delivery) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case delivery, ok := <-deliveries:
			if !ok {
				return errors.New("delivery channel closed")
			}
			if err := w.handleDelivery(ctx, delivery); err != nil {
				w.logger.Warn("gateway dvr import delivery handling error", "err", err)
			}
		}
	}
}

func (w *DvrImportWorker) handleDelivery(ctx context.Context, delivery amqp.Delivery) error {
	if w.processor == nil {
		return delivery.Reject(false)
	}

	var message appinterfaces.DvrImportJobMessage
	if err := json.Unmarshal(delivery.Body, &message); err != nil {
		w.logger.Warn("invalid dvr import payload", "err", err)
		return delivery.Reject(false)
	}

	rctx := requestcontext.RequestContext{
		SourceService: "vms-gateway-import-worker",
		UserID:        message.RequestedByUserID,
	}
	if rctx.UserID == 0 {
		rctx.UserID = 1
	}

	if err := w.processor.ProcessDvrImportJob(ctx, rctx, message); err != nil {
		w.logger.Warn("dvr import job failed and will be requeued", "job_id", message.JobID, "err", err)
		return delivery.Nack(false, true)
	}
	return delivery.Ack(false)
}

func (w *DvrImportWorker) setConnected(conn *amqp.Connection) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.conn = conn
	w.lastErr = ""
}

func (w *DvrImportWorker) setDisconnected(err error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.conn = nil
	if err != nil {
		w.lastErr = err.Error()
		return
	}
	w.lastErr = "disconnected"
}

func (w *DvrImportWorker) disconnect() {
	w.mu.Lock()
	conn := w.conn
	w.conn = nil
	w.mu.Unlock()
	if conn != nil && !conn.IsClosed() {
		_ = conn.Close()
	}
}

func setupDvrImportTopology(channel *amqp.Channel) error {
	if err := channel.ExchangeDeclare(dvrImportExchange, "direct", true, false, false, false, nil); err != nil {
		return err
	}
	if _, err := channel.QueueDeclare(dvrImportQueue, true, false, false, false, nil); err != nil {
		return err
	}
	if err := channel.QueueBind(dvrImportQueue, dvrImportRoutingKey, dvrImportExchange, false, nil); err != nil {
		return err
	}
	return nil
}

var _ appinterfaces.DvrImportJobPublisher = (*DvrImportPublisher)(nil)

func (w *DvrImportWorker) Check(context.Context) error {
	w.mu.RLock()
	defer w.mu.RUnlock()

	if w.conn != nil && !w.conn.IsClosed() {
		return nil
	}
	if w.lastErr == "" {
		return errors.New("not connected")
	}
	return fmt.Errorf("not connected: %s", w.lastErr)
}
