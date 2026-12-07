// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package sender

import (
	"context"
	"sync"

	"github.com/extruma/kumiki-deck/internal/logx"
)

// Group verwaltet je einen Publisher für weitere Kumikis (ID → Sender) und verteilt
// Ereignisse an alle.
type Group struct {
	Log    *logx.Logger
	Source func(id string) Source // Wertequelle je Kumiki

	mu      sync.Mutex
	ctx     context.Context
	pubs    map[string]*Publisher
	cancels map[string]context.CancelFunc
}

// Start legt den Kontext fest, in dem die Publisher laufen (vor Sync aufrufen).
func (g *Group) Start(ctx context.Context) {
	g.mu.Lock()
	g.ctx = ctx
	g.mu.Unlock()
}

// Sync gleicht die Publisher mit der Konfiguration ab (neue starten, entfernte stoppen,
// Zugangsdaten aktualisieren).
func (g *Group) Sync(creds map[string]Credential) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.pubs == nil {
		g.pubs, g.cancels = map[string]*Publisher{}, map[string]context.CancelFunc{}
	}
	for id, cancel := range g.cancels {
		if _, ok := creds[id]; !ok {
			cancel()
			delete(g.cancels, id)
			delete(g.pubs, id)
		}
	}
	for id, c := range creds {
		p := g.pubs[id]
		if p == nil {
			p = &Publisher{Log: g.Log}
			if g.Source != nil {
				p.SetSource(g.Source(id))
			}
			g.pubs[id] = p
			if g.ctx != nil {
				ctx, cancel := context.WithCancel(g.ctx)
				g.cancels[id] = cancel
				go p.Run(ctx)
			}
		}
		p.SetCredential(c)
	}
}

// Get liefert den Publisher eines Kumiki (nil, wenn unbekannt).
func (g *Group) Get(id string) *Publisher {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.pubs[id]
}

// Notify verteilt ein Ereignis an alle Publisher.
func (g *Group) Notify(kind string) {
	g.mu.Lock()
	list := make([]*Publisher, 0, len(g.pubs))
	for _, p := range g.pubs {
		list = append(list, p)
	}
	g.mu.Unlock()
	for _, p := range list {
		p.Notify(kind)
	}
}
