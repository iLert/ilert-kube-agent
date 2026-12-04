package alert

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rs/zerolog/log"

	"github.com/iLert/ilert-go/v3"
	shared "github.com/iLert/ilert-kube-agent"
	"github.com/iLert/ilert-kube-agent/pkg/cache"
	"github.com/iLert/ilert-kube-agent/pkg/config"
	"github.com/iLert/ilert-kube-agent/pkg/storage"
	"github.com/iLert/ilert-kube-agent/pkg/utils"
)

var (
	ilertClient     *ilert.Client
	ilertClientOnce sync.Once

	failedDeliveries atomic.Int64
)

// The first attempt and four retries, as ilert-go does by default.
const deliveryAttempts = 5

const alertEventRateLimitPerMinute = 1
const resolveEventRateLimitPer30Minute = 1

func getClient() *ilert.Client {
	ilertClientOnce.Do(func() {
		ilertClient = ilert.NewClient(
			ilert.WithUserAgent(fmt.Sprintf("ilert-kube-agent/%s", shared.Version)),
			// resty and ILERT_DEBUG would log the event URL, which contains the integration
			// key, so both are off and CreateEvent retries itself, logging redacted errors.
			ilert.WithRetry(0, 0, 0),
			ilert.WithDebug(false),
		)
	})
	return ilertClient
}

// FailedDeliveries counts the alert events that could not be delivered since the agent started.
func FailedDeliveries() int64 {
	return failedDeliveries.Load()
}

func redactKey(key string) string {
	const visible = 4
	if len(key) <= visible*3 {
		return "***"
	}
	return "***" + key[len(key)-visible:]
}

// Rate limit keys are logged and can be stored in Redis, so they hold a hash of the key.
func keyID(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])[:12]
}

const minKeyPrefix = 4

// ilert-go cuts the response body in an error after 512 bytes, so an error page that echoes
// the event URL can end inside the key: any run of minKeyPrefix or more of its first characters is redacted.
func redactString(s, key string) string {
	if len(key) < minKeyPrefix {
		return strings.ReplaceAll(s, key, redactKey(key))
	}
	var b strings.Builder
	for {
		i := strings.Index(s, key[:minKeyPrefix])
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		n := minKeyPrefix
		for n < len(key) && i+n < len(s) && s[i+n] == key[n] {
			n++
		}
		b.WriteString(s[:i])
		b.WriteString(redactKey(key))
		s = s[i+n:]
	}
}

// A *url.Error stays a *url.Error, which isRetryable relies on.
func redactError(err error, key string) error {
	if err == nil || key == "" {
		return err
	}
	msg := err.Error()
	redacted := redactString(msg, key)
	if redacted == msg {
		return err
	}
	if urlErr, ok := err.(*url.Error); ok && (urlErr.Err == nil || redactString(urlErr.Err.Error(), key) == urlErr.Err.Error()) {
		return &url.Error{Op: urlErr.Op, URL: redactString(urlErr.URL, key), Err: urlErr.Err}
	}
	return errors.New(redacted)
}

func isRetryable(err error) bool {
	var urlErr *url.Error
	var retryableErr *ilert.RetryableAPIError
	return errors.As(err, &urlErr) || errors.As(err, &retryableErr)
}

func retryWait(retry int) time.Duration {
	wait := time.Second << (retry - 1)
	if wait > 5*time.Second || wait <= 0 {
		return 5 * time.Second
	}
	return wait
}

// The returned error is redacted.
func deliver(event *ilert.Event, apiKey string) error {
	input := &ilert.CreateEventInput{
		Event: event,
		URL:   utils.String(fmt.Sprintf("https://api.ilert.com/api/v1/events/kubernetes/%s", apiKey)),
	}
	for attempt := 1; ; attempt++ {
		_, err := getClient().CreateEvent(input)
		if err == nil {
			return nil
		}
		if attempt == deliveryAttempts || !isRetryable(err) {
			return redactError(err, apiKey)
		}
		log.Warn().
			Err(redactError(err, apiKey)).
			Str("api_key", redactKey(apiKey)).
			Int("attempt", attempt).
			Msg("Failed to create alert event, retrying")
		time.Sleep(retryWait(attempt))
	}
}

// CreateEvent creates an alert event
func CreateEvent(
	cfg *config.Config,
	alertKey string,
	summary string,
	details string,
	eventType string,
	priority string,
	labels map[string]string,
	links []ilert.AlertLink,
	logs []ilert.EventLog,
	customDetails map[string]interface{},
) error {
	if cfg.Settings.APIKey == "" {
		log.Error().Msg("Failed to create an alert event. API key is required")
		return errors.New("failed to create an alert event: API key is required")
	}

	// Split API keys by comma and trim whitespace
	apiKeys := strings.Split(cfg.Settings.APIKey, ",")
	for i, key := range apiKeys {
		apiKeys[i] = strings.TrimSpace(key)
	}

	var lastError error
	successCount := 0

	// Process each API key
	for _, apiKey := range apiKeys {
		if apiKey == "" {
			log.Warn().Msg("Skipping empty API key")
			continue
		}

		// Create rate limiting key per API key
		limitKey := fmt.Sprintf("%s:%s:%s", alertKey, eventType, keyID(apiKey))
		resolveLimitKey := fmt.Sprintf("%s:%s:%s", alertKey, ilert.EventTypes.Resolve, keyID(apiKey))

		currentRate, err := cache.Cache.Events.GetInt64Item(limitKey)
		if err != nil {
			log.Debug().Err(err).Str("limit_key", limitKey).Str("api_key", redactKey(apiKey)).Msg("Failed to get current rate for alert key")
			currentRate = 0
		}

		if eventType == ilert.EventTypes.Resolve && currentRate >= resolveEventRateLimitPer30Minute {
			log.Debug().
				Int64("current_rate", currentRate).
				Str("limit_key", limitKey).
				Str("api_key", redactKey(apiKey)).
				Msg("Current rate is greater than the resolve event rate limit, skipping resolve event")
			continue
		} else if currentRate >= alertEventRateLimitPerMinute {
			log.Debug().
				Int64("current_rate", currentRate).
				Str("limit_key", limitKey).
				Str("api_key", redactKey(apiKey)).
				Msg("Current rate is greater than the alert event rate limit, skipping alert event")
			continue
		}

		event := &ilert.Event{
			AlertKey:      alertKey,
			Summary:       summary,
			Details:       details,
			EventType:     eventType,
			APIKey:        apiKey,
			Priority:      priority,
			Links:         links,
			Labels:        labels,
			Logs:          logs,
			CustomDetails: customDetails,
		}

		logged := *event
		logged.APIKey = redactKey(apiKey)
		log.Debug().Interface("event", logged).Str("api_key", redactKey(apiKey)).Msg("Creating alert event")

		if err := deliver(event, apiKey); err != nil {
			failedDeliveries.Add(1)
			log.Error().Err(err).Str("api_key", redactKey(apiKey)).Msg("Failed to create alert event")
			lastError = err
			continue
		}

		// Update rate limiting per API key
		var cacheErr error
		switch eventType {
		case ilert.EventTypes.Alert:
			storage.Default.IncreaseAlertsCreatedCount()
			cacheErr = errors.Join(
				cache.Cache.Events.IncrementItemBy(limitKey, 1, time.Minute*1),
				cache.Cache.Events.SetInt64Item(resolveLimitKey, 0, time.Minute*30),
			)
		case ilert.EventTypes.Resolve:
			cacheErr = cache.Cache.Events.IncrementItemBy(limitKey, 1, time.Minute*30)
		}
		if cacheErr != nil {
			log.Warn().Err(cacheErr).Str("alert_key", alertKey).Msg("Failed to update alert event rate limit")
		}

		successCount++
		log.Info().Str("summary", summary).Str("alert_key", alertKey).Msg("Alert event created")
	}

	// Return error only if all API keys failed
	if successCount == 0 && lastError != nil {
		return lastError
	}

	// Log summary of results
	if successCount > 0 {
		log.Info().
			Int("success_count", successCount).
			Int("total_api_keys", len(apiKeys)).
			Str("alert_key", alertKey).
			Msg("Alert events processed")
	}

	return nil
}
