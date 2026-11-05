package discovery

import (
	"context"
	"sort"
	"sync"
	"time"
)

const (
	// DefaultAlpha is the concurrency factor for Kademlia iterative lookups (α = 3)
	DefaultAlpha = 3
	// DefaultK is the Kademlia system-wide bucket size (k = 20)
	DefaultK = 20
	// DefaultLookupTimeout is the maximum time budget for an entire lookup to converge
	DefaultLookupTimeout = 4 * time.Second
	// DefaultHopTimeout is the time budget allowed for a single RPC query hop
	DefaultHopTimeout = 850 * time.Millisecond
)

// QueryFunc defines the RPC callback to query a contact for the closest nodes to target
type QueryFunc func(ctx context.Context, peer Contact, target [32]byte) ([]Contact, error)

// IterativeLookup executes a standard Kademlia α-concurrent iterative lookup
// towards targetPub across the distributed mesh.
// It returns up to k closest contacts ordered by XOR distance to target.
func (d *DHT) IterativeLookup(parentCtx context.Context, targetPub [32]byte, queryRPC QueryFunc) []Contact {
	ctx, cancel := context.WithTimeout(parentCtx, DefaultLookupTimeout)
	defer cancel()

	// 1. Seed initial candidate list from local routing table
	initial := d.Table.Closest(targetPub, DefaultK)
	if len(initial) == 0 {
		return nil
	}

	type candidateEntry struct {
		contact Contact
		queried bool
	}

	mu := sync.Mutex{}
	candidates := make(map[[32]byte]*candidateEntry)
	for _, c := range initial {
		if c.BoxPub != d.SelfPub {
			candidates[c.BoxPub] = &candidateEntry{contact: c, queried: false}
		}
	}

	inFlight := 0
	resultsChan := make(chan []Contact, DefaultAlpha*4)

	// Helper to get sorted candidates
	getSorted := func() []*candidateEntry {
		list := make([]*candidateEntry, 0, len(candidates))
		for _, entry := range candidates {
			list = append(list, entry)
		}
		sort.Slice(list, func(i, j int) bool {
			return CompareDistance(targetPub, list[i].contact.BoxPub, list[j].contact.BoxPub) < 0
		})
		return list
	}

	for {
		mu.Lock()
		sorted := getSorted()

		// Pick up to (DefaultAlpha - inFlight) closest unqueried contacts from the top K
		var toQuery []Contact
		topKCount := len(sorted)
		if topKCount > DefaultK {
			topKCount = DefaultK
		}

		for i := 0; i < topKCount && (inFlight+len(toQuery)) < DefaultAlpha; i++ {
			if !sorted[i].queried {
				sorted[i].queried = true
				toQuery = append(toQuery, sorted[i].contact)
			}
		}

		// Check termination: no queries launched and none in flight
		if len(toQuery) == 0 && inFlight == 0 {
			mu.Unlock()
			break
		}

		inFlight += len(toQuery)
		mu.Unlock()

		// Dispatch RPC queries concurrently
		for _, targetContact := range toQuery {
			go func(c Contact) {
				hopCtx, hopCancel := context.WithTimeout(ctx, DefaultHopTimeout)
				defer hopCancel()

				neighbors, err := queryRPC(hopCtx, c, targetPub)
				if err != nil {
					resultsChan <- nil
					return
				}
				resultsChan <- neighbors
			}(targetContact)
		}

		// Wait for at least one query result or timeout
		select {
		case neighbors := <-resultsChan:
			mu.Lock()
			inFlight--
			if neighbors != nil {
				for _, n := range neighbors {
					if n.BoxPub == d.SelfPub {
						continue
					}
					// Update local routing table with discovered contact
					d.Table.AddOrUpdate(n)

					if _, exists := candidates[n.BoxPub]; !exists {
						candidates[n.BoxPub] = &candidateEntry{
							contact: n,
							queried: false,
						}
					}
				}
			}
			mu.Unlock()

		case <-ctx.Done():
			mu.Lock()
			finalList := getSorted()
			mu.Unlock()

			count := len(finalList)
			if count > DefaultK {
				count = DefaultK
			}
			out := make([]Contact, count)
			for i := 0; i < count; i++ {
				out[i] = finalList[i].contact
			}
			return out
		}
	}

	// Final sort and return top k
	mu.Lock()
	finalList := getSorted()
	mu.Unlock()

	count := len(finalList)
	if count > DefaultK {
		count = DefaultK
	}
	out := make([]Contact, count)
	for i := 0; i < count; i++ {
		out[i] = finalList[i].contact
	}
	return out
}

// FindClosestKey is a convenience lookup helper that returns the single closest contact or nil
func (d *DHT) FindClosestKey(ctx context.Context, targetPub [32]byte, queryRPC QueryFunc) *Contact {
	closest := d.IterativeLookup(ctx, targetPub, queryRPC)
	if len(closest) == 0 {
		return nil
	}
	return &closest[0]
}
