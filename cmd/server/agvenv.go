package main

import (
	"bufio"
	"os"
	"strings"
)

// Carrega variáveis do arquivo agv.env (na pasta onde o CRM roda), se existir.
// Formato: CHAVE=valor, uma por linha; linhas com # são comentários.
// Variáveis já definidas no sistema têm prioridade. O arquivo fica fora do Git
// porque guarda a chave da IA.
func init() {
	path := strings.TrimSpace(os.Getenv("AGV_ENV_FILE"))
	if path == "" {
		path = "agv.env"
	}
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(sc.Text(), "\ufeff"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if k == "" {
			continue
		}
		if _, exists := os.LookupEnv(k); !exists {
			_ = os.Setenv(k, v)
		}
	}
}
