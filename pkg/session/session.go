package session

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"go.etcd.io/bbolt"
)

func DefaultDBPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "medula", "medula.db")
}

func DefaultPIDPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "medula", "medula.pid")
}

func DefaultKeeperPIDPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "medula", "caffeinate.pid")
}

func WakeDaemon() {
	data, err := os.ReadFile(DefaultPIDPath())
	if err != nil {
		return
	}
	pid := 0
	fmt.Sscanf(string(data), "%d", &pid)
	if pid > 0 {
		proc, err := os.FindProcess(pid)
		if err == nil {
			proc.Signal(syscall.SIGUSR1)
		}
	}
}

type Status string

const (
	StatusPending     Status = "pending"
	StatusClaimed     Status = "claimed"
	StatusCompleted   Status = "completed"
	StatusFailed      Status = "failed"
	StatusNeedsInput  Status = "needs_input"
	StatusRateLimited Status = "rate_limited"
)

var RetryDelays = []time.Duration{
	5 * time.Minute,
	15 * time.Minute,
	45 * time.Minute,
	135 * time.Minute,
	405 * time.Minute,
}

var buckets = []string{"sessions", "by_status", "by_app", "meta", "paused_apps", "app_rate_limits"}

type Session struct {
	QID         string     `json:"qid"`
	Prompt      string     `json:"prompt"`
	App         string     `json:"app"`
	Status      Status     `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	ClaimedAt   *time.Time `json:"claimed_at,omitempty"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	Result      string     `json:"result,omitempty"`
	Error       string     `json:"error,omitempty"`
	RetryCount  int        `json:"retry_count"`
	NextRetryAt *time.Time `json:"next_retry_at,omitempty"`
}

type Store struct {
	db *bbolt.DB
}

func NewStore(dbPath string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}

	db, err := bbolt.Open(dbPath, 0600, &bbolt.Options{Timeout: 1 * time.Second})
	if err != nil {
		return nil, fmt.Errorf("open bolt db: %w", err)
	}

	if err := db.Update(func(tx *bbolt.Tx) error {
		for _, name := range buckets {
			if _, e := tx.CreateBucketIfNotExists([]byte(name)); e != nil {
				return e
			}
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("init buckets: %w", err)
	}

	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) Create(prompt, app string) (*Session, error) {
	sess, _, err := s.Enqueue(prompt, app)
	return sess, err
}

func (s *Store) Enqueue(prompt, app string) (*Session, bool, error) {
	var sess *Session
	created := false
	if err := s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte("sessions"))

		duplicate, err := findActiveDuplicate(tx, prompt, app)
		if err != nil {
			return err
		}
		if duplicate != nil {
			sess = duplicate
			return nil
		}

		qid, err := generateQID()
		if err != nil {
			return fmt.Errorf("generate qid: %w", err)
		}

		next := &Session{
			QID:       qid,
			Prompt:    prompt,
			App:       app,
			Status:    StatusPending,
			CreatedAt: time.Now(),
		}

		data, err := json.Marshal(next)
		if err != nil {
			return fmt.Errorf("marshal session: %w", err)
		}

		if b.Get([]byte(qid)) != nil {
			return fmt.Errorf("qid %s already exists", qid)
		}
		if err := b.Put([]byte(qid), data); err != nil {
			return err
		}
		if err := indexStatusAt(tx, qid, StatusPending, next.CreatedAt); err != nil {
			return err
		}
		if app != "" {
			if err := indexApp(tx, qid, app); err != nil {
				return err
			}
		}
		sess = next
		created = true
		return nil
	}); err != nil {
		return nil, false, err
	}

	return sess, created, nil
}

func findActiveDuplicate(tx *bbolt.Tx, prompt, app string) (*Session, error) {
	normalized := normalizePromptForDuplicate(prompt)
	c := tx.Bucket([]byte("sessions")).Cursor()
	for _, v := c.First(); v != nil; _, v = c.Next() {
		var candidate Session
		if err := json.Unmarshal(v, &candidate); err != nil {
			return nil, err
		}
		if candidate.App != app {
			continue
		}
		if !isActiveDuplicateStatus(candidate.Status) {
			continue
		}
		if normalizePromptForDuplicate(candidate.Prompt) != normalized {
			continue
		}
		dup := candidate
		return &dup, nil
	}
	return nil, nil
}

func isActiveDuplicateStatus(status Status) bool {
	switch status {
	case StatusPending, StatusClaimed, StatusNeedsInput, StatusRateLimited:
		return true
	default:
		return false
	}
}

func normalizePromptForDuplicate(prompt string) string {
	normalized := strings.ReplaceAll(prompt, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	return strings.TrimSpace(normalized)
}

func (s *Store) CreateNotify(prompt, app string) (*Session, error) {
	sess, _, err := s.EnqueueNotify(prompt, app)
	return sess, err
}

func (s *Store) EnqueueNotify(prompt, app string) (*Session, bool, error) {
	sess, created, err := s.Enqueue(prompt, app)
	if err == nil && created {
		WakeDaemon()
	}
	return sess, created, err
}

func (s *Store) Next(app string) (*Session, error) {
	var sess *Session

	if err := s.db.Update(func(tx *bbolt.Tx) error {
		statusBucket := tx.Bucket([]byte("by_status"))
		cursor := statusBucket.Cursor()

		prefix := []byte(string(StatusPending) + "/")
		for k, _ := cursor.Seek(prefix); k != nil && bytes.HasPrefix(k, prefix); k, _ = cursor.Next() {
			parts := bytes.Split(k, []byte("-"))
			if len(parts) < 2 {
				continue
			}
			qid := string(parts[len(parts)-1])
			sessData := tx.Bucket([]byte("sessions")).Get([]byte(qid))
			if sessData == nil {
				if err := cursor.Delete(); err != nil {
					return err
				}
				continue
			}
			var candidate Session
			if err := json.Unmarshal(sessData, &candidate); err != nil {
				continue
			}
			if candidate.Status != StatusPending {
				if err := cursor.Delete(); err != nil {
					return err
				}
				continue
			}

			if app != "" && candidate.App != app {
				continue
			}

			if candidate.NextRetryAt != nil && time.Now().Before(*candidate.NextRetryAt) {
				continue
			}

			pausedBucket := tx.Bucket([]byte("paused_apps"))
			if pausedBucket != nil && pausedBucket.Get([]byte(candidate.App)) != nil {
				continue
			}
			if isAppRateLimited(tx, candidate.App) {
				continue
			}

			candidate.Status = StatusClaimed
			now := time.Now()
			candidate.ClaimedAt = &now

			updated, err := json.Marshal(candidate)
			if err != nil {
				return err
			}

			b := tx.Bucket([]byte("sessions"))
			if err := b.Put([]byte(qid), updated); err != nil {
				return err
			}

			if err := removeIndexStatus(tx, qid, StatusPending); err != nil {
				return err
			}
			if err := indexStatus(tx, qid, StatusClaimed); err != nil {
				return err
			}

			sess = &candidate
			return nil
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return sess, nil
}

func (s *Store) Complete(qid, result string) (*Session, error) {
	var sess *Session
	if err := s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte("sessions"))
		data := b.Get([]byte(qid))
		if data == nil {
			return fmt.Errorf("session %s not found", qid)
		}
		var s2 Session
		if err := json.Unmarshal(data, &s2); err != nil {
			return err
		}
		if s2.Status != StatusClaimed {
			return fmt.Errorf("session %s is %s, not claimed", qid, s2.Status)
		}
		s2.Status = StatusCompleted
		s2.Result = result
		now := time.Now()
		s2.CompletedAt = &now
		updated, err := json.Marshal(s2)
		if err != nil {
			return err
		}
		if err := b.Put([]byte(qid), updated); err != nil {
			return err
		}
		if err := removeIndexStatus(tx, qid, StatusClaimed); err != nil {
			return err
		}
		if err := indexStatus(tx, qid, StatusCompleted); err != nil {
			return err
		}
		sess = &s2
		return nil
	}); err != nil {
		return nil, err
	}
	return sess, nil
}

func (s *Store) Fail(qid, errorMsg string) (*Session, error) {
	var sess *Session
	if err := s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte("sessions"))
		data := b.Get([]byte(qid))
		if data == nil {
			return fmt.Errorf("session %s not found", qid)
		}
		var s2 Session
		if err := json.Unmarshal(data, &s2); err != nil {
			return err
		}
		if s2.Status != StatusClaimed {
			return fmt.Errorf("session %s is %s, not claimed", qid, s2.Status)
		}
		s2.Status = StatusFailed
		s2.Error = errorMsg
		now := time.Now()
		s2.CompletedAt = &now
		updated, err := json.Marshal(s2)
		if err != nil {
			return err
		}
		if err := b.Put([]byte(qid), updated); err != nil {
			return err
		}
		if err := removeIndexStatus(tx, qid, StatusClaimed); err != nil {
			return err
		}
		if err := indexStatus(tx, qid, StatusFailed); err != nil {
			return err
		}
		sess = &s2
		return nil
	}); err != nil {
		return nil, err
	}
	return sess, nil
}

func (s *Store) Retry(qid string) (*Session, error) {
	return s.RetryWithError(qid, "")
}

func (s *Store) RetryWithError(qid, errorMsg string) (*Session, error) {
	var sess *Session
	if err := s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte("sessions"))
		data := b.Get([]byte(qid))
		if data == nil {
			return fmt.Errorf("session %s not found", qid)
		}
		var s2 Session
		if err := json.Unmarshal(data, &s2); err != nil {
			return err
		}
		if s2.Status != StatusClaimed && s2.Status != StatusFailed {
			return fmt.Errorf("session %s is %s, must be claimed or failed", qid, s2.Status)
		}

		delayIndex := s2.RetryCount
		if delayIndex >= len(RetryDelays) {
			delayIndex = len(RetryDelays) - 1
		}
		delay := RetryDelays[delayIndex]
		nextRetry := time.Now().Add(delay)
		s2.NextRetryAt = &nextRetry
		s2.RetryCount++

		s2.Status = StatusPending
		s2.ClaimedAt = nil
		s2.CompletedAt = nil
		s2.Result = ""
		s2.Error = errorMsg

		updated, err := json.Marshal(s2)
		if err != nil {
			return err
		}
		if err := b.Put([]byte(qid), updated); err != nil {
			return err
		}

		if err := removeIndexStatus(tx, qid, StatusClaimed); err != nil {
			return err
		}
		if err := removeIndexStatus(tx, qid, StatusFailed); err != nil {
			return err
		}
		if err := indexStatus(tx, qid, StatusPending); err != nil {
			return err
		}

		sess = &s2
		return nil
	}); err != nil {
		return nil, err
	}
	WakeDaemon()
	return sess, nil
}

func (s *Store) Get(qid string) (*Session, error) {
	var sess *Session
	if err := s.db.View(func(tx *bbolt.Tx) error {
		data := tx.Bucket([]byte("sessions")).Get([]byte(qid))
		if data == nil {
			return fmt.Errorf("session %s not found", qid)
		}
		var s2 Session
		if err := json.Unmarshal(data, &s2); err != nil {
			return err
		}
		sess = &s2
		return nil
	}); err != nil {
		return nil, err
	}
	return sess, nil
}

func (s *Store) List(app string, status Status) ([]*Session, error) {
	var sessions []*Session
	if err := s.db.View(func(tx *bbolt.Tx) error {
		c := tx.Bucket([]byte("sessions")).Cursor()
		for k, v := c.First(); k != nil; k, v = c.Next() {
			var s2 Session
			if err := json.Unmarshal(v, &s2); err != nil {
				continue
			}
			if app != "" && s2.App != app {
				continue
			}
			if status != "" && s2.Status != status {
				continue
			}
			sessions = append(sessions, &s2)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	sort.SliceStable(sessions, func(i, j int) bool {
		left := listSortTime(sessions[i])
		right := listSortTime(sessions[j])
		if left.Equal(right) {
			return sessions[i].QID < sessions[j].QID
		}
		return left.Before(right)
	})
	return sessions, nil
}

func listSortTime(sess *Session) time.Time {
	if sess.NextRetryAt != nil && (sess.Status == StatusPending || sess.Status == StatusRateLimited) {
		return *sess.NextRetryAt
	}
	return sess.CreatedAt
}

func (s *Store) Count() (int, error) {
	var count int
	if err := s.db.View(func(tx *bbolt.Tx) error {
		stats := tx.Bucket([]byte("sessions")).Stats()
		count = stats.KeyN
		return nil
	}); err != nil {
		return 0, err
	}
	return count, nil
}

func (s *Store) Clean() error {
	return s.db.Update(func(tx *bbolt.Tx) error {
		for _, name := range buckets {
			if err := tx.DeleteBucket([]byte(name)); err != nil && err != bbolt.ErrBucketNotFound {
				return err
			}
		}
		for _, name := range buckets {
			if _, err := tx.CreateBucketIfNotExists([]byte(name)); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) Recover() (int, error) {
	var recovered int
	if err := s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte("sessions"))
		c := b.Cursor()
		for k, v := c.First(); k != nil; k, v = c.Next() {
			var s2 Session
			if err := json.Unmarshal(v, &s2); err != nil {
				continue
			}
			if s2.Status == StatusClaimed {
				s2.Status = StatusPending
				s2.ClaimedAt = nil
				updated, err := json.Marshal(s2)
				if err != nil {
					return err
				}
				if err := b.Put(k, updated); err != nil {
					return err
				}
				if err := removeIndexStatus(tx, string(k), StatusClaimed); err != nil {
					return err
				}
				if err := indexStatus(tx, string(k), StatusPending); err != nil {
					return err
				}
				recovered++
			}
		}
		return nil
	}); err != nil {
		return 0, err
	}
	return recovered, nil
}

func ParseRateLimitDuration(msg string) time.Duration {
	lower := strings.ToLower(msg)

	relativePattern := regexp.MustCompile(`(\d+)\s*(seconds?|secs?|sec|s|minutes?|mins?|min|m|hours?|hrs?|hr|h)\b`)
	matches := relativePattern.FindAllStringSubmatch(lower, -1)
	var total time.Duration
	for _, match := range matches {
		n, err := strconv.Atoi(match[1])
		if err != nil || n <= 0 {
			continue
		}
		switch match[2] {
		case "second", "seconds", "sec", "secs", "s":
			total += time.Duration(n) * time.Second
		case "minute", "minutes", "min", "mins", "m":
			total += time.Duration(n) * time.Minute
		case "hour", "hours", "hr", "hrs", "h":
			total += time.Duration(n) * time.Hour
		}
	}
	if total > 0 {
		return total
	}

	// Try absolute time pattern: "at 7:50", "at 07:50", "until 7:50 AM", "resets at 07:50"
	timePattern := regexp.MustCompile(`(\d{1,2}):(\d{2})\s*(am|pm)?`)
	if match := timePattern.FindStringSubmatch(lower); match != nil {
		hour, _ := strconv.Atoi(match[1])
		min, _ := strconv.Atoi(match[2])
		ampm := match[3]
		now := time.Now()
		target := time.Date(now.Year(), now.Month(), now.Day(), hour, min, 0, 0, now.Location())
		if ampm == "pm" && hour < 12 {
			target = target.Add(12 * time.Hour)
		}
		if ampm == "am" && hour == 12 {
			target = target.Add(-12 * time.Hour)
		}
		if strings.Contains(lower, "tomorrow") || target.Before(now) {
			target = target.Add(24 * time.Hour)
		}
		d := target.Sub(now)
		if d > 0 && d < 24*time.Hour {
			return d
		}
	}

	hourPattern := regexp.MustCompile(`\b(?:at|after|until|by)\s+(\d{1,2})\s*(am|pm)\b`)
	if match := hourPattern.FindStringSubmatch(lower); match != nil {
		hour, _ := strconv.Atoi(match[1])
		ampm := match[2]
		now := time.Now()
		target := time.Date(now.Year(), now.Month(), now.Day(), hour, 0, 0, 0, now.Location())
		if ampm == "pm" && hour < 12 {
			target = target.Add(12 * time.Hour)
		}
		if ampm == "am" && hour == 12 {
			target = target.Add(-12 * time.Hour)
		}
		if strings.Contains(lower, "tomorrow") || target.Before(now) {
			target = target.Add(24 * time.Hour)
		}
		d := target.Sub(now)
		if d > 0 && d < 24*time.Hour {
			return d
		}
	}

	return 0
}

func (s *Store) RateLimit(qid, errorMsg string) error {
	d := ParseRateLimitDuration(errorMsg)
	if d == 0 {
		d = 5 * time.Minute
	}
	nextRetry := time.Now().Add(d)
	return s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte("sessions"))
		data := b.Get([]byte(qid))
		if data == nil {
			return fmt.Errorf("session %s not found", qid)
		}
		var sess Session
		if err := json.Unmarshal(data, &sess); err != nil {
			return err
		}
		if err := removeIndexStatus(tx, qid, sess.Status); err != nil {
			return err
		}
		sess.Status = StatusRateLimited
		sess.NextRetryAt = &nextRetry
		sess.Error = errorMsg
		sess.RetryCount++
		updated, err := json.Marshal(sess)
		if err != nil {
			return err
		}
		if err := b.Put([]byte(qid), updated); err != nil {
			return err
		}
		if sess.App != "" {
			if err := tx.Bucket([]byte("app_rate_limits")).Put([]byte(sess.App), []byte(nextRetry.Format(time.RFC3339Nano))); err != nil {
				return err
			}
		}
		if err := indexStatus(tx, qid, StatusRateLimited); err != nil {
			return err
		}
		return nil
	})
}

func (s *Store) RateLimitApp(app string, until time.Time) error {
	if app == "" {
		return fmt.Errorf("app is required")
	}
	if until.IsZero() {
		return fmt.Errorf("rate-limit reset time is required")
	}
	return s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte("app_rate_limits"))
		if !time.Now().Before(until) {
			return b.Delete([]byte(app))
		}
		return b.Put([]byte(app), []byte(until.Format(time.RFC3339Nano)))
	})
}

func (s *Store) UpdateStatus(qid string, status Status) error {
	return s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte("sessions"))
		data := b.Get([]byte(qid))
		if data == nil {
			return fmt.Errorf("session %s not found", qid)
		}
		var sess Session
		if err := json.Unmarshal(data, &sess); err != nil {
			return err
		}
		if err := removeIndexStatus(tx, qid, sess.Status); err != nil {
			return err
		}
		sess.Status = status
		if status == StatusPending {
			sess.NextRetryAt = nil
			sess.Error = ""
			if sess.App != "" {
				if err := tx.Bucket([]byte("app_rate_limits")).Delete([]byte(sess.App)); err != nil {
					return err
				}
			}
		}
		updated, err := json.Marshal(sess)
		if err != nil {
			return err
		}
		if err := b.Put([]byte(qid), updated); err != nil {
			return err
		}
		if err := indexStatus(tx, qid, status); err != nil {
			return err
		}
		return nil
	})
}

func (s *Store) Pause(app string) error {
	return s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte("paused_apps"))
		return b.Put([]byte(app), []byte{1})
	})
}

func (s *Store) Resume(app string) error {
	return s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte("paused_apps"))
		return b.Delete([]byte(app))
	})
}

func (s *Store) IsPaused(app string) (bool, error) {
	var paused bool
	err := s.db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte("paused_apps"))
		paused = b.Get([]byte(app)) != nil
		return nil
	})
	return paused, err
}

func (s *Store) ListPaused() ([]string, error) {
	var apps []string
	err := s.db.View(func(tx *bbolt.Tx) error {
		c := tx.Bucket([]byte("paused_apps")).Cursor()
		for k, _ := c.First(); k != nil; k, _ = c.Next() {
			apps = append(apps, string(k))
		}
		return nil
	})
	return apps, err
}

func indexStatus(tx *bbolt.Tx, qid string, status Status) error {
	b := tx.Bucket([]byte("by_status"))
	tag := fmt.Sprintf("%s/%020d-%s", string(status), time.Now().UnixNano(), qid)
	return b.Put([]byte(tag), []byte{})
}

func indexStatusAt(tx *bbolt.Tx, qid string, status Status, at time.Time) error {
	b := tx.Bucket([]byte("by_status"))
	tag := fmt.Sprintf("%s/%020d-%s", string(status), at.UnixNano(), qid)
	return b.Put([]byte(tag), []byte{})
}

func removeIndexStatus(tx *bbolt.Tx, qid string, status Status) error {
	b := tx.Bucket([]byte("by_status"))
	c := b.Cursor()
	prefix := []byte(string(status) + "/")
	for k, _ := c.Seek(prefix); k != nil && bytes.HasPrefix(k, prefix); k, _ = c.Next() {
		if bytes.HasSuffix(k, []byte("-"+qid)) {
			return c.Delete()
		}
	}
	return nil
}

func indexApp(tx *bbolt.Tx, qid, app string) error {
	b := tx.Bucket([]byte("by_app"))
	return b.Put([]byte(app+"/"+qid), []byte{})
}

func isAppRateLimited(tx *bbolt.Tx, app string) bool {
	if app == "" {
		return false
	}
	b := tx.Bucket([]byte("app_rate_limits"))
	data := b.Get([]byte(app))
	if data == nil {
		return false
	}
	until, err := time.Parse(time.RFC3339Nano, string(data))
	if err != nil || !time.Now().Before(until) {
		b.Delete([]byte(app))
		return false
	}
	return true
}

func generateQID() (string, error) {
	chars := "abcdefghijklmnopqrstuvwxyz0123456789"
	result := make([]byte, 6)
	for i := 0; i < 6; i++ {
		idx, err := rand.Int(rand.Reader, big.NewInt(int64(len(chars))))
		if err != nil {
			return "", fmt.Errorf("read random bytes: %w", err)
		}
		result[i] = chars[idx.Int64()]
	}
	return string(result), nil
}
