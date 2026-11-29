// Package lots decides which buys (lots) a sale of shares draws from.
package lots

// Dust is the smallest share count that matters. Anything less left in a lot
// or in a sale counts as zero, so floating-point leftovers don't leave lots
// open or sales short.
const Dust = 0.0001

// Lot is a buy with shares still held.
type Lot struct {
	ID     int64
	Shares float64
}

// Take is the part of a sale that comes from one lot.
type Take struct {
	LotID  int64
	Shares float64
}

// Allocate takes shares from lots in the order given, oldest first. A lot left
// with less than Dust is taken whole. It returns what it took and how many
// shares it couldn't find (0 if the lots covered the sale).
func Allocate(open []Lot, shares float64) (takes []Take, short float64) {
	remaining := shares
	for _, l := range open {
		if remaining < Dust {
			break
		}
		if l.Shares < Dust {
			continue
		}
		take := remaining
		if l.Shares-take < Dust {
			take = l.Shares
		}
		takes = append(takes, Take{LotID: l.ID, Shares: take})
		remaining -= take
	}
	if remaining < Dust {
		remaining = 0
	}
	return takes, remaining
}

// Amounts splits a sale's amount across its takes in proportion to their
// shares. The last take gets the remainder, so the parts add up to amount
// exactly.
func Amounts(takes []Take, amount float64) []float64 {
	var total float64
	for _, t := range takes {
		total += t.Shares
	}
	amounts := make([]float64, len(takes))
	left := amount
	for i, t := range takes {
		if i == len(takes)-1 {
			amounts[i] = left
			break
		}
		amounts[i] = amount * t.Shares / total
		left -= amounts[i]
	}
	return amounts
}
