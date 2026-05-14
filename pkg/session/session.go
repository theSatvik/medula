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

var buckets = []string{"sessions", "by_status", "by_app", "meta", "paused_apps"}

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
	qid, err := generateQID()
	if err != nil {
		return nil, fmt.Errorf("generate qid: %w", err)
	}

	sess := &Session{
		QID:       qid,
		Prompt:    prompt,
		App:       app,
		Status:    StatusPending,
		CreatedAt: time.Now(),
	}

	data, err := json.Marshal(sess)
	if err != nil {
		return nil, fmt.Errorf("marshal session: %w", err)
	}

	if err := s.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte("sessions"))
		if b.Get([]byte(qid)) != nil {
			return fmt.Errorf("qid %s already exists", qid)
		}
		if err := b.Put([]byte(qid), data); err != nil {
			return err
		}
		if err := indexStatusAt(tx, qid, StatusPending, sess.CreatedAt); err != nil {
			return err
		}
		if app != "" {
			if err := indexApp(tx, qid, app); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return sess, nil
}

func (s *Store) CreateNotify(prompt, app string) (*Session, error) {
	sess, err := s.Create(prompt, app)
	if err == nil {
		WakeDaemon()
	}
	return sess, err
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
				continue
			}
			var candidate Session
			if err := json.Unmarshal(sessData, &candidate); err != nil {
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
		removeIndexStatus(tx, qid, StatusClaimed)
		indexStatus(tx, qid, StatusCompleted)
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
		removeIndexStatus(tx, qid, StatusClaimed)
		indexStatus(tx, qid, StatusFailed)
		sess = &s2
		return nil
	}); err != nil {
		return nil, err
	}
	return sess, nil
}

func (s *Store) Retry(qid string) (*Session, error) {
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
		s2.Error = ""

		updated, err := json.Marshal(s2)
		if err != nil {
			return err
		}
		if err := b.Put([]byte(qid), updated); err != nil {
			return err
		}

		removeIndexStatus(tx, qid, StatusClaimed)
		removeIndexStatus(tx, qid, StatusFailed)
		indexStatus(tx, qid, StatusPending)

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
	return sessions, nil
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
		if err := tx.DeleteBucket([]byte("sessions")); err != nil {
			return err
		}
		if err := tx.DeleteBucket([]byte("by_status")); err != nil {
			return err
		}
		if err := tx.DeleteBucket([]byte("by_app")); err != nil {
			return err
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
				updated, _ := json.Marshal(s2)
				b.Put(k, updated)
				removeIndexStatus(tx, string(k), StatusClaimed)
				indexStatus(tx, string(k), StatusPending)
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
	words := strings.Fields(lower)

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
		if target.Before(now) {
			target = target.Add(24 * time.Hour)
		}
		d := target.Sub(now)
		if d > 0 && d < 24*time.Hour {
			return d
		}
	}

	// Try relative time pattern: "30 seconds", "5 minutes", "1 hour", "2 hours"
	patterns := []struct {
		unit string
		mult time.Duration
	}{
		{"minute", time.Minute},
		{"minutes", time.Minute},
		{"min", time.Minute},
		{"second", time.Second},
		{"seconds", time.Second},
		{"sec", time.Second},
		{"hour", time.Hour},
		{"hours", time.Hour},
	}
	for i, w := range words {
		for _, p := range patterns {
			if w == p.unit && i > 0 {
				if n, err := strconv.Atoi(words[i-1]); err == nil && n > 0 {
					return time.Duration(n) * p.mult
				}
			}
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
		removeIndexStatus(tx, qid, sess.Status)
		sess.Status = StatusRateLimited
		sess.NextRetryAt = &nextRetry
		sess.Error = errorMsg
		sess.RetryCount++
		updated, _ := json.Marshal(sess)
		b.Put([]byte(qid), updated)
		indexStatus(tx, qid, StatusRateLimited)
		return nil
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
		removeIndexStatus(tx, qid, sess.Status)
		sess.Status = status
		updated, _ := json.Marshal(sess)
		b.Put([]byte(qid), updated)
		indexStatus(tx, qid, status)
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

func generateQID() (string, error) {
	chars := "abcdefghijklmnopqrstuvwxyz0123456789"
	result := make([]byte, 6)
	for i := 0; i < 6; i++ {
		idx, _ := rand.Int(rand.Reader, big.NewInt(int64(len(chars))))
		result[i] = chars[idx.Int64()]
	}
	return string(result), nil
}
