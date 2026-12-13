package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Usuário de uma empresa nunca pode mexer na conexão de outra empresa.
func TestIsolamentoEntreEmpresas(t *testing.T) {
	m := newTestManager(t)
	a := m.addUnconnected(t, "Empresa A")
	a.ownerID = "dono-a"
	b := m.addUnconnected(t, "Empresa B")
	b.ownerID = "dono-b"
	s := &server{sessions: m}

	comoUsuario := func(r *http.Request, id string) *http.Request {
		return r.WithContext(context.WithValue(r.Context(), ctxUserKey, &currentUser{ID: id}))
	}

	casos := []struct {
		nome    string
		handler http.HandlerFunc
		req     func(sid string) *http.Request
	}{
		{"config da Cloud API", s.handleCloudGet, func(sid string) *http.Request {
			r := httptest.NewRequest("GET", "/api/sessions/"+sid+"/cloud", nil)
			r.SetPathValue("sid", sid)
			return r
		}},
		{"desligar Cloud API", s.handleCloudDisable, func(sid string) *http.Request {
			r := httptest.NewRequest("POST", "/api/sessions/"+sid+"/cloud/disable", nil)
			r.SetPathValue("sid", sid)
			return r
		}},
		{"cards por conversa", s.handleKBCardsByChat, func(sid string) *http.Request {
			return httptest.NewRequest("GET", "/api/kanban/cards/by-chat?sid="+sid+"&jid=5585@s.whatsapp.net", nil)
		}},
	}
	for _, c := range casos {
		w := httptest.NewRecorder()
		c.handler(w, comoUsuario(c.req(b.id), "dono-a"))
		if w.Code != http.StatusNotFound {
			t.Errorf("%s: empresa A acessou a conexão da empresa B (status %d)", c.nome, w.Code)
		}
	}
}
