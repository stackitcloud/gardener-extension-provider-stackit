// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Gardener contributors
//
// SPDX-License-Identifier: Apache-2.0

package shared

import (
	"fmt"
	"sync"
	"time"

	"github.com/go-logr/logr"
)

type waiter struct {
	log           logr.Logger
	start         time.Time
	period        time.Duration
	message       string
	keysAndValues []any
	once          sync.Once
	done          chan struct{}

	ticker *time.Ticker
}

// InformOnWaiting periodically prints a message until stopped.
func InformOnWaiting(log logr.Logger, period time.Duration, message string, keysAndValues ...any) *waiter {
	w := &waiter{
		log:           log,
		start:         time.Now(),
		period:        period,
		message:       message,
		keysAndValues: keysAndValues,
		done:          make(chan struct{}),
	}
	go w.run()
	return w
}

func (w *waiter) run() {
	w.ticker = time.NewTicker(w.period)
	defer w.ticker.Stop()
OUTER:
	for {
		select {
		case <-w.done:
			break OUTER
		case <-w.ticker.C:
			delta := time.Since(w.start)
			w.log.Info(fmt.Sprintf("[%.fs] %s", delta.Seconds(), w.message), w.keysAndValues...)
		}
	}
}

func (w *waiter) Done() {
	w.once.Do(
		func() {
			close(w.done)
		})
}
