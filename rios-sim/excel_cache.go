package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// excelTableCache caches parsed top-level maps of raw.githubusercontent.com/excel/<table>.json
// keyed by full file path so repeated spec builds (e.g., during parallel beam search) do not
// re-read and re-unmarshal multi-megabyte JSON tables on every candidate evaluation.
type excelTableEntry struct {
	once    sync.Once
	records map[string]json.RawMessage
	err     error
}

var (
	excelCacheMu sync.Mutex
	excelCache   = map[string]*excelTableEntry{}
)

func loadExcelTableRecords(table string) (map[string]json.RawMessage, error) {
	path := filepath.Join(DataRoot(), "raw.githubusercontent.com", "excel", table+".json")
	excelCacheMu.Lock()
	entry, ok := excelCache[path]
	if !ok {
		entry = &excelTableEntry{}
		excelCache[path] = entry
	}
	excelCacheMu.Unlock()

	entry.once.Do(func() {
		blob, err := os.ReadFile(path)
		if err != nil {
			entry.err = err
			return
		}
		var records map[string]json.RawMessage
		if err := json.Unmarshal(blob, &records); err != nil {
			entry.err = err
			return
		}
		entry.records = records
	})
	if entry.err != nil {
		return nil, entry.err
	}
	return entry.records, nil
}

func cachedExcelRawRecords(missingPrefix, table string, ids ...string) (map[string]json.RawMessage, error) {
	records, err := loadExcelTableRecords(table)
	if err != nil {
		return nil, err
	}
	out := make(map[string]json.RawMessage, len(ids))
	for _, id := range ids {
		raw, ok := records[id]
		if !ok || string(raw) == "null" {
			return nil, fmt.Errorf("%s: %s missing %s", missingPrefix, table, id)
		}
		out[id] = append(json.RawMessage(nil), raw...)
	}
	return out, nil
}
