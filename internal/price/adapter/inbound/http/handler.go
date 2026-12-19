package pricehttp

import (
	"encoding/json"
	"math/big"
	"net/http"
	"strings"

	"github.com/VladMallory/ProxyMaster_v2/internal/price"
)

type tariffDTO struct {
	ID    string `json:"id"`
	Days  int    `json:"days"`
	Label string `json:"label"`
	Price int    `json:"price"`
}

func monthLabel(days int) string {
	value := big.NewRat(int64(days), 30).FloatString(2)
	value = strings.TrimRight(strings.TrimRight(value, "0"), ".")

	return strings.Replace(value, ".", ",", 1) + "мес."
}

func Register(mux *http.ServeMux, tariffs []price.Tariff) {
	response := struct {
		Currency string      `json:"currency"`
		Tariffs  []tariffDTO `json:"tariffs"`
	}{
		Currency: "RUB",
		Tariffs:  make([]tariffDTO, 0, len(tariffs)),
	}

	for _, t := range tariffs {
		response.Tariffs = append(response.Tariffs, tariffDTO{
			ID:    t.ID,
			Days:  t.Days,
			Label: monthLabel(t.Days),
			Price: t.PriceRub,
		})
	}

	mux.HandleFunc("GET /api/tariffs", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json;charset-utf-8")
		if err := json.NewEncoder(w).Encode(response); err != nil {
			http.Error(w, "не удалось отправить тарифы", http.StatusInternalServerError)
		}
	})
}
