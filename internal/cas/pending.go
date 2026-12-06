// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cas

import "sync"

type pendingWrites struct {
	mu   sync.Mutex
	n    int
	idle chan struct{}
}

func (p *pendingWrites) Add(k int) {
	p.mu.Lock()
	p.n += k
	p.mu.Unlock()
}

func (p *pendingWrites) Done() {
	p.mu.Lock()
	if p.n--; p.n == 0 && p.idle != nil {
		close(p.idle)
		p.idle = nil
	}
	p.mu.Unlock()
}

func (p *pendingWrites) Wait() {
	p.mu.Lock()
	if p.n == 0 {
		p.mu.Unlock()
		return
	}
	if p.idle == nil {
		p.idle = make(chan struct{})
	}
	idle := p.idle
	p.mu.Unlock()
	<-idle
}
