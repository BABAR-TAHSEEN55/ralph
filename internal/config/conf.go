package config

import (
	"bufio"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	DirName     string
	Rdb         []RDBSnapshot
	RdbFileName string
	AOFEnabled  bool
	AOFFileName string
	AOFSync     FsyncMode
	MaxMem      int
	Eviction    Eviction
	MemSample   int
}
type Eviction string

const (
	NoEviction     Eviction = "noeviction"
	AllKeysLRU     Eviction = "allkeys-lru"
	AllKeysLFU     Eviction = "allkeys-lfu"
	AllKeysRandom  Eviction = "allkeys-random"
	VolatileLRU    Eviction = "volatile-lru"
	VolatileLFU    Eviction = "volatile-lfu"
	VolatileRandom Eviction = "volatile-random"
	VolatileTTL    Eviction = "volatile-ttl"
)

type RDBSnapshot struct {
	Sec         int
	KeysChanged int
}
type FsyncMode string

const (
	Always   FsyncMode = "always"
	Everysec FsyncMode = "everysec"
	No       FsyncMode = "no"
)

// NewConfig returns the defaults: RDB on, AOF off.
func NewConfig() *Config {
	return &Config{
		DirName:     ".",
		Rdb:         []RDBSnapshot{{Sec: 900, KeysChanged: 1}, {Sec: 300, KeysChanged: 10}},
		RdbFileName: "backup.rdb",
		AOFEnabled:  false,
		AOFFileName: "appendonly.aof",
		AOFSync:     Everysec,
		Eviction:    NoEviction,
		MemSample:   50,
	}
}

func ReadConf(fn string) *Config {
	// Overriding the defaults
	conf := NewConfig()
	f, err := os.Open(fn)
	if err != nil {
		fmt.Printf("Cannot read %s - using default config\n", fn)
		return conf
	}
	defer f.Close()

	// Save rules from the file replace the default ones instead of adding to them
	defaultRules := conf.Rdb
	conf.Rdb = nil

	s := bufio.NewScanner(f)
	for s.Scan() {
		parseLine(s.Text(), conf)
	}
	if err := s.Err(); err != nil {
		fmt.Printf("Error reading %s: %s\n", fn, err)
	}

	if len(conf.Rdb) == 0 {
		conf.Rdb = defaultRules
	}
	if err := os.MkdirAll(conf.DirName, 0755); err != nil {
		fmt.Printf("Cannot create %s: %s\n", conf.DirName, err)
	}
	return conf
}

func parseLine(l string, conf *Config) {
	args := strings.Fields(l)
	if len(args) < 2 {
		return // blank or incomplete line
	}
	// Only commands and fixed values are lowercased, paths are case-sensitive
	cmd := strings.ToLower(args[0]) // Gonna grab the first key , i.e:= dir etc
	switch cmd {
	case "dir":
		conf.DirName = args[1]

	case "save":
		if len(args) < 3 {
			fmt.Println("save needs seconds and keys changed")
			return
		}
		secs, err := strconv.Atoi(args[1])
		if err != nil {
			fmt.Println("Unable to parse secs")
			return
		}
		keysChanged, err := strconv.Atoi(args[2])

		if err != nil {
			fmt.Println("Unable to parse keysChanged")
			return
		}
		snapshot := RDBSnapshot{
			Sec:         secs,
			KeysChanged: keysChanged,
		}
		conf.Rdb = append(conf.Rdb, snapshot)

	case "dbfilename":
		conf.RdbFileName = args[1]
	case "appendfilename":
		conf.AOFFileName = args[1]
	case "appendfsync":
		switch mode := FsyncMode(strings.ToLower(args[1])); mode {
		case Always, Everysec, No:
			conf.AOFSync = mode
		default:
			fmt.Printf("Unknown appendfsync value: %s\n", args[1])
		}

	case "appendonly":
		conf.AOFEnabled = strings.ToLower(args[1]) == "yes"

	case "maxmemory":
		maxMem, err := parseMemory(args[1])
		if err != nil {
			fmt.Printf("Invalid maxmemory value: %s\n", args[1])
			return
		}
		conf.MaxMem = maxMem

	case "maxmemory-policy":
		conf.Eviction = Eviction(args[1])

	case "maxmemory-samples":
		MemSamp, err := strconv.Atoi(args[1])
		if err != nil {
			slog.Error("Unable to parse the MemSamp from redis.conf! Assinging default value")
			conf.MemSample = 50
			break
		}
		conf.MemSample = MemSamp
	}

}

func parseMemory(s string) (int, error) {
	s = strings.TrimSpace(strings.ToLower(s))

	unit := 1
	switch {
	case strings.HasSuffix(s, "kb"):
		unit = 1024
		s = strings.TrimSuffix(s, "kb")
	case strings.HasSuffix(s, "mb"):
		unit = 1024 * 1024
		s = strings.TrimSuffix(s, "mb")
	case strings.HasSuffix(s, "gb"):
		unit = 1024 * 1024 * 1024
		s = strings.TrimSuffix(s, "gb")
	case strings.HasSuffix(s, "b"):
		s = strings.TrimSuffix(s, "b")
	}

	num, err := strconv.Atoi(s)
	if err != nil {
		return 0, err
	}
	if num < 0 {
		return 0, fmt.Errorf("negative size %d", num)
	}
	fmt.Println("Memory", num*unit)
	return num * unit, nil
}

//TODO: : Learn about COW
