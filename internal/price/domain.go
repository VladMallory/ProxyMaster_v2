package price

import "errors"

var (
	ErrPriceNegative      = errors.New("цена должна быть положительной")
	ErrOverBigPrice       = errors.New("слишком большая цена")
	ErrOverBigPricePeriod = errors.New("слишком большая цена для такого срока")
	ErrNotSpecified       = errors.New("не задан ни один тариф")
	ErrDuplicateDays      = errors.New("дубликаты дней")
)
