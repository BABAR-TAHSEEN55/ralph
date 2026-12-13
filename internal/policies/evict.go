package policies

import (
	"cmp"
	"errors"
	"slices"

	"github.com/BABAR-TAHSEEN55/ralph/internal/config"
	"github.com/BABAR-TAHSEEN55/ralph/internal/store"
)

type Sample struct {
	k string
	v *store.Key
}

func SampleKeys(conf *config.Config) []Sample {
	MaxSamples := conf.MemSample
	samples := make([]Sample, 0, MaxSamples)
	for k, v := range store.DB.Store {
		if len(samples) == MaxSamples {
			break
		}
		samples = append(samples, Sample{k: k, v: v})
	}
	return samples
}

func AllRandomEvict(conf *config.Config, mem int) error {
	memAvaialbity := func() bool {
		return store.DB.Mem+mem <= conf.MaxMem
	}

	for !memAvaialbity() {
		sam := SampleKeys(conf)
		if len(sam) == 0 {
			return errors.New("OOM command not allowed when used memory > 'maxmemory'")
		}
		for _, s := range sam {
			store.DB.Mem -= s.v.ApproxMemUsage(s.k)
			delete(store.DB.Store, s.k)
			if memAvaialbity() {
				break
			}
		}
	}
	return nil
}

func AllKeysLFU(conf *config.Config, mem int) error {
	for store.DB.Mem+mem > conf.MaxMem {

		sam := SampleKeys(conf)
		if len(sam) == 0 {
			return errors.New("OOM command not allowed when used memory > 'maxmemory'")
		}

		// Sorting?
		slices.SortFunc(sam, func(a, b Sample) int {
			return cmp.Compare(a.v.LastItemAccessCount, b.v.LastItemAccessCount)
		})
		for _, s := range sam {
			store.DB.Mem -= s.v.ApproxMemUsage(s.k)
			delete(store.DB.Store, s.k)

			// This needs to be checked at everyh iter cuz if not then whole sample get deleted
			if store.DB.Mem+mem <= conf.MaxMem {
				break
			}
		}
	}
	return nil

}

func AllKeysLRU(conf *config.Config, mem int) error {
	for store.DB.Mem+mem > conf.MaxMem {

		sam := SampleKeys(conf)
		if len(sam) == 0 {
			return errors.New("OOM command not allowed when used memory > 'maxmemory'")
		}

		// Sorting?
		slices.SortFunc(sam, func(a, b Sample) int {
			return a.v.LastAccessedTime.Compare(b.v.LastAccessedTime)
		})
		for _, s := range sam {
			store.DB.Mem -= s.v.ApproxMemUsage(s.k)
			delete(store.DB.Store, s.k)

			// This needs to be checked at everyh iter cuz if not then whole sample get deleted
			if store.DB.Mem+mem <= conf.MaxMem {
				break
			}
		}
	}
	return nil

}
