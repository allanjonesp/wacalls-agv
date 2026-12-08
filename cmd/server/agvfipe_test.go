package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func fipeMockServer(t *testing.T) (*httptest.Server, *int) {
	t.Helper()
	calls := 0
	data := map[string]any{
		"/cars/brands":        []fipeItem{{"21", "Fiat"}, {"23", "GM - Chevrolet"}, {"59", "VW - VolksWagen"}},
		"/motorcycles/brands": []fipeItem{{"80", "HONDA"}},
		"/cars/brands/23/models": []fipeItem{
			{"8890", "ONIX HATCH LT 1.0 12V TB Flex 5p Aut."},
			{"8949", "ONIX HATCH LT 1.0 12V Flex 5p Mec."},
			{"8892", "ONIX HATCH LTZ 1.0 12V TB Flex 5p Aut."},
			{"9000", "TRACKER LT 1.0 TB Flex Aut."},
		},
		"/cars/brands/23/models/8890/years":        []fipeItem{{"2020-5", "2020 Flex"}, {"2021-5", "2021 Flex"}},
		"/cars/brands/23/models/8949/years":        []fipeItem{{"2021-5", "2021 Flex"}},
		"/cars/brands/23/models/8892/years":        []fipeItem{{"2020-5", "2020 Flex"}},
		"/cars/brands/23/models/8890/years/2020-5": fipePrice{Price: "R$ 62.989,00", Model: "ONIX HATCH LT 1.0 12V TB Flex 5p Aut.", ModelYear: 2020, Fuel: "Flex", ReferenceMonth: "novembro de 2026"},
		"/cars/brands/23/models/8892/years/2020-5": fipePrice{Price: "R$ 66.100,00", Model: "ONIX HATCH LTZ 1.0 12V TB Flex 5p Aut.", ModelYear: 2020, Fuel: "Flex", ReferenceMonth: "novembro de 2026"},
		"/motorcycles/brands/80/models":            []fipeItem{{"700", "CG 160 FAN/ FAN ESDi Flex"}},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		v, ok := data[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(v)
	}))
	old := fipeBaseURL
	fipeBaseURL = srv.URL
	fipeCacheMu.Lock()
	fipeCache = map[string]fipeCacheEntry{}
	fipeCacheMu.Unlock()
	t.Cleanup(func() { fipeBaseURL = old; srv.Close() })
	return srv, &calls
}

func TestFipeLookupModeloAno(t *testing.T) {
	fipeMockServer(t)
	res, err := fipeLookup(context.Background(), "carro", "Chevrolet", "Onix", "2020")
	if err != nil || res == nil {
		t.Fatalf("res=%v err=%v", res, err)
	}
	if res.Total != 3 || len(res.Prices) != 2 {
		t.Fatalf("esperava 3 versões e 2 preços de 2020, veio %d/%d", res.Total, len(res.Prices))
	}
	txt, field := fipeSummary(res)
	if !strings.Contains(txt, "R$ 62.989,00") || !strings.Contains(txt, "+1 versões") || field != "" {
		t.Fatalf("txt=%q field=%q", txt, field)
	}
}

func TestFipeLookupVersaoExata(t *testing.T) {
	fipeMockServer(t)
	res, err := fipeLookup(context.Background(), "", "", "Chevrolet Onix LTZ", "2020")
	if err != nil || res == nil || res.Total != 1 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	_, field := fipeSummary(res)
	if field != "66.100" {
		t.Fatalf("campo fipe = %q", field)
	}
}

func TestFipeLookupCacheEMarcaDesconhecida(t *testing.T) {
	_, calls := fipeMockServer(t)
	if _, err := fipeLookup(context.Background(), "carro", "Chevrolet", "Onix", "2020"); err != nil {
		t.Fatal(err)
	}
	first := *calls
	if _, err := fipeLookup(context.Background(), "carro", "Chevrolet", "Onix", "2020"); err != nil {
		t.Fatal(err)
	}
	if *calls != first {
		t.Fatalf("segunda consulta deveria vir do cache (%d -> %d)", first, *calls)
	}
	res, err := fipeLookup(context.Background(), "carro", "", "Xpto", "2020")
	if err != nil || res != nil {
		t.Fatalf("marca desconhecida deveria dar nil, veio %+v %v", res, err)
	}
}

func TestFipeLookupMotoSemAno(t *testing.T) {
	fipeMockServer(t)
	res, err := fipeLookup(context.Background(), "moto", "Honda", "CG 160 Fan", "")
	if err != nil || res == nil || res.Total != 1 || len(res.Prices) != 0 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if txt, _ := fipeSummary(res); !strings.Contains(txt, "falta o ano") {
		t.Fatalf("txt=%q", txt)
	}
}
