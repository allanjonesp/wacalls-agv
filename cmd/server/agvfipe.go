package main

// Consulta da Tabela FIPE para o funil AGV.
//
// Quando o atendente IA passa o lead para o Consultor, o CRM procura o
// veículo (marca, modelo, versão e ano que o lead informou) na API pública
// e gratuita da Tabela FIPE (fipe.parallelum.com.br, 500 consultas/dia sem
// cadastro, 1000/dia com token grátis) e anota no card as versões
// encontradas com o valor FIPE. Se só uma versão bater, preenche o campo
// "Valor FIPE" da ficha. Nada disso é mostrado ao lead.
//
//	AGV_FIPE=on                 (off desliga a consulta)
//	AGV_FIPE_TOKEN=...          (opcional; token grátis de fipe.api.br)
//
// A consulta é só por modelo/ano: a placa não é usada (não existe API de
// placa gratuita e confiável; o Consultor confere a versão pela placa).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

var fipeBaseURL = "https://fipe.parallelum.com.br/api/v2"

const (
	fipeMaxPrices = 6 // versões com preço consultado por lead
	fipeCacheTTL  = 24 * time.Hour
)

type fipeItem struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type fipePrice struct {
	Price          string `json:"price"`
	Brand          string `json:"brand"`
	Model          string `json:"model"`
	ModelYear      int    `json:"modelYear"`
	Fuel           string `json:"fuel"`
	CodeFipe       string `json:"codeFipe"`
	ReferenceMonth string `json:"referenceMonth"`
}

// fipeResult é o que vai para o card do lead.
type fipeResult struct {
	Prices []fipePrice // versões com valor, no ano pedido
	Total  int         // quantas versões do modelo bateram
}

type fipeCacheEntry struct {
	at   time.Time
	data []byte
}

var (
	fipeCacheMu sync.Mutex
	fipeCache   = map[string]fipeCacheEntry{}
	fipeHTTP    = &http.Client{Timeout: 10 * time.Second}
)

func fipeEnabled() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("AGV_FIPE")))
	return v != "off" && v != "0" && v != "false" && v != "nao" && v != "não"
}

var errFipeLimit = errors.New("limite diário da API FIPE atingido")

func fipeGet(ctx context.Context, path string, out any) error {
	fipeCacheMu.Lock()
	if e, ok := fipeCache[path]; ok && time.Since(e.at) < fipeCacheTTL {
		fipeCacheMu.Unlock()
		return json.Unmarshal(e.data, out)
	}
	fipeCacheMu.Unlock()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fipeBaseURL+path, nil)
	if err != nil {
		return err
	}
	if tok := strings.TrimSpace(os.Getenv("AGV_FIPE_TOKEN")); tok != "" {
		req.Header.Set("X-Subscription-Token", tok)
	}
	resp, err := fipeHTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		return errFipeLimit
	}
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("FIPE HTTP %d em %s", resp.StatusCode, path)
	}
	var raw json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return err
	}
	fipeCacheMu.Lock()
	fipeCache[path] = fipeCacheEntry{at: time.Now(), data: raw}
	fipeCacheMu.Unlock()
	return json.Unmarshal(raw, out)
}

// fipeTokens normaliza: minúsculas, sem acento, separa por tudo que não for
// letra, número ou ponto ("1.0" continua junto).
func fipeTokens(s string) []string {
	repl := strings.NewReplacer("á", "a", "à", "a", "â", "a", "ã", "a", "é", "e", "ê", "e", "í", "i", "ó", "o", "ô", "o", "õ", "o", "ú", "u", "ü", "u", "ç", "c")
	s = repl.Replace(strings.ToLower(s))
	f := strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '.' })
	out := f[:0]
	for _, t := range f {
		if t = strings.Trim(t, "."); t != "" {
			out = append(out, t)
		}
	}
	return out
}

var fipeBrandAlias = map[string]string{
	"volks": "volkswagen", "chevy": "chevrolet", "mercedes": "mercedes", "benz": "mercedes",
	"vw": "vw", "gm": "gm", "citroen": "citroen", "land": "land",
}

var fipeStopwords = map[string]bool{
	"carro": true, "moto": true, "motocicleta": true, "caminhao": true, "meu": true, "minha": true,
	"um": true, "uma": true, "de": true, "do": true, "da": true, "ano": true, "modelo": true, "e": true,
}

func isYearToken(t string) bool {
	if len(t) != 4 {
		return false
	}
	for _, r := range t {
		if r < '0' || r > '9' {
			return false
		}
	}
	return t[:2] == "19" || t[:2] == "20"
}

// fipeFindBrand acha a marca pelo nome informado (ou por uma palavra do
// veículo, ex.: "Chevrolet Onix").
func fipeFindBrand(brands []fipeItem, query []string) (fipeItem, []string, bool) {
	for _, q := range query {
		if a, ok := fipeBrandAlias[q]; ok {
			q = a
		}
		if len(q) < 2 || fipeStopwords[q] {
			continue
		}
		for _, b := range brands {
			bt := fipeTokens(b.Name)
			for _, t := range bt {
				if t == q {
					return b, bt, true
				}
			}
		}
	}
	return fipeItem{}, nil, false
}

// fipeMatchModels devolve os modelos do catálogo que batem com o texto,
// os mais parecidos primeiro.
func fipeMatchModels(models []fipeItem, query []string) []fipeItem {
	if len(query) == 0 {
		return nil
	}
	base := query[0]
	type scored struct {
		m     fipeItem
		score int
	}
	var exact, prefix []scored
	for _, m := range models {
		mt := fipeTokens(m.Name)
		hasExact, hasPrefix := false, false
		score := 0
		for _, q := range query {
			for _, t := range mt {
				if t == q {
					score++
					if q == base {
						hasExact = true
					}
					break
				}
			}
		}
		if !hasExact && len(base) >= 3 && len(mt) > 0 && strings.HasPrefix(mt[0], base) {
			hasPrefix = true
		}
		switch {
		case hasExact:
			exact = append(exact, scored{m, score})
		case hasPrefix:
			prefix = append(prefix, scored{m, score})
		}
	}
	pool := exact
	if len(pool) == 0 {
		pool = prefix
	}
	if len(pool) == 0 {
		return nil
	}
	best := 0
	for _, s := range pool {
		if s.score > best {
			best = s.score
		}
	}
	var out []fipeItem
	for _, s := range pool {
		if s.score == best {
			out = append(out, s.m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// fipeVehicleTypes escolhe em que tabela procurar primeiro.
func fipeVehicleTypes(tipo, veiculo string) []string {
	t := strings.ToLower(tipo + " " + veiculo)
	switch {
	case strings.Contains(t, "caminh"):
		return []string{"trucks", "cars"}
	case strings.Contains(t, "moto"):
		return []string{"motorcycles", "cars"}
	}
	return []string{"cars", "motorcycles"}
}

// fipeLookup procura o veículo do lead. Retorna nil sem erro quando não dá
// para identificar marca/modelo.
func fipeLookup(ctx context.Context, tipo, marca, veiculo, ano string) (*fipeResult, error) {
	vt := fipeTokens(veiculo)
	year := ""
	for _, t := range append(fipeTokens(ano), vt...) {
		if isYearToken(t) {
			year = t
			break
		}
	}
	brandQuery := append(fipeTokens(marca), vt...)
	for _, typ := range fipeVehicleTypes(tipo, veiculo) {
		var brands []fipeItem
		if err := fipeGet(ctx, "/"+typ+"/brands", &brands); err != nil {
			return nil, err
		}
		brand, brandTok, ok := fipeFindBrand(brands, brandQuery)
		if !ok {
			continue
		}
		skip := map[string]bool{}
		for _, t := range brandTok {
			skip[t] = true
		}
		for _, t := range fipeTokens(marca) {
			skip[t] = true
		}
		var query []string
		for _, t := range vt {
			if !skip[t] && !fipeStopwords[t] && !isYearToken(t) {
				query = append(query, t)
			}
		}
		var models []fipeItem
		if err := fipeGet(ctx, "/"+typ+"/brands/"+brand.Code+"/models", &models); err != nil {
			return nil, err
		}
		matches := fipeMatchModels(models, query)
		if len(matches) == 0 {
			continue
		}
		res := &fipeResult{Total: len(matches)}
		if year == "" {
			return res, nil
		}
		for _, m := range matches {
			if len(res.Prices) >= fipeMaxPrices {
				break
			}
			var years []fipeItem
			if err := fipeGet(ctx, "/"+typ+"/brands/"+brand.Code+"/models/"+m.Code+"/years", &years); err != nil {
				if errors.Is(err, errFipeLimit) {
					break
				}
				continue
			}
			for _, y := range years {
				if !strings.HasPrefix(y.Code, year+"-") {
					continue
				}
				var p fipePrice
				if err := fipeGet(ctx, "/"+typ+"/brands/"+brand.Code+"/models/"+m.Code+"/years/"+y.Code, &p); err == nil && p.Price != "" {
					res.Prices = append(res.Prices, p)
				}
				break
			}
		}
		return res, nil
	}
	return nil, nil
}

// fipeSummary monta as linhas do card e o valor para o campo "fipe" (só
// quando uma única versão bateu).
func fipeSummary(r *fipeResult) (text, field string) {
	if r == nil || r.Total == 0 {
		return "", ""
	}
	if len(r.Prices) == 0 {
		return fmt.Sprintf("FIPE: %d versão(ões) do modelo na tabela; falta o ano para consultar o valor.", r.Total), ""
	}
	lines := []string{"FIPE (" + r.Prices[0].ReferenceMonth + ", conferir a versão):"}
	for _, p := range r.Prices {
		lines = append(lines, fmt.Sprintf("- %s %d %s: %s", p.Model, p.ModelYear, p.Fuel, p.Price))
	}
	if r.Total > len(r.Prices) {
		lines = append(lines, fmt.Sprintf("(+%d versões; ver a exata pela placa/documento)", r.Total-len(r.Prices)))
	}
	if r.Total == 1 && len(r.Prices) == 1 {
		field = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(r.Prices[0].Price, "R$"), ",00"))
	}
	return strings.Join(lines, "\n"), field
}
