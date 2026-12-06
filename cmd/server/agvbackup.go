package main

// Backup automático do CRM AGV.
//
// Tudo o que o CRM guarda (conversas, contatos, Kanban, etiquetas, chaves da
// conexão do WhatsApp) fica num arquivo só, o banco SQLite (crm.db). Fotos,
// áudios e documentos ficam na pasta media/. Uma vez por dia (e logo depois
// de abrir o CRM, se o backup do dia ainda não saiu) este módulo:
//
//  1. grava uma cópia consistente do banco em <pasta>/crm-AAAA-MM-DD.db
//     (VACUUM INTO, seguro com o CRM rodando);
//  2. espelha media/ em <pasta>/media/, copiando só arquivos novos/alterados;
//  3. apaga cópias do banco mais velhas que AGV_BACKUP_DIAS.
//
// Para ter cópia fora do PC, aponte a pasta para o Google Drive para
// computador (logado na conta da AGV), por exemplo:
//
//	AGV_BACKUP_PASTA=G:\Meu Drive\CRM-AGV-backup
//
// Variáveis (agv.env): AGV_BACKUP=off desliga; AGV_BACKUP_PASTA (padrão
// "backups", ao lado do CRM); AGV_BACKUP_DIAS (padrão 30).

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type agvBackupStatus struct {
	Enabled   bool   `json:"enabled"`
	Dir       string `json:"dir"`
	KeepDays  int    `json:"keepDays"`
	Running   bool   `json:"running"`
	LastAt    int64  `json:"lastAt,omitempty"`
	LastFile  string `json:"lastFile,omitempty"`
	LastSize  int64  `json:"lastSize,omitempty"`
	MediaNew  int    `json:"mediaCopied"`
	LastError string `json:"lastError,omitempty"`
	Copies    int    `json:"copies"`
}

type agvBackup struct {
	dbPath string
	dir    string
	keep   int
	srv    *server

	mu     sync.Mutex
	status agvBackupStatus
}

var agvBackupInstance *agvBackup

func agvBackupConfig() (on bool, dir string, keep int) {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("AGV_BACKUP")))
	on = v != "off" && v != "0" && v != "false" && v != "nao" && v != "não"
	dir = strings.TrimSpace(os.Getenv("AGV_BACKUP_PASTA"))
	if dir == "" {
		dir = "backups"
	}
	keep = 30
	if n, err := strconv.Atoi(strings.TrimSpace(os.Getenv("AGV_BACKUP_DIAS"))); err == nil && n > 0 {
		keep = n
	}
	return
}

func (s *server) startAGVBackup(ctx context.Context, dbPath string) {
	on, dir, keep := agvBackupConfig()
	if drv := strings.ToLower(strings.TrimSpace(os.Getenv("DB_DRIVER"))); drv != "" && drv != "sqlite" && drv != "sqlite3" {
		on = false // banco externo (MariaDB): o backup é responsabilidade do servidor dele
	}
	abs, err := filepath.Abs(dir)
	if err == nil {
		dir = abs
	}
	b := &agvBackup{dbPath: dbPath, dir: dir, keep: keep, srv: s}
	b.status = agvBackupStatus{Enabled: on, Dir: dir, KeepDays: keep}
	b.refreshCopies()
	agvBackupInstance = b
	if !on {
		s.log.Info("backup automático desligado (AGV_BACKUP=off)")
		return
	}
	s.log.Info("backup automático ligado", "pasta", dir, "dias", keep)
	go func() {
		// Espera o CRM terminar de subir; depois confere de hora em hora.
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Minute):
		}
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			if !b.doneToday() {
				_ = b.run(ctx)
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}

func (b *agvBackup) todayFile() string {
	return filepath.Join(b.dir, "crm-"+time.Now().In(fortalezaTZ()).Format("2006-01-02")+".db")
}

func (b *agvBackup) doneToday() bool {
	_, err := os.Stat(b.todayFile())
	return err == nil
}

// run faz o backup agora. Só um por vez.
func (b *agvBackup) run(ctx context.Context) error {
	b.mu.Lock()
	if b.status.Running {
		b.mu.Unlock()
		return errors.New("backup já em andamento")
	}
	b.status.Running = true
	b.mu.Unlock()

	err := b.runLocked(ctx)

	b.mu.Lock()
	b.status.Running = false
	if err != nil {
		b.status.LastError = err.Error()
	} else {
		b.status.LastError = ""
	}
	b.mu.Unlock()
	b.refreshCopies()
	if err != nil {
		b.srv.log.Warn("backup automático falhou", "pasta", b.dir, "err", err)
	}
	return err
}

func (b *agvBackup) runLocked(ctx context.Context) error {
	if err := os.MkdirAll(b.dir, 0o755); err != nil {
		return fmt.Errorf("não consegui criar a pasta de backup: %w", err)
	}
	final := b.todayFile()
	tmp := final + ".tmp"
	_ = os.Remove(tmp)
	// VACUUM INTO grava uma cópia consistente e compacta, mesmo com o CRM em uso.
	if _, err := b.srv.db.ExecContext(ctx, `VACUUM INTO ?`, tmp); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("cópia do banco: %w", err)
	}
	_ = os.Remove(final)
	if err := os.Rename(tmp, final); err != nil {
		return fmt.Errorf("cópia do banco: %w", err)
	}
	info, _ := os.Stat(final)
	copied, mediaErr := mirrorDir("media", filepath.Join(b.dir, "media"))
	b.prune()

	b.mu.Lock()
	b.status.LastAt = time.Now().Unix()
	b.status.LastFile = final
	if info != nil {
		b.status.LastSize = info.Size()
	}
	b.status.MediaNew = copied
	b.mu.Unlock()
	b.srv.log.Info("backup automático feito", "arquivo", final, "midias_novas", copied)
	if mediaErr != nil {
		return fmt.Errorf("banco salvo, mas faltou copiar mídia: %w", mediaErr)
	}
	return nil
}

// prune apaga crm-AAAA-MM-DD.db mais velhos que keep dias.
func (b *agvBackup) prune() {
	limit := time.Now().AddDate(0, 0, -b.keep)
	for _, f := range b.listCopies() {
		day, err := time.Parse("2006-01-02", strings.TrimSuffix(strings.TrimPrefix(f, "crm-"), ".db"))
		if err == nil && day.Before(limit) {
			_ = os.Remove(filepath.Join(b.dir, f))
		}
	}
}

func (b *agvBackup) listCopies() []string {
	entries, err := os.ReadDir(b.dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		n := e.Name()
		if !e.IsDir() && strings.HasPrefix(n, "crm-") && strings.HasSuffix(n, ".db") {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

func (b *agvBackup) refreshCopies() {
	copies := b.listCopies()
	b.mu.Lock()
	defer b.mu.Unlock()
	b.status.Copies = len(copies)
	if b.status.LastAt == 0 && len(copies) > 0 {
		last := filepath.Join(b.dir, copies[len(copies)-1])
		if info, err := os.Stat(last); err == nil {
			b.status.LastAt = info.ModTime().Unix()
			b.status.LastFile = last
			b.status.LastSize = info.Size()
		}
	}
}

func (b *agvBackup) snapshot() agvBackupStatus {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.status
}

// mirrorDir copia para dst os arquivos de src que faltam ou mudaram de
// tamanho. Não apaga nada no destino. Pula caches que se refazem sozinhos.
func mirrorDir(src, dst string) (int, error) {
	if _, err := os.Stat(src); errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	copied := 0
	var firstErr error
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			return nil
		}
		if d.IsDir() {
			if n := d.Name(); n == "tts-cache" || n == "cache" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return nil
		}
		target := filepath.Join(dst, rel)
		si, err := d.Info()
		if err != nil {
			return nil
		}
		if ti, err := os.Stat(target); err == nil && ti.Size() == si.Size() {
			return nil
		}
		if err := copyFile(path, target); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			return nil
		}
		copied++
		return nil
	})
	if err != nil && firstErr == nil {
		firstErr = err
	}
	return copied, firstErr
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	_ = os.Remove(dst)
	return os.Rename(tmp, dst)
}

// ---- API (tela Ajuda) ----------------------------------------------------

func (s *server) registerAGVBackupRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/agv/backup", s.requireAuth(s.handleAGVBackupStatus))
	mux.HandleFunc("POST /api/agv/backup", s.requireAuth(s.handleAGVBackupRun))
}

func (s *server) handleAGVBackupStatus(w http.ResponseWriter, r *http.Request) {
	if u := currentUserFromReq(r); u == nil || !u.IsAdmin() {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "só o administrador vê o backup"})
		return
	}
	if agvBackupInstance == nil {
		writeJSON(w, http.StatusOK, agvBackupStatus{})
		return
	}
	writeJSON(w, http.StatusOK, agvBackupInstance.snapshot())
}

func (s *server) handleAGVBackupRun(w http.ResponseWriter, r *http.Request) {
	if u := currentUserFromReq(r); u == nil || !u.IsAdmin() {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "só o administrador faz backup"})
		return
	}
	b := agvBackupInstance
	if b == nil || !b.snapshot().Enabled {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "backup desligado (AGV_BACKUP=off no agv.env)"})
		return
	}
	if err := b.run(context.WithoutCancel(r.Context())); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, b.snapshot())
}
