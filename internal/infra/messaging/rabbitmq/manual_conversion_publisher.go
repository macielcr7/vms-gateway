package rabbitmq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	appinterfaces "github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	defaultExchange = "vms.convert"
	defaultQueue    = "vms.convert"
)

var defaultRoutingKeys = []string{"convert.recording", "convert.replay"}

type Config struct {
	URL            string
	ReconnectDelay time.Duration
}

type ManualConversionPublisher struct {
	url            string
	reconnectDelay time.Duration
	logger         *slog.Logger

	mu        sync.RWMutex
	conn      *amqp.Connection
	channel   *amqp.Channel
	lastErr   string
	publishMu sync.Mutex
}

type conversionJobPayload struct {
	JobID           string `json:"job_id"`
	MediaType       string `json:"media_type"`
	MediaID         uint64 `json:"media_id"`
	SourceFilePath  string `json:"source_file_path"`
	TargetFilePath  string `json:"target_file_path"`
	SourceFrameRate string `json:"source_frame_rate,omitempty"`
	RequestedAt     string `json:"requested_at"`
}

func NewManualConversionPublisher(cfg Config, logger *slog.Logger) *ManualConversionPublisher {
	if cfg.ReconnectDelay <= 0 {
		cfg.ReconnectDelay = 2 * time.Second
	}
	if logger == nil {
		logger = slog.Default()
	}

	return &ManualConversionPublisher{
		url:            cfg.URL,
		reconnectDelay: cfg.ReconnectDelay,
		logger:         logger,
	}
}

func (p *ManualConversionPublisher) Available() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.conn != nil && !p.conn.IsClosed() && p.channel != nil && !p.channel.IsClosed()
}

func (p *ManualConversionPublisher) Run(ctx context.Context) error {
	for {
		if ctx.Err() != nil {
			p.disconnect()
			return nil
		}

		conn, err := amqp.Dial(p.url)
		if err != nil {
			p.setDisconnected(err)
			p.logger.Warn("gateway manual conversion rabbitmq connection failed", "err", err)
			if !waitForNextAttempt(ctx, p.reconnectDelay) {
				return nil
			}
			continue
		}

		if err := p.runConnected(ctx, conn); err != nil {
			p.logger.Warn("gateway manual conversion rabbitmq cycle failed", "err", err)
			p.setDisconnected(err)
		}
		p.disconnect()

		if !waitForNextAttempt(ctx, p.reconnectDelay) {
			return nil
		}
	}
}

func (p *ManualConversionPublisher) PublishRecording(ctx context.Context, recordingID uint64, sourceFilePath, sourceFrameRate string) error {
	body, err := encodePayload("recording", recordingID, sourceFilePath, sourceFrameRate, time.Now().UTC())
	if err != nil {
		return err
	}
	return p.publish(ctx, "convert.recording", body)
}

func (p *ManualConversionPublisher) PublishReplay(ctx context.Context, replaySessionID uint64, sourceFilePath, sourceFrameRate string) error {
	body, err := encodePayload("replay", replaySessionID, sourceFilePath, sourceFrameRate, time.Now().UTC())
	if err != nil {
		return err
	}
	return p.publish(ctx, "convert.replay", body)
}

func (p *ManualConversionPublisher) publish(ctx context.Context, routingKey string, body []byte) error {
	p.publishMu.Lock()
	defer p.publishMu.Unlock()

	p.mu.RLock()
	channel := p.channel
	p.mu.RUnlock()
	if channel == nil {
		return errors.New("rabbitmq channel not ready")
	}

	return channel.PublishWithContext(ctx, defaultExchange, routingKey, false, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		Timestamp:    time.Now().UTC(),
		Body:         body,
	})
}

func (p *ManualConversionPublisher) runConnected(ctx context.Context, conn *amqp.Connection) error {
	channel, err := conn.Channel()
	if err != nil {
		return err
	}
	defer func() { _ = channel.Close() }()

	if err := setupTopology(channel); err != nil {
		return err
	}

	p.setConnected(conn, channel)
	p.logger.Info("gateway manual conversion rabbitmq connected", "exchange", defaultExchange, "queue", defaultQueue)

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

func setupTopology(channel *amqp.Channel) error {
	if err := channel.ExchangeDeclare(defaultExchange, "direct", true, false, false, false, nil); err != nil {
		return err
	}
	if _, err := channel.QueueDeclare(defaultQueue, true, false, false, false, nil); err != nil {
		return err
	}
	for _, key := range defaultRoutingKeys {
		if err := channel.QueueBind(defaultQueue, key, defaultExchange, false, nil); err != nil {
			return err
		}
	}
	return nil
}

func encodePayload(mediaType string, mediaID uint64, sourceFilePath, sourceFrameRate string, now time.Time) ([]byte, error) {
	mediaType = strings.ToLower(strings.TrimSpace(mediaType))
	sourceFilePath = strings.TrimSpace(sourceFilePath)
	if mediaType != "recording" && mediaType != "replay" {
		return nil, fmt.Errorf("invalid media type: %q", mediaType)
	}
	if mediaID == 0 {
		return nil, fmt.Errorf("media_id is required")
	}
	if sourceFilePath == "" {
		return nil, fmt.Errorf("source_file_path is required")
	}

	ext := filepath.Ext(sourceFilePath)
	targetFilePath := strings.TrimSuffix(sourceFilePath, ext) + ".mp4"
	payload := conversionJobPayload{
		JobID:           uuid.NewString(),
		MediaType:       mediaType,
		MediaID:         mediaID,
		SourceFilePath:  sourceFilePath,
		TargetFilePath:  targetFilePath,
		SourceFrameRate: sourceFrameRate,
		RequestedAt:     now.UTC().Format(time.RFC3339),
	}
	return json.Marshal(payload)
}

func (p *ManualConversionPublisher) setConnected(conn *amqp.Connection, channel *amqp.Channel) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.conn = conn
	p.channel = channel
	p.lastErr = ""
}

func (p *ManualConversionPublisher) setDisconnected(err error) {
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

func (p *ManualConversionPublisher) disconnect() {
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

func waitForNextAttempt(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

var _ appinterfaces.ManualConversionPublisher = (*ManualConversionPublisher)(nil)
