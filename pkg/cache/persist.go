package cache

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
)

type lruRecord struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

func (c *lruCache) Load(r io.Reader) (int, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)

	loaded := 0
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var rec lruRecord
		if err := json.Unmarshal(line, &rec); err != nil {
			continue
		}
		if c.Add(rec.Key, rec.Value) {
			loaded++
		}
	}
	return loaded, sc.Err()
}

func (c *lruCache) Save(w io.Writer) error {
	bw := bufio.NewWriter(w)
	enc := json.NewEncoder(bw)
	for n := c.tail; n != nil; n = n.prev {
		if err := enc.Encode(lruRecord{Key: n.key, Value: n.value}); err != nil {
			return err
		}
	}
	return bw.Flush()
}

func (c *lruCache) LoadFromFile(path string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, nil
		}
		return 0, err
	}
	defer f.Close()
	return c.Load(f)
}

func (c *lruCache) SaveToFile(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, ".lru-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		if _, statErr := os.Stat(tmpName); statErr != nil {
			os.Remove(tmpName)
		}
	}()

	if err = c.Save(tmp); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

type PersistentCache struct {
	*lruCache
	path string
}

var _ LRUCache = (*PersistentCache)(nil)

func NewPersistentLRUCache(n int, path string) (*PersistentCache, error) {
	c := NewLRUCache(n).(*lruCache)
	pc := &PersistentCache{lruCache: c, path: path}
	if _, err := c.LoadFromFile(path); err != nil {
		return nil, err
	}
	return pc, nil
}

func (p *PersistentCache) Close() error {
	return p.lruCache.SaveToFile(p.path)
}
