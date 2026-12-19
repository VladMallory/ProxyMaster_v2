package price

import "strconv"

type Tariff struct {
	ID       string
	Days     int
	PriceRub int
}

// DaysList возвращает тарифы в порядке конфига. Неположительные сроки отключены.
func DaysList(monthly int, days []int) ([]Tariff, error) {
	if monthly <= 0 {
		return nil, ErrPriceNegative
	}

	var tariffs []Tariff
	seen := make(map[int]bool)

	for _, d := range days {
		if d <= 0 {
			continue
		}
		if seen[d] {
			return nil, ErrDuplicateDays
		}

		// if monthly = append(tariffs, Tariff{
		//
		// })

		seen[d] = true
		tariffs = append(tariffs, Tariff{
			ID:       "d" + strconv.Itoa(d),
			Days:     d,
			PriceRub: (monthly*d + 15) / 30,
		})
	}

	if len(tariffs) == 0 {
		return nil, ErrNotSpecified
	}

	return tariffs, nil
}
