package delivery

import "errors"

var ErrUnservedArea = errors.New("unserved delivery area")

var ServedAreas = []string{"Bole", "Kazanchis", "Piassa", "Megenagna"}

var feeByArea = map[string]int{
	"Bole":      3000,
	"Kazanchis": 3500,
	"Piassa":    4000,
	"Megenagna": 4500,
}

func FeeSantim(area string) (int, error) {
	fee, ok := feeByArea[area]
	if !ok {
		return 0, ErrUnservedArea
	}
	return fee, nil
}