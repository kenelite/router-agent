package memory

import (
	"encoding/json"
	"errors"
	"time"

	bbolt "go.etcd.io/bbolt"
)

type Store struct {
	db *bbolt.DB
}

func Open(path string) (*Store, error) {
	db, err := bbolt.Open(path, 0600, &bbolt.Options{Timeout: 1 * time.Second})
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err := s.init(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) init() error {
	return s.db.Update(func(tx *bbolt.Tx) error {
		buckets := [][]byte{[]byte("members"), []byte("inventory"), []byte("events"), []byte("kb"), []byte("kb/documents")}
		for _, b := range buckets {
			if _, err := tx.CreateBucketIfNotExists(b); err != nil {
				return err
			}
		}
		return nil
	})
}

func putJSON(tx *bbolt.Tx, bucket, key []byte, v any) error {
	b := tx.Bucket(bucket)
	if b == nil {
		return errors.New("bucket missing")
	}
	buf, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return b.Put(key, buf)
}

func getJSON(tx *bbolt.Tx, bucket, key []byte, v any) error {
	b := tx.Bucket(bucket)
	if b == nil {
		return errors.New("bucket missing")
	}
	data := b.Get(key)
	if data == nil {
		return bbolt.ErrBucketNotFound
	}
	return json.Unmarshal(data, v)
}

// --- Types ---
type Member struct {
	Name        string   `json:"name"`
	Allergies   []string `json:"allergies,omitempty"`
	Dislikes    []string `json:"dislikes,omitempty"`
	Diet        []string `json:"diet,omitempty"`
	HealthNotes string   `json:"health_notes,omitempty"`
	Sleep       struct {
		Bed  string `json:"bed"`
		Wake string `json:"wake"`
	} `json:"sleep"`
	Tags         []string `json:"tags,omitempty"`
	CalendarURLs []string `json:"calendar_urls,omitempty"`
}

type Item struct {
	Name         string    `json:"name"`
	Qty          float64   `json:"qty"`
	Unit         string    `json:"unit"`
	Location     string    `json:"location,omitempty"`
	Tags         []string  `json:"tags,omitempty"`
	UpdatedAt    time.Time `json:"updated_at"`
	MinThreshold float64   `json:"min_threshold,omitempty"`
	AlertEnabled bool      `json:"alert_enabled,omitempty"`
}

type Event struct {
	ID    string   `json:"id"`
	Title string   `json:"title"`
	When  string   `json:"when"`
	Who   []string `json:"who,omitempty"`
	Notes string   `json:"notes,omitempty"`
	Tags  []string `json:"tags,omitempty"`
}

// KBDocument stores pre-embedded knowledge base document chunks
type KBDocument struct {
	ID        string                 `json:"id"`
	Content   string                 `json:"content"`
	Metadata  map[string]interface{} `json:"metadata"`
	Embedding []float32              `json:"embedding"`
}

// --- CRUD ---
func (s *Store) UpsertMember(m Member) error {
	return s.db.Update(func(tx *bbolt.Tx) error { return putJSON(tx, []byte("members"), []byte(m.Name), m) })
}
func (s *Store) ListMembers() ([]Member, error) {
	var out []Member
	err := s.db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte("members"))
		if b == nil {
			return nil
		}
		return b.ForEach(func(k, v []byte) error {
			var m Member
			if err := json.Unmarshal(v, &m); err != nil {
				return err
			}
			out = append(out, m)
			return nil
		})
	})
	return out, err
}
func (s *Store) UpsertItem(it Item) error {
	it.UpdatedAt = time.Now()
	return s.db.Update(func(tx *bbolt.Tx) error { return putJSON(tx, []byte("inventory"), []byte(it.Name), it) })
}
func (s *Store) ListItems() ([]Item, error) {
	var out []Item
	err := s.db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte("inventory"))
		if b == nil {
			return nil
		}
		return b.ForEach(func(k, v []byte) error {
			var it Item
			if err := json.Unmarshal(v, &it); err != nil {
				return err
			}
			out = append(out, it)
			return nil
		})
	})
	return out, err
}
func (s *Store) UpsertEvent(ev Event) error {
	if ev.ID == "" {
		ev.ID = time.Now().Format("20060102-150405")
	}
	return s.db.Update(func(tx *bbolt.Tx) error { return putJSON(tx, []byte("events"), []byte(ev.ID), ev) })
}
func (s *Store) ListEvents() ([]Event, error) {
	var out []Event
	err := s.db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte("events"))
		if b == nil {
			return nil
		}
		return b.ForEach(func(k, v []byte) error {
			var ev Event
			if err := json.Unmarshal(v, &ev); err != nil {
				return err
			}
			out = append(out, ev)
			return nil
		})
	})
	return out, err
}

// --- KB Documents ---
func (s *Store) UpsertKBDocument(doc KBDocument) error {
	return s.db.Update(func(tx *bbolt.Tx) error { return putJSON(tx, []byte("kb/documents"), []byte(doc.ID), doc) })
}

func (s *Store) ListKBDocuments() ([]KBDocument, error) {
	var out []KBDocument
	err := s.db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte("kb/documents"))
		if b == nil {
			return nil
		}
		return b.ForEach(func(k, v []byte) error {
			var d KBDocument
			if err := json.Unmarshal(v, &d); err != nil {
				return err
			}
			out = append(out, d)
			return nil
		})
	})
	return out, err
}
