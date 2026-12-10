package streams

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	livestreamsessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_stream_session"
	"github.com/macielcr7/vms-gateway/internal/infra/api/liveplayer"
)

const (
	playerKindGo2RTC = "go2rtc"
	playerKindMJPEG  = "mjpeg"
)

type resolvedLivePlayer struct {
	kind      string
	mode      string
	playerURL string
	rtspURL   string
	wsURL     string
}

func (h Handler) buildSignedPlayerURL(r *http.Request, session livestreamsessionentity.LiveStreamSession, mode string) string {
	if session.ID == 0 {
		return ""
	}

	expiresAt := time.Now().UTC().Add(time.Duration(h.ctx.Cfg.LiveStreamPlayerURLTTLSeconds) * time.Second)
	if !session.ExpiresAt.IsZero() && session.ExpiresAt.Before(expiresAt) {
		expiresAt = session.ExpiresAt.UTC()
	}
	if expiresAt.Before(time.Now().UTC()) {
		expiresAt = time.Now().UTC()
	}

	base := requestBaseURL(r)
	if base == "" {
		return ""
	}

	u, err := url.Parse(base)
	if err != nil {
		return ""
	}
	u.Path = fmt.Sprintf("/v1/vms/streams/%d/player", session.ID)

	query := url.Values{}
	query.Set("expires", strconv.FormatInt(expiresAt.Unix(), 10))
	query.Set("signature", h.playerURLSignature(session.ID, expiresAt.Unix()))
	query.Set("mode", liveplayer.NormalizeMode(mode))
	u.RawQuery = query.Encode()
	return u.String()
}

func (h Handler) buildSignedPlayerWSURL(r *http.Request, session livestreamsessionentity.LiveStreamSession) string {
	if session.ID == 0 {
		return ""
	}

	streamID := resolveLiveStreamID(session)
	if streamID == "" {
		return ""
	}

	expiresAt := time.Now().UTC().Add(time.Duration(h.ctx.Cfg.LiveStreamPlayerURLTTLSeconds) * time.Second)
	if !session.ExpiresAt.IsZero() && session.ExpiresAt.Before(expiresAt) {
		expiresAt = session.ExpiresAt.UTC()
	}
	if expiresAt.Before(time.Now().UTC()) {
		expiresAt = time.Now().UTC()
	}

	base := h.go2RTCBaseURL(r)
	if base == "" {
		return ""
	}

	u, err := url.Parse(base)
	if err != nil {
		return ""
	}
	switch strings.ToLower(strings.TrimSpace(u.Scheme)) {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/api/ws"
	query := url.Values{}
	query.Set("src", streamID)
	query.Set("vms_session_id", strconv.FormatUint(session.ID, 10))
	query.Set("vms_expires", strconv.FormatInt(expiresAt.Unix(), 10))
	query.Set("vms_access_token", h.go2RTCAccessToken(session.ID, streamID, expiresAt.Unix()))
	u.RawQuery = query.Encode()
	return u.String()
}

func (h Handler) buildRTSPURL(r *http.Request, session livestreamsessionentity.LiveStreamSession) string {
	streamID := resolveLiveStreamID(session)
	if streamID == "" {
		return ""
	}

	base := h.go2RTCBaseURL(r)
	if base == "" {
		return ""
	}

	u, err := url.Parse(base)
	if err != nil {
		return ""
	}
	if u.Scheme == "" && strings.HasPrefix(base, "/") {
		u, err = url.Parse(requestBaseURL(r) + base)
		if err != nil {
			return ""
		}
	}

	host := strings.TrimSpace(u.Hostname())
	if host == "" {
		return ""
	}

	u.Scheme = "rtsp"
	u.Host = net.JoinHostPort(host, "8554")
	u.Path = "/" + streamID
	u.RawPath = ""
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}

func (h Handler) resolveLivePlayer(r *http.Request, session livestreamsessionentity.LiveStreamSession) resolvedLivePlayer {
	player := resolvedLivePlayer{
		kind:    playerKindGo2RTC,
		mode:    liveplayer.DefaultMode,
		rtspURL: h.buildRTSPURL(r, session),
	}

	if h.liveOutputMode() == liveplayer.MjpegMode {
		player.kind = playerKindMJPEG
		player.mode = liveplayer.MjpegMode
		player.playerURL = h.buildSignedPlayerURL(r, session, liveplayer.MjpegMode)
		return player
	}

	player.playerURL = h.buildSignedPlayerURL(r, session, liveplayer.DefaultMode)
	player.wsURL = h.buildSignedPlayerWSURL(r, session)
	return player
}

func (h Handler) verifyPlayerURLSignature(sessionID uint64, expiresUnix int64, signature string) bool {
	return liveplayer.VerifyPlayerURLSignature(h.ctx.Cfg.LiveStreamPlayerURLSecret, sessionID, expiresUnix, signature)
}

func (h Handler) playerRedirectURL(r *http.Request, session livestreamsessionentity.LiveStreamSession, mode string, expiresUnix int64) (string, error) {
	streamID := resolveLiveStreamID(session)
	if streamID == "" {
		return "", fmt.Errorf("stream_id is required")
	}

	base := h.go2RTCBaseURL(r)
	if base == "" {
		return "", fmt.Errorf("go2rtc base url is required")
	}

	u, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	if u.Scheme == "" && strings.HasPrefix(base, "/") {
		u, err = url.Parse(requestBaseURL(r) + base)
		if err != nil {
			return "", err
		}
	}
	query := url.Values{}
	query.Set("src", streamID)
	mode = liveplayer.NormalizeMode(mode)
	if mode == liveplayer.MjpegMode {
		u.Path = strings.TrimRight(u.Path, "/") + "/api/stream.mjpeg"
	} else {
		u.Path = strings.TrimRight(u.Path, "/") + "/stream.html"
		if mode != liveplayer.DefaultMode {
			query.Set("mode", mode)
		}
	}
	query.Set("vms_session_id", strconv.FormatUint(session.ID, 10))
	query.Set("vms_expires", strconv.FormatInt(expiresUnix, 10))
	query.Set("vms_access_token", h.go2RTCAccessToken(session.ID, streamID, expiresUnix))
	u.RawQuery = query.Encode()
	return u.String(), nil
}

func (h Handler) playerURLSignature(sessionID uint64, expiresUnix int64) string {
	return liveplayer.BuildPlayerURLSignature(h.ctx.Cfg.LiveStreamPlayerURLSecret, sessionID, expiresUnix)
}

func (h Handler) go2RTCAccessToken(sessionID uint64, streamID string, expiresUnix int64) string {
	return liveplayer.BuildGo2RTCAccessToken(h.ctx.Cfg.LiveStreamPlayerURLSecret, sessionID, streamID, expiresUnix)
}

func (h Handler) go2RTCBaseURL(r *http.Request) string {
	base := strings.TrimSpace(h.ctx.Cfg.Go2rtcPublicBaseURL)
	if base == "" {
		base = requestBaseURL(r) + "/go2rtc"
	}
	if r == nil {
		return base
	}

	u, err := url.Parse(base)
	if err != nil {
		return base
	}
	if u.Scheme == "" || u.Host == "" {
		return base
	}

	requestBase := requestBaseURL(r)
	if requestBase == "" {
		return base
	}
	requestURL, err := url.Parse(requestBase)
	if err != nil || requestURL.Host == "" {
		return base
	}

	host := strings.TrimSpace(u.Hostname())
	if !isLoopbackHost(host) {
		return base
	}

	requestHost := strings.TrimSpace(requestURL.Hostname())
	if requestHost == "" {
		return base
	}

	port := u.Port()
	if port != "" {
		u.Host = net.JoinHostPort(requestHost, port)
		return u.String()
	}

	u.Host = requestHost
	return u.String()
}

func isLoopbackHost(host string) bool {
	host = strings.TrimSpace(strings.ToLower(host))
	if host == "" {
		return false
	}
	if host == "localhost" {
		return true
	}

	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func resolveLiveStreamID(session livestreamsessionentity.LiveStreamSession) string {
	streamID := strings.TrimSpace(session.StreamID)
	if streamID == "" && session.DvrID != 0 && session.CameraID != 0 {
		streamID = fmt.Sprintf("camera-%d-%d", session.DvrID, session.CameraID)
	}
	return streamID
}

func (h Handler) liveOutputMode() string {
	mode := strings.ToLower(strings.TrimSpace(h.ctx.Cfg.EngineLiveOutputMode))
	if mode == liveplayer.MjpegMode {
		return liveplayer.MjpegMode
	}
	return liveplayer.DefaultMode
}

func requestBaseURL(r *http.Request) string {
	if r == nil {
		return ""
	}

	scheme := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto"))
	if scheme == "" {
		if r.TLS != nil {
			scheme = "https"
		} else {
			scheme = "http"
		}
	}

	host := strings.TrimSpace(r.Header.Get("X-Forwarded-Host"))
	if host == "" {
		host = strings.TrimSpace(r.Host)
	}
	if host == "" {
		return ""
	}

	return scheme + "://" + host
}
